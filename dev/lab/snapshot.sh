#!/bin/sh
# System state snapshot for the clean-uninstall comparison (dev/lab/snapshot.sh in the repo).
out=$1
{
  echo "## packages"; (dpkg-query -W -f='${Package} ${db:Status-Abbrev}\n' 2>/dev/null || rpm -qa --qf '%{NAME}\n' 2>/dev/null || pacman -Qq 2>/dev/null || cat /etc/apk/world) | sort
  echo "## etc"; find /etc -xdev -type f ! -name mtab ! -name ld.so.cache ! -name adjtime ! -name resolv.conf ! -name '*-' ! -name .pwd.lock ! -name machine-id -exec sha256sum {} + 2>/dev/null | sort -k2
  echo "## etc-links"; find /etc -xdev -type l -printf '%p -> %l\n' 2>/dev/null | sort
  echo "## unit-files"; systemctl list-unit-files --no-legend --no-pager 2>/dev/null | awk '{print $1, $2}' | grep -v '^session-' | sort
  # Services that run on demand (socket or D-Bus activated) come and go by themselves.
  echo "## running"; systemctl list-units --type=service --state=running --no-legend --no-pager --plain 2>/dev/null | awk '{print $1}' | grep -v -E '^(systemd-(hostnamed|timedated|localed|logind|userdbd|machined)|polkit|packagekit|fwupd|udisks2|dbus|user@[0-9]+|getty@|serial-getty@).*' | sort
  echo "## mounts"; findmnt -rn -o TARGET | grep -v -E '^/(proc|sys|dev|run)' | sort
  echo "## firewall"; (firewall-cmd --list-all 2>/dev/null; ufw status 2>/dev/null) | grep -v '^$'
  echo "## srv"; find /srv /mnt -maxdepth 3 2>/dev/null | sort
  echo "## users"; cut -d: -f1 /etc/passwd | sort; cut -d: -f1 /etc/group | sort
} > "$out"
