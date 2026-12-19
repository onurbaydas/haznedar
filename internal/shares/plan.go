package shares

import (
	"context"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/onurbaydas/haznedar/internal/engine"
	"github.com/onurbaydas/haznedar/internal/fsacl"
	"github.com/onurbaydas/haznedar/internal/platform"
	"github.com/onurbaydas/haznedar/internal/snapshots"
	"github.com/onurbaydas/haznedar/internal/storage"
)

// Files Haznedar owns for Samba and NFS.
const (
	SMBMain    = "/etc/samba/smb.conf"
	SMBInclude = "/etc/samba/haznedar.conf"
	SMBDir     = "/etc/samba/haznedar.d"
	ExportsDir = "/etc/exports.d"
)

func smbFile(name string) string     { return SMBDir + "/" + name + ".conf" }
func exportsFile(name string) string { return ExportsDir + "/haznedar-" + name + ".exports" }

// SMBOwner and NFSOwner are the ledger owners of a share's protocol parts.
func SMBOwner(name string) string { return "share:" + name + "/smb" }
func NFSOwner(name string) string { return "share:" + name + "/nfs" }

// Plan creates share s on pool p, or changes it when old is not nil. Every protocol part is
// recorded under its own owner so turning one off removes exactly its pieces.
func Plan(h *platform.Host, p storage.Pool, s *Share, old *Share) engine.Plan {
	title := "Create share " + s.Name
	if old != nil {
		title = "Change share " + s.Name
	}
	pl := engine.Plan{Title: title, Owner: s.Owner()}
	add := func(t, d string, do func(context.Context, *engine.Tx) error) {
		pl.Steps = append(pl.Steps, engine.Step{Title: t, Detail: d, Do: do})
	}
	fam := h.OS.Family

	add("Install what the share needs", "Samba, NFS server, ACL tools as needed", func(ctx context.Context, tx *engine.Tx) error {
		pk := []platform.Pkg{platform.PkgACL}
		if s.SMB.Enabled {
			pk = append(pk, platform.PkgSamba)
		}
		if s.NFS.Enabled {
			pk = append(pk, platform.PkgNFSServer)
		}
		if h.SELinux && s.SMB.Enabled {
			pk = append(pk, platform.PkgSemanage)
		}
		return tx.NeedPackages(ctx, pk...)
	})

	if old == nil {
		add("Create the folder", folderDetail(p, s), func(ctx context.Context, tx *engine.Tx) error { return createFolder(ctx, tx, p, s) })
	}
	add("Set who may read and write", "POSIX ACLs: "+ACLSpec(*s), func(ctx context.Context, tx *engine.Tx) error { return applyACL(ctx, tx, s, old) })
	if old == nil || old.QuotaBytes != s.QuotaBytes {
		add("Set the size limit", quotaDetail(p, s), func(ctx context.Context, tx *engine.Tx) error { return setQuota(ctx, tx, p, s) })
	}
	if h.SELinux && s.SMB.Enabled && (old == nil || !old.SMB.Enabled) {
		add("Label the folder for Samba (SELinux)", "semanage fcontext -a -t samba_share_t; restorecon", func(ctx context.Context, tx *engine.Tx) error {
			return selinuxLabel(ctx, tx.As(SMBOwner(s.Name)), s.Path)
		})
	}

	if s.SMB.Enabled {
		add("Share it over SMB", "write "+smbFile(s.Name)+", include it from "+SMBMain+", check with testparm", func(ctx context.Context, tx *engine.Tx) error {
			return smbOn(ctx, tx.As(SMBOwner(s.Name)), fam, s)
		})
	} else if old != nil && old.SMB.Enabled {
		add("Stop sharing it over SMB", "remove "+smbFile(s.Name), func(ctx context.Context, tx *engine.Tx) error {
			if err := tx.RemoveOwner(ctx, SMBOwner(s.Name)); err != nil {
				return err
			}
			return reloadSamba(ctx, tx, fam)
		})
	}
	if s.NFS.Enabled {
		add("Share it over NFS", "write "+exportsFile(s.Name)+", exportfs -ra", func(ctx context.Context, tx *engine.Tx) error {
			return nfsOn(ctx, tx.As(NFSOwner(s.Name)), fam, s)
		})
	} else if old != nil && old.NFS.Enabled {
		add("Stop sharing it over NFS", "remove "+exportsFile(s.Name)+", exportfs -ra", func(ctx context.Context, tx *engine.Tx) error {
			if err := tx.RemoveOwner(ctx, NFSOwner(s.Name)); err != nil {
				return err
			}
			_, err := tx.Run(ctx, "exportfs", "-ra")
			return err
		})
	}
	add("Check that it is served", "Samba lists the share; the NFS export table has the folder", func(ctx context.Context, tx *engine.Tx) error {
		return verify(ctx, tx, s)
	})
	return pl
}

