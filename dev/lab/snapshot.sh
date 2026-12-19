#!/bin/sh
# System state snapshot for the clean-uninstall comparison.
# Left out on purpose: files the system rewrites by itself (mtab, resolv.conf, adjtime,
# ld.so.cache, *- backups of passwd/group), /etc/.updated (systemd's "/usr changed since last
# boot" stamp: any package removal touches /usr, its time cannot be put back) and services that
# start on demand. LVM's metadata backups (/etc/lvm/archive, /etc/lvm/backup) are LVM's own
# record of volume groups, which stay after an uninstall like every pool: they belong to it.
# ZFS's pool cache is the same for ZFS pools: it is listed (whether it is there) but its content
# is not compared, as ZFS rewrites it when a pool that stays changes.
out=$1
{
  echo "## packages"; (dpkg-query -W -f='${Package} ${db:Status-Abbrev}\n' 2>/dev/null || rpm -qa --qf '%{NAME}\n' 2>/dev/null || pacman -Qq 2>/dev/null || apk info 2>/dev/null) | sort
  echo "## etc"; find /etc -xdev -type f ! -name mtab ! -name ld.so.cache ! -name adjtime ! -name resolv.conf ! -name '*-' ! -name .pwd.lock ! -name machine-id ! -path /etc/.updated ! -path '/etc/lvm/archive/*' ! -path '/etc/lvm/backup/*' ! -path /etc/zfs/zpool.cache ! -path '/etc/selinux/*/policy/policy.*' -exec sha256sum {} + 2>/dev/null | sort -k2
  echo "## zfs-cache"; ls /etc/zfs/zpool.cache 2>/dev/null
  echo "## etc-links"; find /etc -xdev -type l -printf '%p -> %l\n' 2>/dev/null | sort
  # busybox find (Alpine) has no -printf.
  find --help 2>&1 | grep -q BusyBox && find /etc -xdev -type l | while read -r l; do echo "$l -> $(readlink "$l")"; done | sort
  # Generator output that depends on first-boot state (SELinux autorelabel) is left out.
  echo "## unit-files"; systemctl list-unit-files --no-legend --no-pager 2>/dev/null | awk '{print $1, $2}' | grep -v -E '^(session-|mark-autorelabel-done)' | sort
  # Services that run on demand (socket or D-Bus activated) come and go by themselves.
  echo "## running"; systemctl list-units --type=service --state=running --no-legend --no-pager --plain 2>/dev/null | awk '{print $1}' | grep -v -E '^(systemd-(hostnamed|timedated|localed|logind|userdbd|machined)|polkit|packagekit|fwupd|udisks2|dbus|user@[0-9]+|getty@|serial-getty@|NetworkManager-dispatcher|systemd-fsckd|man-db|plymouth|dnf-makecache|sssd-kcm|snapd|wtmpdbd).*' | sort
  echo "## openrc"; rc-update show -v 2>/dev/null | awk '{print $1, $3}' | sort; rc-status -s 2>/dev/null | awk '$3=="started"{print $1}' | sort
  echo "## mounts"; { findmnt -rn -o TARGET 2>/dev/null || awk '{print $2}' /proc/mounts; } | grep -v -E '^/(proc|sys|dev|run)' | sort -u   # an automount point (Arch's /efi) is listed once whether mounted or not
  echo "## firewall"; (firewall-cmd --list-all 2>/dev/null; ufw status 2>/dev/null) | grep -v '^$'
  echo "## srv"; find /srv /mnt -maxdepth 3 2>/dev/null | sort
  echo "## mail"; ls -A /var/spool/mail /var/mail 2>/dev/null | sort
  echo "## haznedar"; find /usr/local /var/lib/haznedar /run/haznedar /etc/haznedar /var/log/haznedar.log -maxdepth 3 2>/dev/null | sort
  # Setting an SELinux boolean back rebuilds the policy file with other bytes: compare the values.
  echo "## selinux"; getsebool -a 2>/dev/null
  echo "## users"; cut -d: -f1 /etc/passwd | sort; cut -d: -f1 /etc/group | sort
} > "$out"
