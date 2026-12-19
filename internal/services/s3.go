package services

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/fsacl"
	"github.com/onurbaydas/haznedar/internal/platform"
)

// S3 serves a share as S3-compatible object storage with the Versity Gateway (Apache-2.0,
// https://github.com/versity/versitygw), whose posix back end keeps every object as a plain
// file: buckets are the share's folders, so the same files are reachable over SMB and NFS.
// MinIO's community edition was archived in 2026; Garage and SeaweedFS keep objects in their
// own format (decision D18 in PROGRESS.md).
type S3 struct {
	Share     string `json:"share"`
	Port      int    `json:"port,omitempty"` // default 9000
	AccessKey string `json:"accessKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty"`
}

// The Versity Gateway release Haznedar installs, pinned with the SHA-256 sums the project
// published in checksums.txt for it.
const versityVersion = "1.12.0"

var versitySums = map[string]string{
	"amd64": "15b44981a0e50e3c96eaa44c416b396a12122fe3f625e71f2db1c26cf36d508e",
	"arm64": "3d7f2cf798db0d50029af945a713cf0377b67a50d314b0ad3f4b0fe47970d7b6",
}

// Files of the S3 service.
const (
	// In a folder for programs: SELinux labels it bin_t there, so systemd starts it as an
	// unconfined service. Under /usr/local/lib it would be lib_t and run confined as init_t,
	// which may not write to the share (found on AlmaLinux 9).
	VersityBin = "/usr/local/sbin/haznedar-versitygw"
	S3Env      = "/etc/haznedar/s3.env"
	S3Unit     = "haznedar-s3.service"
	S3User     = "haznedar-s3"
)

var keyRE = regexp.MustCompile(`^[A-Za-z0-9+/=_-]{8,128}$`)

func randomKey(n int) string {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

func init() {
	register(Def{ID: "s3", Title: "S3 object storage",
		Default: func() any { return &S3{Port: 9000} },
		Check: func(env Env, s any) error {
			x := s.(*S3)
			if _, ok := versitySums[env.Host.Arch]; !ok {
				return fmt.Errorf("the Versity Gateway has no build for %s", env.Host.Arch)
			}
			if _, ok := shareByName(env, x.Share); !ok {
				return fmt.Errorf("choose the share whose folders become buckets")
			}
			if x.Port == 0 {
				x.Port = 9000
			}
			if x.Port < 1024 || x.Port > 65535 || x.Port == 8421 || x.Port == 8422 {
				return fmt.Errorf("choose a port above 1023 that Haznedar does not use")
			}
			if x.AccessKey == "" {
				x.AccessKey = randomKey(20)
			}
			if x.SecretKey == "" {
				x.SecretKey = randomKey(40)
			}
			if !keyRE.MatchString(x.AccessKey) || !keyRE.MatchString(x.SecretKey) || len(x.SecretKey) < 16 {
				return fmt.Errorf("keys: letters and digits; the secret key at least 16 characters")
			}
			return nil
		},
		Plan: s3Plan,
		Status: func(ctx context.Context, env Env, s any) any {
			st, _ := env.Host.Services.State(ctx, S3Unit)
			return map[string]any{"active": st.Active, "version": versityVersion}
		},
	})
}

// downloadVersity fetches the pinned release and returns the versitygw program from it.
func downloadVersity(ctx context.Context, arch string) ([]byte, error) {
	name := map[string]string{"amd64": "x86_64", "arm64": "arm64"}[arch]
	url := fmt.Sprintf("https://github.com/versity/versitygw/releases/download/v%s/versitygw_v%s_Linux_%s.tar.gz", versityVersion, versityVersion, name)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not download the Versity Gateway: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("could not download the Versity Gateway: %s", resp.Status)
	}
	tgz, err := io.ReadAll(io.LimitReader(resp.Body, 200<<20))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(tgz)
	if hex.EncodeToString(sum[:]) != versitySums[arch] {
		return nil, fmt.Errorf("the downloaded Versity Gateway does not match its published checksum; nothing was installed")
	}
	zr, err := gzip.NewReader(strings.NewReader(string(tgz)))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err != nil {
			return nil, fmt.Errorf("no versitygw program in the release archive")
		}
		if filepath.Base(h.Name) == "versitygw" && h.Typeflag == tar.TypeReg {
			return io.ReadAll(io.LimitReader(tr, 300<<20))
		}
	}
}

// s3Unit is the gateway's unit. The certificate and key are Haznedar's (root only); the
// service gets a copy in its own runtime directory, which systemd removes when it stops.
// LoadCredential= would do the same, but only from systemd 247 on (RHEL 8 has 239); the "+"
// prefix, which runs the copy with full privileges, works from 231 on.
func s3Unit(x *S3, root, stateDir string) string {
	return fmt.Sprintf(`# Written by Haznedar; removed when S3 is turned off.
[Unit]
Description=Haznedar S3 object storage (Versity Gateway %s)
Documentation=https://github.com/versity/versitygw
After=network-online.target local-fs.target
Wants=network-online.target
RequiresMountsFor=%s

[Service]
User=%s
Group=%s
EnvironmentFile=%s
RuntimeDirectory=haznedar-s3
RuntimeDirectoryMode=0700
ExecStartPre=+/usr/bin/install -m 0400 -o %s -g %s %s/tls.crt %s/tls.key /run/haznedar-s3/
ExecStart=%s --port :%d --cert /run/haznedar-s3/tls.crt --key /run/haznedar-s3/tls.key posix %s
Restart=on-failure
RestartSec=3
NoNewPrivileges=yes
ProtectSystem=strict
ReadWritePaths=%s
ProtectHome=yes
PrivateTmp=yes

[Install]
WantedBy=multi-user.target
`, versityVersion, root, S3User, S3User, S3Env, S3User, S3User, stateDir, stateDir, VersityBin, x.Port, root, root)
}

