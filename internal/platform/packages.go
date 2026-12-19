package platform

import "strings"

// Pkg is a logical package: one capability, named the same way on every system.
type Pkg string

const (
	PkgSamba       Pkg = "samba"
	PkgSmbClient   Pkg = "smbclient"
	PkgNFSServer   Pkg = "nfs-server"
	PkgSmart       Pkg = "smartmontools"
	PkgMdadm       Pkg = "mdadm"
	PkgLVM         Pkg = "lvm2"
	PkgBtrfs       Pkg = "btrfs-progs"
	PkgXFS         Pkg = "xfsprogs"
	PkgE2fs        Pkg = "e2fsprogs"
	PkgZFS         Pkg = "zfs"
	PkgCryptsetup  Pkg = "cryptsetup"
	PkgTarget      Pkg = "targetcli"
	PkgISCSIClient Pkg = "iscsi-initiator"
	PkgVsftpd      Pkg = "vsftpd"
	PkgRsync       Pkg = "rsync"
	PkgRestic      Pkg = "restic"
	PkgRclone      Pkg = "rclone"
	PkgNUT         Pkg = "nut"
	PkgACL         Pkg = "acl"
	PkgQuota       Pkg = "quota"
	PkgAvahi       Pkg = "avahi"
	PkgWsdd        Pkg = "wsdd"
	PkgWsddServer  Pkg = "wsdd-server" // Debian/Ubuntu: the systemd service, split from wsdd in 0.7.1
	PkgRealmd      Pkg = "realmd"
	PkgSSSD        Pkg = "sssd"
	PkgADCli       Pkg = "adcli"
	PkgKrb5        Pkg = "krb5-client"
	PkgNVMe        Pkg = "nvme-cli"
	PkgHdparm      Pkg = "hdparm"
	PkgMiniDLNA    Pkg = "minidlna"
	PkgOpenSSH     Pkg = "openssh-server"
	PkgNFSClient   Pkg = "nfs-client"
	PkgCIFSUtils   Pkg = "cifs-utils"
	PkgSnapperLike Pkg = "parted"
	PkgDosfstools  Pkg = "dosfstools"
	PkgExfat       Pkg = "exfatprogs"
	PkgNtfs        Pkg = "ntfs-3g"
	PkgMsmtp       Pkg = "msmtp"
	PkgSemanage    Pkg = "semanage"
	PkgWinbind     Pkg = "winbind"
	// PkgDiskTools: util-linux's lsblk, findmnt, wipefs and blkid, where the base system has
	// only busybox's versions, which lack the options Haznedar uses (Alpine).
	PkgDiskTools Pkg = "disk-tools"
	// PkgShadow: useradd, usermod, groupadd and gpasswd, where the base system has only
	// busybox's adduser and addgroup (Alpine).
	PkgShadow Pkg = "shadow"
	// zvol_id, to name ZFS volumes under /dev/zvol where there is no udev (Alpine).
	PkgZvolID Pkg = "zvol-id"
)

// PkgSpec says how a logical package is installed on a family.
type PkgSpec struct {
	Names []string // distribution package names; empty means not available
	// Repo names an extra repository that must be enabled first ("epel", "contrib",
	// "openzfs"). Enabling it is part of the same transaction and undone with it.
	Repo string
	Note string // why it is missing or what is special about it
}

