// Package iscsi offers block storage over iSCSI with the kernel's own target (LIO), set up
// with targetcli: a volume on a pool (a ZFS volume, an LVM thin volume, or a sparse file on
// any other pool) becomes a disk other computers attach (VMware, Proxmox, Windows, Linux).
package iscsi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/storage"
	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Volume is one iSCSI disk.
type Volume struct {
	Name string `json:"name"`
	Pool string `json:"pool"`
	Size int64  `json:"size"` // bytes
	// Thin: space is used as data is written (ZFS sparse volume, LVM thin, sparse file).
	Thin bool `json:"thin"`
	// Initiators may connect (their IQNs). Empty: any initiator that knows the CHAP secret.
	Initiators   []string  `json:"initiators,omitempty"`
	CHAPUser     string    `json:"chapUser,omitempty"`
	CHAPPassword string    `json:"chapPassword,omitempty"`
	Device       string    `json:"device,omitempty"` // what backs it: /dev/zvol/…, /dev/vg/lv, a file
	Backstore    string    `json:"backstore,omitempty"`
	IQN          string    `json:"iqn,omitempty"`
	Created      time.Time `json:"created"`
}

func (v Volume) Key() string { return v.Name }

// Owner is a volume's ledger owner.
func Owner(name string) string { return "iscsi:" + name }

var (
	nameRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)
	iqnRE  = regexp.MustCompile(`^(iqn\.\d{4}-\d{2}\.[a-z0-9.-]+(:[A-Za-z0-9.:_-]+)?|eui\.[0-9A-Fa-f]{16}|naa\.[0-9A-Fa-f]{16,32})$`)
	chapRE = regexp.MustCompile(`^[A-Za-z0-9._@-]{1,64}$`)
)

// Validate checks a new volume. CHAP secrets must be 12 to 16 characters (the iSCSI
// initiators of Windows and VMware refuse shorter ones).
func (v *Volume) Validate() error {
	if !nameRE.MatchString(v.Name) {
		return fmt.Errorf("volume name %q: lower-case letters, digits and -, starting with a letter", v.Name)
	}
	if v.Size < 64<<20 {
		return fmt.Errorf("a volume needs at least 64 MB")
	}
	for _, i := range v.Initiators {
		if !iqnRE.MatchString(i) {
			return fmt.Errorf("%q is not an initiator name (iqn.YYYY-MM.domain:name)", i)
		}
	}
	if v.CHAPUser != "" || v.CHAPPassword != "" {
		if !chapRE.MatchString(v.CHAPUser) {
			return fmt.Errorf("CHAP user: letters, digits, . _ @ -")
		}
		if len(v.CHAPPassword) < 12 || len(v.CHAPPassword) > 16 || !chapRE.MatchString(v.CHAPPassword) {
			return fmt.Errorf("the CHAP secret must have 12 to 16 letters or digits")
		}
	}
	if len(v.Initiators) == 0 && v.CHAPUser == "" {
		return fmt.Errorf("allow named initiators, or set a CHAP user and secret: an open volume could be written by anyone on the network")
	}
	return nil
}

// IQNFor is the target name: LIO's own default form, with the volume's name.
func IQNFor(host, name string) string {
	h := strings.ToLower(regexp.MustCompile(`[^A-Za-z0-9.-]`).ReplaceAllString(host, "-"))
	return "iqn.2003-01.org.linux-iscsi." + h + ":" + name
}

// SaveFile is where LIO's configuration is kept for the next boot (Debian patches rtslib-fb
// to use its own folder).
func SaveFile(f platform.Family, osID string) string {
	if f == platform.Debian {
		return "/etc/rtslib-fb-target/saveconfig.json"
	}
	return "/etc/target/saveconfig.json"
}

func tcli(stateDir string, args ...string) []string {
	// targetcli keeps preferences and a history in $HOME/.targetcli: Haznedar's state folder,
	// not root's home.
	return append([]string{"env", "HOME=" + filepath.Join(stateDir, "targetcli"), "targetcli"}, args...)
}