func s3Plan(env Env, s any) engine.Plan {
	x := s.(*S3)
	sh, _ := shareByName(env, x.Share)
	p := newPlan("Set up S3 object storage", Owner("s3"))
	var bin []byte
	p.add("Download the Versity Gateway "+versityVersion, "from its GitHub release, checked against the pinned SHA-256", func(ctx context.Context, tx *engine.Tx) error {
		if b, err := os.ReadFile(tx.Path(VersityBin)); err == nil {
			bin = b
			return nil
		}
		var err error
		bin, err = downloadVersity(ctx, env.Host.Arch)
		return err
	})
	p.add("Install it", VersityBin, func(ctx context.Context, tx *engine.Tx) error {
		return tx.WriteFile(VersityBin, bin, engine.FileOpts{Mode: 0o755})
	})
	p.add("Create its service account", "system user "+S3User+" (the gateway never runs as root)", func(ctx context.Context, tx *engine.Tx) error {
		if _, err := tx.Run(ctx, "getent", "passwd", S3User); err == nil {
			return nil
		}
		shell := "/usr/sbin/nologin"
		if _, err := os.Stat(tx.Path(shell)); err != nil {
			shell = "/sbin/nologin"
		}
		if err := tx.NeedBaseTool(ctx, platform.PkgShadow); err != nil {
			return err
		}
		return tx.ExecUndoMany(ctx, "create user "+S3User, []string{"useradd", "--system", "--no-create-home", "--home-dir", "/nonexistent", "--shell", shell, "--user-group", S3User},
			[][]string{{"sh", "-c", "id -u " + S3User + " >/dev/null 2>&1 || exit 0; exec userdel " + S3User}, {"sh", "-c", "getent group " + S3User + " >/dev/null && groupdel " + S3User + " || true"}}, false)
	})
	p.add("Let it read and write the share", "ACL for "+S3User+" on "+sh.Path, func(ctx context.Context, tx *engine.Tx) error {
		t := tx.As(Owner("s3") + "/share:" + sh.Name)
		if hasPart(env, Owner("s3")+"/share:"+sh.Name) {
			return nil
		}
		for _, part := range env.Parts {
			if strings.HasPrefix(part, Owner("s3")+"/share:") {
				if err := tx.RemoveOwner(ctx, part); err != nil {
					return err
				}
			}
		}
		return t.Exec(ctx, "S3 may use "+sh.Path,
			fsacl.Tree(sh.Path, "-m", "u:"+S3User+":rwX,d:u:"+S3User+":rwX"),
			fsacl.Tree(sh.Path, "-x", "u:"+S3User+",d:u:"+S3User), false)
	})
	p.add("Write the service", S3Env+", "+S3Unit, func(ctx context.Context, tx *engine.Tx) error {
		if err := tx.Mkdir("/etc/haznedar", 0o755); err != nil {
			return err
		}
		envf := fmt.Sprintf("# Written by Haznedar; removed when S3 is turned off.\nROOT_ACCESS_KEY=%s\nROOT_SECRET_KEY=%s\n", x.AccessKey, x.SecretKey)
		if err := tx.WriteFile(S3Env, []byte(envf), engine.FileOpts{Mode: 0o600, Reload: []string{S3Unit}}); err != nil {
			return err
		}
		if tx.Host().Init == "openrc" {
			return tx.WriteFile(openrcPath(S3Unit), []byte(s3OpenRC(x, sh.Path, env.StateDir)), engine.FileOpts{Mode: 0o755})
		}
		return tx.WriteFile("/etc/systemd/system/"+S3Unit, []byte(s3Unit(x, sh.Path, env.StateDir)), engine.FileOpts{Unit: true})
	})
	if env.Host.SELinux {
		p.add("Label the program (SELinux)", "restorecon "+VersityBin, func(ctx context.Context, tx *engine.Tx) error {
			_, _ = tx.Run(ctx, "restorecon", VersityBin)
			return nil
		})
	}
	p.add("Start S3", fmt.Sprintf("%s; port %d/tcp", S3Unit, x.Port), func(ctx context.Context, tx *engine.Tx) error {
		if err := tx.EnableService(ctx, S3Unit, true); err != nil {
			return err
		}
		if err := tx.Host().Services.Restart(ctx, S3Unit); err != nil {
			return err
		}
		if err := tx.NeedPorts(ctx, platform.Port(fmt.Sprintf("%d/tcp", x.Port))); err != nil {
			return err
		}
		for i := 0; i < 20; i++ {
			if st, _ := tx.Host().Services.State(ctx, S3Unit); st.Active {
				sleep(ctx, 1)
				if st2, _ := tx.Host().Services.State(ctx, S3Unit); st2.Active {
					return nil
				}
			}
			sleep(ctx, 1)
		}
		if tx.Host().Init == "openrc" {
			return fmt.Errorf("the S3 service does not stay running; its messages are in the system log (tag haznedar-s3)")
		}
		out, _ := tx.Run(ctx, "journalctl", "-u", S3Unit, "-n", "20", "--no-pager")
		return fmt.Errorf("the S3 service does not stay running: %s", out)
	})
	return p.Plan
}
