package app

import "github.com/onurbaydas/haznedar/internal/platform"

// Feature says whether one capability can be used on this host, and why not.
type Feature struct {
	ID        string `json:"id"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// Features lists every capability with its availability here, so the UI can show what this
// system can do and explain the rest instead of hiding it.
func (a *App) Features() []Feature {
	f := a.Host.OS.Family
	pkg := func(id string, p platform.Pkg) Feature {
		spec, ok := platform.Spec(p, f)
		if a.Host.Pkgs == nil {
			return Feature{ID: id, Reason: "no supported package manager on " + a.Host.OS.Pretty}
		}
		return Feature{ID: id, Available: ok, Reason: spec.Note}
	}
	return []Feature{
		pkg("pool-zfs", platform.PkgZFS),
		pkg("pool-btrfs", platform.PkgBtrfs),
		pkg("pool-mdraid", platform.PkgMdadm),
		pkg("pool-lvm", platform.PkgLVM),
		pkg("encryption", platform.PkgCryptsetup),
		pkg("smb", platform.PkgSamba),
		pkg("nfs", platform.PkgNFSServer),
		pkg("iscsi", platform.PkgTarget),
		pkg("ftp", platform.PkgVsftpd),
		pkg("backup", platform.PkgRestic),
		pkg("cloud-sync", platform.PkgRclone),
		pkg("ups", platform.PkgNUT),
		pkg("directory", platform.PkgSSSD),
		pkg("discovery-wsd", platform.PkgWsdd),
		pkg("discovery-mdns", platform.PkgAvahi),
		pkg("dlna", platform.PkgMiniDLNA),
		pkg("smart", platform.PkgSmart),
		pkg("sftp", platform.PkgOpenSSH),
		pkg("quota", platform.PkgQuota),
		{ID: "webdav", Available: true},
		a.systemdFeature("s3"),
		pkg("replication", platform.PkgOpenSSH),
	}
}

func (a *App) systemdFeature(id string) Feature {
	if a.Host.Init != "systemd" {
		return Feature{ID: id, Reason: "needs systemd; this system uses " + a.Host.Init}
	}
	return Feature{ID: id, Available: true}
}