// CreatePlan creates volume *v on pool p and exports it.
func CreatePlan(h *platform.Host, stateDir, host string, p storage.Pool, v *Volume) engine.Plan {
	v.IQN = IQNFor(host, v.Name)
	v.Created = time.Now().UTC()
	pl := engine.Plan{Title: "Create iSCSI volume " + v.Name, Owner: Owner(v.Name)}
	add := func(t, d string, do func(context.Context, *engine.Tx) error) {
		pl.Steps = append(pl.Steps, engine.Step{Title: t, Detail: d, Do: do})
	}
	save := SaveFile(h.OS.Family, h.OS.ID)
	add("Install the iSCSI target tools", "targetcli", func(ctx context.Context, tx *engine.Tx) error {
		if err := os.MkdirAll(filepath.Join(stateDir, "targetcli"), 0o700); err != nil {
			return err
		}
		return tx.NeedPackages(ctx, platform.PkgTarget)
	})
	size := strconv.FormatInt(v.Size, 10)
	switch p.Type {
	case storage.TypeZFS:
		ds := p.Name + "/iscsi-" + v.Name
		add("Create the ZFS volume", "zfs create -V "+size+" "+ds, func(ctx context.Context, tx *engine.Tx) error {
			argv := []string{"zfs", "create", "-V", size, "-o", "volblocksize=16k"}
			if v.Thin {
				argv = append(argv, "-s")
			}
			argv = append(argv, ds)
			// The volume is the person's data: it is destroyed only when they delete it.
			if err := tx.Exec(ctx, "create ZFS volume "+ds, argv, []string{"zfs", "destroy", ds}, true); err != nil {
				return err
			}
			v.Device, v.Backstore = "/dev/zvol/"+ds, "block"
			if h.Init == "openrc" {
				// No udev (Alpine's mdev): the /dev/zvol link is made by a script of the
				// volume's own, now and at every boot before the target restores its exports.
				if err := tx.NeedBaseTool(ctx, platform.PkgZvolID); err != nil {
					return err
				}
				svc := ZvolLinkService(v.Name)
				if err := tx.WriteFile("/etc/init.d/"+svc, []byte(zvolLinkScript(ds)), engine.FileOpts{Mode: 0o755}); err != nil {
					return err
				}
				if err := tx.EnableService(ctx, svc, true); err != nil {
					return err
				}
			}
			_, _ = tx.Run(ctx, "udevadm", "settle")
			return waitFor(ctx, v.Device)
		})
	case storage.TypeLVM:
		add("Create the thin volume", "lvcreate -V "+size+"B -T "+p.Name+"/thinpool", func(ctx context.Context, tx *engine.Tx) error {
			if err := tx.Exec(ctx, "create thin volume "+v.Name, []string{"lvcreate", "-y", "-V", size + "B", "-T", p.Name + "/thinpool", "-n", "iscsi-" + v.Name},
				[]string{"lvremove", "-y", p.Name + "/iscsi-" + v.Name}, true); err != nil {
				return err
			}
			v.Device, v.Backstore = "/dev/"+p.Name+"/iscsi-"+v.Name, "block"
			return nil
		})
	default:
		add("Create the volume file", "a sparse file in the pool", func(ctx context.Context, tx *engine.Tx) error {
			if p.Mountpoint == "" {
				return fmt.Errorf("pool %s has no file system for a volume file", p.Name)
			}
			dir := filepath.Join(p.Mountpoint, ".iscsi")
			if err := tx.Mkdir(dir, 0o700); err != nil {
				return err
			}
			v.Device, v.Backstore = filepath.Join(dir, v.Name+".img"), "fileio"
			return nil
		})
	}
	add("Export it over iSCSI", "targetcli: backstore, target "+v.IQN+", LUN, access", func(ctx context.Context, tx *engine.Tx) error {
		if err := tx.Preserve("iscsi-saveconfig", save); err != nil {
			return err
		}
		if err := tx.Snapshot(save); err != nil {
			return err
		}
		if err := kernelModule(ctx, tx, "target_core_"+map[string]string{"block": "iblock", "fileio": "file"}[v.Backstore]); err != nil {
			return err
		}
		bs := "/backstores/" + v.Backstore
		create := tcli(stateDir, bs, "create", "name="+v.Name, "dev="+v.Device)
		if v.Backstore == "fileio" {
			sparse := "true"
			if !v.Thin {
				sparse = "false"
			}
			create = tcli(stateDir, bs, "create", "name="+v.Name, "file_or_dev="+v.Device, "size="+size, "sparse="+sparse)
		}
		undoBS := [][]string{tcli(stateDir, bs, "delete", v.Name)}
		if v.Backstore == "fileio" {
			// The file is the person's data: only a failed creation removes it again (Keep);
			// deleting the volume with its data removes it, uninstall never does.
			if err := tx.Undoable("volume file "+v.Device, []string{"rm", "-f", v.Device}, true); err != nil {
				return err
			}
		}
		if err := tx.ExecUndoMany(ctx, "iSCSI backstore "+v.Name, create, undoBS, false); err != nil {
			return err
		}
		if err := tx.Exec(ctx, "iSCSI target "+v.IQN, tcli(stateDir, "/iscsi", "create", v.IQN), tcli(stateDir, "/iscsi", "delete", v.IQN), false); err != nil {
			return err
		}
		tpg := "/iscsi/" + v.IQN + "/tpg1"
		if _, err := tx.Run(ctx, tcli(stateDir, tpg+"/luns", "create", bs+"/"+v.Name)...); err != nil {
			return err
		}
		if out, _ := tx.Run(ctx, tcli(stateDir, tpg+"/portals", "ls")...); !strings.Contains(out, ":3260") {
			if _, err := tx.Run(ctx, tcli(stateDir, tpg+"/portals", "create", "0.0.0.0", "3260")...); err != nil {
				return err
			}
		}
		if len(v.Initiators) == 0 {
			if _, err := tx.Run(ctx, tcli(stateDir, tpg, "set", "attribute", "generate_node_acls=1", "demo_mode_write_protect=0", "authentication=1")...); err != nil {
				return err
			}
			if _, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: tcli(stateDir, tpg, "set", "auth", "userid="+v.CHAPUser, "password="+v.CHAPPassword), Secret: true}); err != nil {
				return err
			}
		}
		for _, i := range v.Initiators {
			if _, err := tx.Run(ctx, tcli(stateDir, tpg+"/acls", "create", i)...); err != nil {
				return err
			}
			if v.CHAPUser != "" {
				if _, err := tx.RunCmd(ctx, sysrun.Cmd{Argv: tcli(stateDir, tpg+"/acls/"+i, "set", "auth", "userid="+v.CHAPUser, "password="+v.CHAPPassword), Secret: true}); err != nil {
					return err
				}
			}
		}
		if v.CHAPUser != "" && len(v.Initiators) > 0 {
			if _, err := tx.Run(ctx, tcli(stateDir, tpg, "set", "attribute", "authentication=1")...); err != nil {
				return err
			}
		}
		_, err := tx.Run(ctx, "targetctl", "save")
		return err
	})
	add("Restore the exports at boot and open the port", "the target service; port 3260/tcp", func(ctx context.Context, tx *engine.Tx) error {
		svc := platform.ServiceName(platform.SvcTarget, h.OS.Family)
		if svc != "" {
			if st, _ := tx.Host().Services.State(ctx, svc+".service"); st.Exists {
				if err := tx.NeedService(ctx, svc); err != nil {
					return err
				}
			}
		}
		return tx.NeedPorts(ctx, platform.PortsISCSI...)
	})
	add("Check the export", "targetcli ls", func(ctx context.Context, tx *engine.Tx) error {
		out, err := tx.Run(ctx, tcli(stateDir, "/iscsi/"+v.IQN, "ls")...)
		if err != nil || !strings.Contains(out, v.Name) {
			return fmt.Errorf("the target does not show the volume: %v %s", err, out)
		}
		return nil
	})
	return pl
}