// pkgTable maps logical packages to their names per family. Names were checked on the test
// systems listed in docs/support-matrix.md; a missing entry means "not packaged there".
var pkgTable = map[Pkg]map[Family]PkgSpec{
	PkgSamba: {
		Debian: {Names: []string{"samba"}}, RHEL: {Names: []string{"samba"}}, Fedora: {Names: []string{"samba"}},
		SUSE: {Names: []string{"samba"}}, Arch: {Names: []string{"samba"}}, Alpine: {Names: []string{"samba"}},
	},
	PkgSmbClient: {
		Debian: {Names: []string{"smbclient"}}, RHEL: {Names: []string{"samba-client"}}, Fedora: {Names: []string{"samba-client"}},
		SUSE: {Names: []string{"samba-client"}}, Arch: {Names: []string{"smbclient"}}, Alpine: {Names: []string{"samba-client"}},
	},
	PkgNFSServer: {
		Debian: {Names: []string{"nfs-kernel-server"}}, RHEL: {Names: []string{"nfs-utils"}}, Fedora: {Names: []string{"nfs-utils"}},
		SUSE: {Names: []string{"nfs-kernel-server"}}, Arch: {Names: []string{"nfs-utils"}}, Alpine: {Names: []string{"nfs-utils"}},
	},
	PkgNFSClient: {
		Debian: {Names: []string{"nfs-common"}}, RHEL: {Names: []string{"nfs-utils"}}, Fedora: {Names: []string{"nfs-utils"}},
		SUSE: {Names: []string{"nfs-client"}}, Arch: {Names: []string{"nfs-utils"}}, Alpine: {Names: []string{"nfs-utils"}},
	},
	PkgCIFSUtils:   same("cifs-utils"),
	PkgSmart:       same("smartmontools"),
	PkgMdadm:       same("mdadm"),
	PkgLVM:         same("lvm2"),
	PkgXFS:         same("xfsprogs"),
	PkgE2fs:        same("e2fsprogs"),
	PkgCryptsetup:  same("cryptsetup"),
	PkgRsync:       same("rsync"),
	PkgACL:         same("acl"),
	PkgHdparm:      same("hdparm"),
	PkgNVMe:        same("nvme-cli"),
	PkgSnapperLike: same("parted"),
	PkgDosfstools:  same("dosfstools"),
	PkgExfat:       same("exfatprogs"),
	PkgMsmtp:       same("msmtp"),
	PkgBtrfs: {
		Debian: {Names: []string{"btrfs-progs"}}, Fedora: {Names: []string{"btrfs-progs"}},
		SUSE: {Names: []string{"btrfsprogs"}}, Arch: {Names: []string{"btrfs-progs"}}, Alpine: {Names: []string{"btrfs-progs"}},
		RHEL: {Note: "Red Hat removed Btrfs from RHEL 8 and later; the kernel has no Btrfs driver"},
	},
	PkgZFS: {
		Debian: {Names: []string{"zfsutils-linux"}, Repo: "contrib", Note: "Ubuntu ships the module in its kernel; Debian builds it with DKMS (zfs-dkms) from contrib"},
		RHEL:   {Names: []string{"zfs"}, Repo: "openzfs", Note: "from the OpenZFS repository (kABI-tracking kmod)"},
		Fedora: {Names: []string{"zfs"}, Repo: "openzfs", Note: "from the OpenZFS repository (DKMS); new Fedora kernels can be ahead of OpenZFS"},
		Arch:   {Note: "OpenZFS is not in the Arch repositories (only in the AUR, which Haznedar does not build from)"},
		SUSE:   {Note: "OpenZFS is only in the filesystems community repository, without signed kernel modules"},
		Alpine: {Names: []string{"zfs", "zfs-lts"}},
	},
	PkgDiskTools: {
		Alpine: {Names: []string{"lsblk", "findmnt", "wipefs", "blkid"}},
	},
	PkgShadow: {
		Alpine: {Names: []string{"shadow"}},
	},
	PkgZvolID: {
		Alpine: {Names: []string{"zfs-udev"}},
	},
	PkgTarget: {
		Debian: {Names: []string{"targetcli-fb"}}, RHEL: {Names: []string{"targetcli"}}, Fedora: {Names: []string{"targetcli"}},
		SUSE: {Names: []string{"python3-targetcli-fb"}},
		Arch: {Note: "targetcli-fb is only in the AUR"}, Alpine: {Names: []string{"targetcli"}},
	},
	PkgISCSIClient: {
		Debian: {Names: []string{"open-iscsi"}}, RHEL: {Names: []string{"iscsi-initiator-utils"}}, Fedora: {Names: []string{"iscsi-initiator-utils"}},
		SUSE: {Names: []string{"open-iscsi"}}, Arch: {Names: []string{"open-iscsi"}}, Alpine: {Names: []string{"open-iscsi"}},
	},
	PkgVsftpd: same("vsftpd"),
	PkgRestic: {
		Debian: {Names: []string{"restic"}}, RHEL: {Names: []string{"restic"}, Repo: "epel"}, Fedora: {Names: []string{"restic"}},
		SUSE: {Names: []string{"restic"}}, Arch: {Names: []string{"restic"}}, Alpine: {Names: []string{"restic"}},
	},
	PkgRclone: {
		Debian: {Names: []string{"rclone"}}, RHEL: {Names: []string{"rclone"}, Repo: "epel"}, Fedora: {Names: []string{"rclone"}},
		SUSE: {Names: []string{"rclone"}}, Arch: {Names: []string{"rclone"}}, Alpine: {Names: []string{"rclone"}},
	},
	PkgNUT: {
		Debian: {Names: []string{"nut-server", "nut-client"}}, RHEL: {Names: []string{"nut", "nut-client"}, Repo: "epel"},
		Fedora: {Names: []string{"nut", "nut-client"}}, SUSE: {Names: []string{"nut"}}, Arch: {Names: []string{"nut"}}, Alpine: {Names: []string{"nut"}},
	},
	PkgQuota: {
		Debian: {Names: []string{"quota"}}, RHEL: {Names: []string{"quota"}}, Fedora: {Names: []string{"quota"}},
		SUSE: {Names: []string{"quota"}}, Arch: {Names: []string{"quota-tools"}}, Alpine: {Names: []string{"quota-tools"}},
	},
	PkgSemanage: {
		RHEL: {Names: []string{"policycoreutils-python-utils"}}, Fedora: {Names: []string{"policycoreutils-python-utils"}},
		SUSE:   {Names: []string{"policycoreutils-python-utils"}},
		Debian: {Names: []string{"policycoreutils-python-utils"}}, Arch: {Note: "SELinux is not used on Arch"},
	},
	PkgAvahi: {
		Debian: {Names: []string{"avahi-daemon"}}, RHEL: {Names: []string{"avahi"}}, Fedora: {Names: []string{"avahi"}},
		SUSE: {Names: []string{"avahi"}}, Arch: {Names: []string{"avahi"}}, Alpine: {Names: []string{"avahi"}},
	},
	PkgWsddServer: {Debian: {Names: []string{"wsdd-server"}}},
	PkgWsdd: {
		Debian: {Names: []string{"wsdd"}}, Fedora: {Names: []string{"wsdd"}}, Arch: {Names: []string{"wsdd"}},
		RHEL: {Note: "wsdd is not packaged for RHEL-family systems; Windows finds the server by name or address"},
		SUSE: {Names: []string{"wsdd"}}, Alpine: {Names: []string{"wsdd"}},
	},
	PkgRealmd: {
		Debian: {Names: []string{"realmd"}}, RHEL: {Names: []string{"realmd"}}, Fedora: {Names: []string{"realmd"}},
		SUSE: {Names: []string{"realmd"}}, Arch: {Note: "realmd is only in the AUR"}, Alpine: {Note: "no realmd"},
	},
	PkgSSSD: {
		Debian: {Names: []string{"sssd", "sssd-tools", "libnss-sss", "libpam-sss"}}, RHEL: {Names: []string{"sssd", "oddjob-mkhomedir"}},
		Fedora: {Names: []string{"sssd", "oddjob-mkhomedir"}}, SUSE: {Names: []string{"sssd", "sssd-ad", "sssd-ldap"}},
		Arch: {Names: []string{"sssd"}}, Alpine: {Note: "sssd needs glibc NSS; Alpine uses musl"},
	},
	PkgADCli: same("adcli"),
	PkgWinbind: {
		Debian: {Names: []string{"winbind", "libnss-winbind", "libpam-winbind", "samba-common-bin"}},
		RHEL:   {Names: []string{"samba-winbind", "samba-winbind-clients", "oddjob-mkhomedir"}},
		Fedora: {Names: []string{"samba-winbind", "samba-winbind-clients", "oddjob-mkhomedir"}},
		SUSE:   {Names: []string{"samba-winbind"}},
		Arch:   {Note: "realmd, which joins the domain, is only in the AUR"},
		Alpine: {Note: "no realmd"},
	},
	PkgKrb5: {
		Debian: {Names: []string{"krb5-user"}}, RHEL: {Names: []string{"krb5-workstation"}}, Fedora: {Names: []string{"krb5-workstation"}},
		SUSE: {Names: []string{"krb5-client"}}, Arch: {Names: []string{"krb5"}}, Alpine: {Names: []string{"krb5"}},
	},
	PkgMiniDLNA: {
		Debian: {Names: []string{"minidlna"}}, Fedora: {Names: []string{"minidlna"}}, RHEL: {Names: []string{"minidlna"}, Repo: "epel"},
		Arch: {Names: []string{"minidlna"}}, SUSE: {Names: []string{"minidlna"}}, Alpine: {Names: []string{"minidlna"}},
	},
	PkgOpenSSH: {
		Debian: {Names: []string{"openssh-server"}}, RHEL: {Names: []string{"openssh-server"}}, Fedora: {Names: []string{"openssh-server"}},
		SUSE: {Names: []string{"openssh-server"}}, Arch: {Names: []string{"openssh"}}, Alpine: {Names: []string{"openssh-server"}},
	},
	PkgNtfs: {
		Debian: {Names: []string{"ntfs-3g"}}, Fedora: {Names: []string{"ntfs-3g"}}, RHEL: {Names: []string{"ntfs-3g"}, Repo: "epel"},
		SUSE: {Names: []string{"ntfs-3g"}}, Arch: {Names: []string{"ntfs-3g"}}, Alpine: {Names: []string{"ntfs-3g"}},
	},
}