func folderDetail(p storage.Pool, s *Share) string {
	switch p.Type {
	case storage.TypeZFS:
		return "zfs create " + p.Name + "/" + s.Name
	case storage.TypeBtrfs:
		return "btrfs subvolume create " + filepath.Join(p.Mountpoint, s.Name)
	}
	return "mkdir " + filepath.Join(p.Mountpoint, s.Name)
}

func quotaDetail(p storage.Pool, s *Share) string {
	if s.QuotaBytes == 0 {
		return "no limit"
	}
	switch p.Type {
	case storage.TypeZFS:
		return "zfs set refquota"
	case storage.TypeBtrfs:
		return "btrfs qgroup limit"
	}
	return "project quota"
}

func createFolder(ctx context.Context, tx *engine.Tx, p storage.Pool, s *Share) error {
	if p.Mountpoint == "" {
		return fmt.Errorf("pool %s has no file system to put a share on", p.Name)
	}
	// Validate allows no "/" or ".." in a name; checked here too, as the folder is created here.
	if strings.ContainsAny(s.Name, "/\\") || strings.Contains(s.Name, "..") {
		return fmt.Errorf("share name %q", s.Name)
	}
	s.Path = filepath.Join(p.Mountpoint, s.Name)
	if _, err := os.Stat(tx.Path(s.Path)); err == nil {
		// An existing folder is shared as it is (its files are the user's).
		return nil
	}
	switch p.Type {
	case storage.TypeZFS:
		s.Dataset = p.Name + "/" + s.Name
		return tx.Exec(ctx, "create dataset "+s.Dataset, []string{"zfs", "create", s.Dataset}, []string{"zfs", "destroy", s.Dataset}, true)
	case storage.TypeBtrfs:
		s.Subvolume = true
		return tx.Exec(ctx, "create subvolume "+s.Path, []string{"btrfs", "subvolume", "create", s.Path}, []string{"btrfs", "subvolume", "delete", s.Path}, true)
	}
	return tx.Mkdir(s.Path, 0o2770)
}

func applyACL(ctx context.Context, tx *engine.Tx, s *Share, old *Share) error {
	if _, err := tx.Run(ctx, "chmod", "2770", s.Path); err != nil {
		return err
	}
	// Users and groups that lost access lose it on existing files too.
	if old != nil {
		var drop []string
		for u := range old.Users {
			if _, ok := s.Users[u]; !ok {
				drop = append(drop, "u:"+u, "d:u:"+u)
			}
		}
		for g := range old.Groups {
			if _, ok := s.Groups[g]; !ok {
				drop = append(drop, "g:"+g, "d:g:"+g)
			}
		}
		if len(drop) > 0 {
			if _, err := tx.Run(ctx, fsacl.Tree(s.Path, "-x", strings.Join(drop, ","))...); err != nil {
				return err
			}
		}
	}
	spec := ACLSpec(*s)
	if s.SMB.Guest != "" {
		perm := "rX"
		if s.SMB.Guest == ReadWrite {
			perm = "rwX"
		}
		spec += ",u:nobody:" + perm + ",d:u:nobody:" + perm
	}
	args := []string{"setfacl", "-m", spec, s.Path}
	if old != nil {
		args = fsacl.Tree(s.Path, "-m", spec)
	}
	_, err := tx.Run(ctx, args...)
	return err
}