// ZvolLinkService makes /dev/zvol/<pool>/iscsi-<name> on OpenRC.
func ZvolLinkService(name string) string { return "haznedar-zvol-" + name }

// zvolLinkScript links /dev/zvol/<ds> to the /dev/zdN that zvol_id names ds (the numbers can
// change from boot to boot, the dataset name does not). ds is a checked pool and volume name.
func zvolLinkScript(ds string) string {
	link := "/dev/zvol/" + ds
	return fmt.Sprintf(`#!/sbin/openrc-run
# Written by Haznedar; removed with the iSCSI volume.
description='/dev/zvol link of %[1]s'

depend() {
	need zfs-import
	before targetcli
}

start() {
	ebegin 'Linking %[2]s'
	i=0
	while [ $i -lt 20 ]; do
		for z in /dev/zd*; do
			case $z in *p[0-9]*) continue ;; esac
			if [ -b "$z" ] && [ "$(/usr/lib/udev/zvol_id "$z" 2>/dev/null)" = '%[1]s' ]; then
				mkdir -p '%[3]s' && ln -sfn "$z" '%[2]s'
				eend $?
				return
			fi
		done
		i=$((i + 1))
		sleep 0.5
	done
	eend 1 'no ZFS volume %[1]s'
}

stop() {
	rm -f '%[2]s'
	rmdir -p '%[3]s' 2>/dev/null
	return 0
}
`, ds, link, filepath.Dir(link))
}

