#!/bin/sh
# Runs before the package is removed (deb: "remove"; rpm: 0 = erase, not an upgrade).
# "haznedar uninstall --package" undoes every change Haznedar recorded; pools and files stay.
# When that would need apt, dnf or zypper (which cannot run while they remove this package),
# it changes nothing and fails, so the package stays until "haznedar uninstall" has been run.
set -e
case "$1" in
	remove|0) ;;
	*) exit 0 ;;
esac
[ -d /var/lib/haznedar ] || exit 0
/usr/bin/haznedar uninstall --yes --package