func same(name string) map[Family]PkgSpec {
	m := map[Family]PkgSpec{}
	for _, f := range []Family{Debian, RHEL, Fedora, SUSE, Arch, Alpine} {
		m[f] = PkgSpec{Names: []string{name}}
	}
	return m
}

// Spec returns how p is installed on family f. ok is false when it is not available there;
// the spec's Note then says why.
func Spec(p Pkg, f Family) (PkgSpec, bool) {
	s := pkgTable[p][f]
	return s, len(s.Names) > 0
}

// SpecFor is Spec for one system, with what differs between releases of a family: EPEL 8 has
// no restic, rclone or minidlna (checked on AlmaLinux 8, 2026-12-19), so on the RHEL 8 family
// backup, cloud sync and DLNA are not available instead of failing in dnf; and openSUSE Leap's
// targetcli needs one more package.
func SpecFor(p Pkg, os OSRelease) (PkgSpec, bool) {
	s, ok := Spec(p, os.Family)
	if os.Family == RHEL && strings.SplitN(os.Version, ".", 2)[0] == "8" {
		switch p {
		case PkgRestic, PkgRclone, PkgMiniDLNA:
			return PkgSpec{Note: string(p) + " is not packaged for the RHEL 8 family (not in EPEL 8)"}, false
		}
	}
	if p == PkgTarget && os.ID == "opensuse-leap" && ok {
		// Leap 16's targetcli imports curses (through configshell) without depending on it:
		// "Module 'curses' is not installed" (found on Leap 16.0, 2026-12-19).
		s.Names = append(append([]string(nil), s.Names...), "python3-curses")
	}
	return s, ok
}

// SpecFor is the package-level SpecFor for this host, with what depends on the running kernel: Alpine packages
// its ZFS module per kernel flavor (zfs-virt, zfs-lts), so the one for this kernel is needed.
func (h *Host) SpecFor(p Pkg) (PkgSpec, bool) {
	s, ok := SpecFor(p, h.OS)
	if ok && p == PkgZFS && h.OS.Family == Alpine {
		flavor := h.Kernel[strings.LastIndex(h.Kernel, "-")+1:]
		s.Names = []string{"zfs", "zfs-" + flavor}
	}
	return s, ok
}

// AllPkgs lists every logical package, for the support matrix.
func AllPkgs() []Pkg {
	out := make([]Pkg, 0, len(pkgTable))
	for p := range pkgTable {
		out = append(out, p)
	}
	return out
}