func setQuota(ctx context.Context, tx *engine.Tx, p storage.Pool, s *Share) error {
	switch {
	case s.Dataset != "":
		v := "none"
		if s.QuotaBytes > 0 {
			v = strconv.FormatInt(s.QuotaBytes, 10)
		}
		_, err := tx.Run(ctx, "zfs", "set", "refquota="+v, s.Dataset)
		return err
	case s.Subvolume:
		if s.QuotaBytes == 0 {
			_, _ = tx.Run(ctx, "btrfs", "qgroup", "limit", "none", s.Path)
			return nil
		}
		// Quota groups must be on for the file system; turning them on is harmless.
		if _, err := tx.Run(ctx, "btrfs", "quota", "enable", p.Mountpoint); err != nil {
			return err
		}
		_, err := tx.Run(ctx, "btrfs", "qgroup", "limit", strconv.FormatInt(s.QuotaBytes, 10), s.Path)
		return err
	case s.QuotaBytes > 0:
		return fmt.Errorf("size limits need a ZFS or Btrfs pool; on %s use a pool of its own for this share", p.Type)
	}
	return nil
}

// selinuxPolicy reads SELINUXTYPE from /etc/selinux/config (normally "targeted").
func selinuxPolicy(tx *engine.Tx) string {
	b, _ := os.ReadFile(tx.Path("/etc/selinux/config"))
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "SELINUXTYPE="); ok && v != "" {
			return strings.Trim(v, `"`)
		}
	}
	return "targeted"
}

// selinuxFiles lists every file semanage may rewrite when a file context is added or removed:
// the local context lists, the policy store's build outputs and the binary policy itself. A
// rebuilt policy is not byte-identical to the distribution's, so all of them are kept and put
// back together when the last label Haznedar added is gone.
func selinuxFiles(tx *engine.Tx) []string {
	pol := selinuxPolicy(tx)
	var files []string
	for _, f := range []string{"file_contexts", "file_contexts.bin", "file_contexts.homedirs", "file_contexts.homedirs.bin", "file_contexts.local", "file_contexts.local.bin"} {
		files = append(files, "/etc/selinux/"+pol+"/contexts/files/"+f)
	}
	for _, store := range []string{"/var/lib/selinux/" + pol + "/active", "/etc/selinux/" + pol + "/active"} {
		if _, err := os.Stat(tx.Path(store)); err != nil {
			continue
		}
		for _, f := range []string{"file_contexts.local", "commit_num", "policy.kern", "policy.linked", "modules_checksum",
			"seusers.linked", "users_extra.linked", "seusers", "users_extra", "file_contexts", "file_contexts.homedirs", "homedir_template"} {
			files = append(files, store+"/"+f)
		}
	}
	if ents, err := os.ReadDir(tx.Path("/etc/selinux/" + pol + "/policy")); err == nil {
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), "policy.") {
				files = append(files, "/etc/selinux/"+pol+"/policy/"+e.Name())
			}
		}
	}
	return files
}

func selinuxLabel(ctx context.Context, tx *engine.Tx, path string) error {
	for _, f := range selinuxFiles(tx) {
		if err := tx.Preserve("selinux-policy:"+f, f); err != nil {
			return err
		}
		// And the state just before this change, should this very change fail.
		if err := tx.Snapshot(f); err != nil {
			return err
		}
	}
	spec := path + "(/.*)?"
	out, _ := tx.Run(ctx, "semanage", "fcontext", "-l", "-C")
	if !strings.Contains(out, spec) {
		if err := tx.Exec(ctx, "SELinux label for "+path, []string{"semanage", "fcontext", "-a", "-t", "samba_share_t", spec},
			[]string{"semanage", "fcontext", "-d", spec}, false); err != nil {
			return err
		}
	}
	_, err := tx.Run(ctx, "restorecon", "-R", path)
	return err
}

