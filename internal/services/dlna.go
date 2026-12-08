package services

import (
	"context"
	"fmt"
	"os"
	"os/user"
	"strconv"
	"strings"
	"syscall"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/fsacl"
	"github.com/onurbaydas/haznedar/internal/platform"
)

// DLNA serves the media in chosen shares to TVs, consoles and players (MiniDLNA / ReadyMedia).
type DLNA struct {
	Name   string      `json:"name"` // shown on the TV; default: the server's name
	Shares []DLNAShare `json:"shares"`
}

// DLNAShare is one share and what kind of media it holds.
type DLNAShare struct {
	Share string `json:"share"`
	Kind  string `json:"kind,omitempty"` // "" (all), audio, video, pictures
}

// MiniDLNAConf is minidlna's configuration file on every distribution.
const MiniDLNAConf = "/etc/minidlna.conf"

// MiniDLNADB is where minidlna keeps its database (db_dir).
const MiniDLNADB = "/var/cache/minidlna"

func init() {
	register(Def{ID: "dlna", Title: "media server (DLNA)", Pkgs: []platform.Pkg{platform.PkgMiniDLNA},
		Default: func() any { return &DLNA{Shares: []DLNAShare{}} },
		Check: func(env Env, s any) error {
			d := s.(*DLNA)
			if len(d.Shares) == 0 {
				return fmt.Errorf("choose at least one share with media")
			}
			if strings.ContainsAny(d.Name, "\n\r") || len(d.Name) > 60 {
				return fmt.Errorf("the name is one line of up to 60 characters")
			}
			for _, x := range d.Shares {
				if _, ok := shareByName(env, x.Share); !ok {
					return fmt.Errorf("there is no share %s", x.Share)
				}
				switch x.Kind {
				case "", "audio", "video", "pictures":
				default:
					return fmt.Errorf("media kind %q: audio, video, pictures or all", x.Kind)
				}
			}
			return nil
		},
		Plan: dlnaPlan,
	})
}

// MiniDLNAConfig renders minidlna.conf.
func MiniDLNAConfig(env Env, d *DLNA) string {
	name := d.Name
	if name == "" {
		name = env.Hostname
	}
	var b strings.Builder
	b.WriteString("# Written by Haznedar; the previous file comes back when the media server is turned off.\n")
	kinds := map[string]string{"audio": "A,", "video": "V,", "pictures": "P,"}
	for _, x := range d.Shares {
		if s, ok := shareByName(env, x.Share); ok {
			fmt.Fprintf(&b, "media_dir=%s%s\n", kinds[x.Kind], s.Path)
		}
	}
	fmt.Fprintf(&b, "friendly_name=%s\nport=8200\ndb_dir="+MiniDLNADB+"\nlog_dir=/var/log/minidlna\ninotify=yes\nalbum_art_names=Cover.jpg/cover.jpg/AlbumArtSmall.jpg/albumartsmall.jpg/AlbumArt.jpg/albumart.jpg/Album.jpg/album.jpg/Folder.jpg/folder.jpg/Thumb.jpg/thumb.jpg\nstrict_dlna=no\nnotify_interval=895\n", name)
	return b.String()
}

func dlnaPlan(env Env, s any) engine.Plan {
	d := s.(*DLNA)
	fam := env.Host.OS.Family
	svc := platform.ServiceName(platform.SvcMiniDLNA, fam)
	p := newPlan("Set up the media server", Owner("dlna"))
	p.add("Install MiniDLNA", "minidlna", func(ctx context.Context, tx *engine.Tx) error {
		return tx.NeedPackages(ctx, platform.PkgMiniDLNA)
	})
	p.add("Let the media server read the shares", "read-only ACL for the minidlna user on each share", func(ctx context.Context, tx *engine.Tx) error {
		want := map[string]bool{}
		for _, x := range d.Shares {
			want[Owner("dlna")+"/share:"+x.Share] = true
		}
		for _, part := range env.Parts {
			if !want[part] {
				if err := tx.RemoveOwner(ctx, part); err != nil {
					return err
				}
			}
		}
		for _, x := range d.Shares {
			sh, _ := shareByName(env, x.Share)
			owner := Owner("dlna") + "/share:" + sh.Name
			if hasPart(env, owner) {
				continue
			}
			t := tx.As(owner)
			// Recorded per share, so dropping a share from the list removes exactly its entry.
			if err := t.Exec(ctx, "media server may read "+sh.Path,
				fsacl.Tree(sh.Path, "-m", "u:minidlna:rX,d:u:minidlna:rX"),
				fsacl.Tree(sh.Path, "-x", "u:minidlna,d:u:minidlna"), false); err != nil {
				return err
			}
		}
		return nil
	})
	p.add("Give the media server its database folder", MiniDLNADB, func(ctx context.Context, tx *engine.Tx) error {
		// The AlmaLinux 9 (EPEL) package leaves the folder owned by root, and minidlna then
		// stops at once ("Failed to open sqlite database"). Its owner is put back on uninstall.
		st, err := os.Stat(tx.Path(MiniDLNADB))
		if err != nil {
			if err := tx.Mkdir(MiniDLNADB, 0o755); err != nil {
				return err
			}
			if st, err = os.Stat(tx.Path(MiniDLNADB)); err != nil {
				return err
			}
		}
		sys, ok := st.Sys().(*syscall.Stat_t)
		if !ok {
			return nil
		}
		if u, err := user.Lookup("minidlna"); err == nil && u.Uid == strconv.Itoa(int(sys.Uid)) {
			return nil
		}
		was := fmt.Sprintf("%d:%d", sys.Uid, sys.Gid)
		return tx.Exec(ctx, "minidlna owns "+MiniDLNADB, []string{"chown", "minidlna:minidlna", MiniDLNADB}, []string{"chown", was, MiniDLNADB}, false)
	})
	p.add("Write the media server configuration", MiniDLNAConf, func(ctx context.Context, tx *engine.Tx) error {
		return tx.WriteFile(MiniDLNAConf, []byte(MiniDLNAConfig(env, d)), engine.FileOpts{Reload: []string{svc}})
	})
	p.add("Start the media server", svc+"; ports 8200/tcp, 1900/udp", func(ctx context.Context, tx *engine.Tx) error {
		if err := tx.NeedService(ctx, svc); err != nil {
			return err
		}
		// minidlna has no reload: a restart rescans with the new folders.
		if err := tx.Host().Services.Restart(ctx, svc); err != nil {
			return err
		}
		return tx.NeedPorts(ctx, platform.PortsDLNA...)
	})
	return p.Plan
}
