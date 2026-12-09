#!/bin/sh
# Runs after the package is installed or upgraded (deb: "configure"; rpm: 1 = install,
# 2 = upgrade). "haznedar install" sets up the service and records each change in the
# ledger, or upgrades what an earlier version set up.
set -e
case "$1" in
	configure|1|2) ;;
	*) exit 0 ;;
esac
if [ ! -d /run/systemd/system ] && ! command -v openrc-run >/dev/null 2>&1; then
	echo "haznedar: neither systemd nor OpenRC runs this system (a container or chroot?);"
	echo "haznedar: the service was not set up. Run \"haznedar install\" on the running system."
	exit 0
fi
/usr/bin/haznedar install