// EnsureSMBConf gives Samba a minimal smb.conf where the distribution ships none (Arch). The
// file is shared: it stays while any share or user needs Samba.
func EnsureSMBConf(tx *engine.Tx) error {
	if _, err := os.Stat(tx.Path(SMBMain)); err == nil {
		return nil
	}
	conf := `# Written by Haznedar because this system had no smb.conf. Haznedar's shares are in
# /etc/samba/haznedar.conf; this file is removed with the last of them.
[global]
   workgroup = WORKGROUP
   server role = standalone server
   server string = %h
   passdb backend = tdbsam
   map to guest = Bad User
   log file = /var/log/samba/%m.log
   max log size = 1000
`
	return tx.WriteSharedFile("smbconf", SMBMain, []byte(conf), engine.FileOpts{})
}

func smbOn(ctx context.Context, tx *engine.Tx, fam platform.Family, s *Share) error {
	if err := EnsureSMBConf(tx); err != nil {
		return err
	}
	if err := tx.Mkdir(SMBDir, 0o755); err != nil {
		return err
	}
	svc := platform.ServiceName(platform.SvcSamba, fam)
	if err := tx.WriteFile(smbFile(s.Name), []byte(SMBConf(*s)), engine.FileOpts{Reload: []string{svc}}); err != nil {
		return err
	}
	// The share's include goes into Haznedar's own file; smb.conf gets one include line, at
	// its end so it cannot pull the admin's [global] lines into a share section.
	if err := tx.EnsureLine(SMBInclude, "include = "+smbFile(s.Name), ""); err != nil {
		return err
	}
	if err := tx.EnsureLine(SMBMain, "include = "+SMBInclude, ""); err != nil {
		return err
	}
	if out, err := tx.Run(ctx, "testparm", "-s", "--suppress-prompt", tx.Path(SMBMain)); err != nil {
		return fmt.Errorf("Samba rejects the configuration: %v %s", err, out)
	}
	if err := tx.NeedService(ctx, svc); err != nil {
		return err
	}
	if err := reloadSamba(ctx, tx, fam); err != nil {
		return err
	}
	return tx.NeedPorts(ctx, "445/tcp")
}

func reloadSamba(ctx context.Context, tx *engine.Tx, fam platform.Family) error {
	// smbcontrol reload-config makes running smbd processes reread smb.conf without
	// disconnecting anyone.
	if _, err := tx.Run(ctx, "smbcontrol", "all", "reload-config"); err == nil {
		return nil
	}
	svc := platform.ServiceName(platform.SvcSamba, fam)
	if st, _ := tx.Host().Services.State(ctx, svc); st.Active {
		return tx.Reload(ctx, svc)
	}
	return nil
}

func nfsOn(ctx context.Context, tx *engine.Tx, fam platform.Family, s *Share) error {
	if err := tx.Mkdir(ExportsDir, 0o755); err != nil {
		return err
	}
	// OpenZFS's share code takes a lock file in /etc/exports.d whenever it exists.
	if err := tx.WillCreate(ExportsDir + "/zfs.exports.lock"); err != nil {
		return err
	}
	if err := tx.WriteFile(exportsFile(s.Name), []byte(Exports(*s, lookupIDs)), engine.FileOpts{}); err != nil {
		return err
	}
	if _, err := tx.Run(ctx, "modprobe", "nfsd"); err != nil {
		return fmt.Errorf("the running kernel cannot load the NFS server module (%v); if the kernel was updated since the last restart, restart the server first", err)
	}
	svc := platform.ServiceName(platform.SvcNFS, fam)
	if err := tx.NeedService(ctx, svc); err != nil {
		return err
	}
	if _, err := tx.Run(ctx, "exportfs", "-ra"); err != nil {
		return fmt.Errorf("the NFS server rejects the export: %w", err)
	}
	ports := []platform.Port{"2049/tcp"}
	for _, c := range s.NFS.Clients {
		if c.Security == "sys" {
			// NFSv3 clients also need rpcbind and mountd.
			ports = append(ports, "111/tcp", "111/udp", "20048/tcp", "20048/udp")
			break
		}
	}
	return tx.NeedPorts(ctx, ports...)
}