func waitFor(ctx context.Context, dev string) error {
	// dev is made from a pool name and a checked volume name; nothing outside /dev is waited for.
	if !strings.HasPrefix(dev, "/dev/") || strings.Contains(dev, "..") {
		return fmt.Errorf("internal: %q is not a device path", dev)
	}
	for i := 0; i < 50; i++ {
		if _, err := os.Stat(dev); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return fmt.Errorf("%s did not appear", dev)
}

// DeletePlan stops exporting a volume; with deleteData its data is destroyed too.
func DeletePlan(stateDir string, v Volume, deleteData bool) engine.Plan {
	pl := engine.Plan{Title: "Delete iSCSI volume " + v.Name, Owner: "remove:" + Owner(v.Name)}
	pl.Steps = append(pl.Steps, engine.Step{Title: "Stop exporting it", Detail: "targetcli: delete the target and backstore; save the configuration",
		Do: func(ctx context.Context, tx *engine.Tx) error {
			if err := tx.RemoveOwner(ctx, Owner(v.Name)); err != nil {
				return err
			}
			if _, err := os.Stat("/sys/kernel/config/target/iscsi"); err == nil {
				_, _ = tx.Run(ctx, "targetctl", "save")
			}
			return nil
		}})
	if deleteData {
		pl.Steps = append(pl.Steps, engine.Step{Title: "Delete the volume's data", Detail: v.Device,
			Do: func(ctx context.Context, tx *engine.Tx) error {
				switch {
				case strings.HasPrefix(v.Device, "/dev/zvol/"):
					_, err := tx.Run(ctx, "zfs", "destroy", strings.TrimPrefix(v.Device, "/dev/zvol/"))
					return err
				case v.Backstore == "fileio":
					if !strings.HasSuffix(v.Device, "/.iscsi/"+v.Name+".img") {
						return fmt.Errorf("refusing to delete %s", v.Device)
					}
					return os.Remove(v.Device)
				default:
					_, err := tx.Run(ctx, "lvremove", "-y", strings.TrimPrefix(v.Device, "/dev/"))
					return err
				}
			}})
	}
	return pl
}

// Session is an initiator connected to a volume.
type Session struct {
	Initiator string `json:"initiator"`
	Address   string `json:"address,omitempty"`
}

// Sessions lists who is connected to a target (from targetcli's sessions view).
func Sessions(ctx context.Context, r sysrun.Runner, stateDir, iqn string) []Session {
	var ss []Session
	if out, err := sysrun.Run(ctx, r, tcli(stateDir, "sessions", "detail")...); err == nil {
		ss = parseSessions(out, iqn)
	}
	// A volume open to any initiator with the CHAP secret has no ACLs (generate_node_acls), and
	// targetcli lists no sessions for it; the kernel names them in dynamic_sessions.
	if !strings.ContainsAny(iqn, "/\x00") && !strings.Contains(iqn, "..") {
		b, _ := os.ReadFile(configfs + "/iscsi/" + iqn + "/tpgt_1/dynamic_sessions")
		for _, n := range strings.FieldsFunc(string(b), func(c rune) bool { return c == '\n' || c == 0 || c == ' ' }) {
			known := false
			for _, s := range ss {
				known = known || s.Initiator == n
			}
			if !known {
				ss = append(ss, Session{Initiator: n})
			}
		}
	}
	return ss
}

// configfs is where the kernel's iSCSI target shows its state.
var configfs = "/sys/kernel/config/target"

// parseSessions reads `targetcli sessions detail`. A session does not name its target, only
// the backstores it maps ("mapped-lun: 0 backstore: block/vol1 mode: rw"); Haznedar names the
// backstore like the volume, the last part of the IQN:
//
//	alias: client1	sid: 1 type: Normal session-state: LOGGED_IN
//	    name: iqn.2004-10.com.ubuntu:01:be88 (NOT AUTHENTICATED)
//	    mapped-lun: 0 backstore: block/vol1 mode: rw
//	    address: 192.168.1.20 (TCP)  cid: 0 connection-state: LOGGED_IN
func parseSessions(out, iqn string) []Session {
	vol := iqn[strings.LastIndex(iqn, ":")+1:]
	var ss []Session
	var cur *Session
	mine := false
	flush := func() {
		if cur != nil && mine {
			ss = append(ss, *cur)
		}
	}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "alias:":
			flush()
			cur, mine = &Session{}, false
		case "name:":
			if cur != nil {
				cur.Initiator = f[1]
			}
		case "mapped-lun:":
			for i := range f {
				if f[i] == "backstore:" && i+1 < len(f) && strings.HasSuffix(f[i+1], "/"+vol) {
					mine = true
				}
			}
		case "address:":
			if cur != nil {
				cur.Address = f[1]
			}
		}
	}
	flush()
	return ss
}

// kernelModule makes sure the kernel can store volumes of this kind. Minimal kernels leave the
// module out: openSUSE's kernel-default-base has target_core_mod but not target_core_file or
// target_core_iblock, and targetcli then only says "Invalid argument".
func kernelModule(ctx context.Context, tx *engine.Tx, name string) error {
	if _, err := os.Stat(tx.Path("/sys/module/" + name)); err == nil {
		return nil
	}
	if _, err := tx.Run(ctx, "modprobe", name); err != nil {
		return fmt.Errorf("this kernel has no %s module, which iSCSI volumes need. On openSUSE the small kernel-default-base package leaves it out: install kernel-default and restart the computer", name)
	}
	return nil
}