func verify(ctx context.Context, tx *engine.Tx, s *Share) error {
	if s.SMB.Enabled {
		out, err := tx.Run(ctx, "testparm", "-s", "--suppress-prompt", "--section-name="+s.Name, tx.Path(SMBMain))
		if err != nil || !strings.Contains(out, "path = "+s.Path) {
			return fmt.Errorf("Samba does not serve [%s] after the change", s.Name)
		}
	}
	if s.NFS.Enabled {
		out, err := tx.Run(ctx, "exportfs", "-v")
		if err != nil || !strings.Contains(out, s.Path) {
			return fmt.Errorf("NFS does not export %s after the change", s.Path)
		}
	}
	return nil
}

func lookupIDs(name string) (int, int, bool) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, 0, false
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	return uid, gid, true
}

// RemovePlan deletes a share: its SMB and NFS parts always, its folder and files only with
// deleteData (which needs the share's name typed as confirmation).
func RemovePlan(s Share, deleteData bool, fam platform.Family) engine.Plan {
	pl := engine.Plan{Title: "Delete share " + s.Name, Owner: "remove:" + s.Owner()}
	pl.Steps = append(pl.Steps, engine.Step{Title: "Stop sharing it", Detail: "remove its Samba and NFS configuration",
		Do: func(ctx context.Context, tx *engine.Tx) error {
			for _, o := range []string{SMBOwner(s.Name), NFSOwner(s.Name)} {
				if err := tx.RemoveOwner(ctx, o); err != nil {
					return err
				}
			}
			if s.NFS.Enabled {
				_, _ = tx.Run(ctx, "exportfs", "-ra")
			}
			if s.SMB.Enabled {
				_ = reloadSamba(ctx, tx, fam)
			}
			return nil
		}})
	if deleteData {
		pl.Steps = append(pl.Steps, engine.Step{Title: "Delete the folder and every file in it", Detail: deleteDetail(s),
			Do: func(ctx context.Context, tx *engine.Tx) error {
				switch {
				case s.Dataset != "":
					if _, err := tx.Run(ctx, "zfs", "destroy", "-r", s.Dataset); err != nil {
						return err
					}
				case s.Subvolume:
					// Btrfs refuses to delete a subvolume that holds others: snapshots first.
					if err := snapshots.DestroyAllBtrfs(ctx, tx.Host().Runner, s.Path); err != nil {
						return err
					}
					if _, err := tx.Run(ctx, "btrfs", "subvolume", "delete", s.Path); err != nil {
						return err
					}
				default:
					if !strings.HasPrefix(s.Path, storage.MountRoot+"/") || strings.Count(s.Path, "/") < 4 {
						return fmt.Errorf("refusing to delete %s: not a share folder inside a Haznedar pool", s.Path)
					}
					if err := os.RemoveAll(tx.Path(s.Path)); err != nil {
						return err
					}
				}
				return tx.RemoveOwner(ctx, s.Owner())
			}})
	} else {
		pl.Steps = append(pl.Steps, engine.Step{Title: "Keep the folder and its files", Detail: s.Path + " stays as it is",
			Do: func(ctx context.Context, tx *engine.Tx) error {
				// Forget the folder's records without undoing them: the files stay.
				return tx.ForgetOwner(ctx, s.Owner())
			}})
	}
	return pl
}

func deleteDetail(s Share) string {
	switch {
	case s.Dataset != "":
		return "zfs destroy -r " + s.Dataset + " (with its snapshots)"
	case s.Subvolume:
		return "btrfs subvolume delete " + s.Path + " (its snapshots first)"
	}
	return "rm -r " + s.Path
}

// SortedUsers lists the users with access, for display.
func SortedUsers(s Share) []string {
	out := sortedKeys(s.Users)
	sort.Strings(out)
	return out
}
