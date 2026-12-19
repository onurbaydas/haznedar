#!/usr/bin/env bash
# shellcheck disable=SC2015,SC2016 # pass/fail never fail themselves; the quoted text runs on the VM
# Joining a directory, end to end with two lab VMs. DC becomes a Samba Active Directory domain
# controller for LAB.TEST (or, with "ldap", an OpenLDAP server with TLS), made by its admin
# without Haznedar. NAS runs Haznedar and:
#   ad:   joins the domain (realm join, winbind), sees the trust and the domain's users, signs a
#         domain user in through winbind, and that user reaches an SMB share as LAB\user;
#   ldap: uses the directory through SSSD over ldaps:// (the CA put in the system's trust by the
#         admin), sees a directory user with id and getent, and local accounts still come first;
# then leaves the directory and is uninstalled; NAS must be as it was. DC is cleaned up after.
#
#   dev/lab/e2e-directory.sh ad|ldap [nas-vm] [dc-vm]
set -euo pipefail
cd "$(dirname "$0")/../.."
KIND=${1:-ad} NAS=${2:-deb12} DC=${3:-deb13}
L=dev/lab/lab.sh
DCIP=$($L ip "$DC")
pass() { printf '\033[1;32mPASS\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31mFAIL\033[0m %s\n' "$*"; exit 1; }
step() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
H() { $L ssh "$NAS" "$@"; }
D() { $L ssh "$DC" "$@"; }
ADPW='Lab-Admin-Pass1' USERPW='Lab-User-Pass1'
nas_dns_back() { H 'test -f /root/resolv.bak && { chattr -i /etc/resolv.conf 2>/dev/null; cp -a /root/resolv.bak /etc/resolv.conf; rm -f /root/resolv.bak; }; true'; }
nas_ca_back() { H 'rm -f /usr/local/share/ca-certificates/hz-lab-ca.crt; update-ca-certificates --fresh >/dev/null 2>&1; true'; }

step "clean up an earlier run"
H 'haznedar uninstall --yes; true' >/dev/null 2>&1 || true
# The lab disk of an interrupted run (pools stay after an uninstall).
H 'umount /srv/haznedar/data 2>/dev/null; wipefs -aq /dev/vdb; true' >/dev/null 2>&1
nas_dns_back; nas_ca_back
H 'test ! -e /var/lib/haznedar' || fail "Haznedar from an earlier run is still installed"
$L put "$NAS" dev/lab/snapshot.sh /root/snapshot.sh
H 'sh /root/snapshot.sh /root/dir-before.txt'

if [ "$KIND" = ad ]; then
	step "DC: a Samba AD domain controller for LAB.TEST (made by its admin)"
	D "set -e
	   if ! test -f /var/lib/samba/private/sam.ldb; then
	     DEBIAN_FRONTEND=noninteractive apt-get install -y -qq samba-ad-dc krb5-config krb5-user winbind smbclient >/dev/null
	     systemctl disable --now systemd-resolved 2>/dev/null || true
	     systemctl disable --now smbd nmbd winbind >/dev/null 2>&1 || true
	     rm -f /etc/samba/smb.conf
	     samba-tool domain provision --realm=LAB.TEST --domain=LAB --server-role=dc --dns-backend=SAMBA_INTERNAL --use-rfc2307 --adminpass='$ADPW' --option='dns forwarder = 1.1.1.1' >/dev/null
	     cp /var/lib/samba/private/krb5.conf /etc/krb5.conf
	     rm -f /etc/resolv.conf; printf 'search lab.test\nnameserver 127.0.0.1\n' > /etc/resolv.conf
	     systemctl unmask samba-ad-dc; systemctl enable --now samba-ad-dc
	     sleep 5
	     samba-tool user create aduser '$USERPW' >/dev/null
	   fi
	   systemctl is-active samba-ad-dc >/dev/null" || fail "DC setup"
	D "host -t SRV _ldap._tcp.lab.test 127.0.0.1 >/dev/null 2>&1 || getent hosts lab.test >/dev/null" || true
	pass "domain controller up at $DCIP"

	step "NAS: DNS to the DC (its admin's part), install"
	H "cp -a /etc/resolv.conf /root/resolv.bak; rm -f /etc/resolv.conf; printf 'search lab.test\nnameserver $DCIP\n' > /etc/resolv.conf"
	$L put "$NAS" dist/haznedar-linux-amd64 /root/hz
	$L put "$NAS" scripts/install.sh /root/install.sh
	H 'sh /root/install.sh --binary /root/hz >/dev/null' || fail install

	step "join the domain"
	H "haznedar service-set directory '{\"enabled\":true,\"settings\":{\"kind\":\"ad\",\"domain\":\"lab.test\",\"adminUser\":\"Administrator\",\"adminPass\":\"$ADPW\"}}'" >/dev/null || fail "join"
	H 'haznedar services' | python3 -c "import json,sys; d=[s for s in json.load(sys.stdin) if s['id']=='directory'][0]; print(d['status']['trust']); assert 'adminPass' not in json.dumps(d['settings']) or not d['settings'].get('adminPass')" | grep -qx True && pass "trust shown, admin password not kept" || fail "trust or password"
	H "grep -rqF -- '$ADPW' /var/lib/haznedar /etc/samba /etc/krb5.conf 2>/dev/null" && fail "the join password is stored" || pass "the join password is not stored"
	H 'wbinfo -u' | grep -qi aduser && pass "domain users listed" || fail "no domain users"
	H "wbinfo -a 'LAB\\aduser%$USERPW' 2>&1 | grep -q 'plaintext password authentication succeeded'" && pass "domain user signs in through winbind" || fail "domain sign-in"
	H "haznedar pool-create '{\"name\":\"data\",\"type\":\"single\",\"disks\":[\"vdb\"],\"fs\":\"xfs\"}'" >/dev/null || fail "pool"
	H "haznedar share-save '{\"name\":\"team\",\"pool\":\"data\",\"users\":{\"LAB\\\\aduser\":\"rw\"},\"smb\":{\"enabled\":true}}'" >/dev/null || fail "share for a domain user"
	if true; then
		# From the DC over the network: it has smbclient (the NAS is left without it).
		NASIP=$($L ip "$NAS")
		D "echo hello > /tmp/hz-ad.txt; smbclient //$NASIP/team -U 'LAB\\aduser%$USERPW' -c 'put /tmp/hz-ad.txt ad.txt' 2>&1" && pass "domain user wrote to an SMB share over the network" || fail "SMB as a domain user"
		H 'ls -ln /srv/haznedar/data/team/ad.txt' | grep -q ' 2[0-9]\{6\} ' && pass "the file belongs to the domain user's ID" || fail "owner: $(H 'ls -ln /srv/haznedar/data/team/')"
		H 'haznedar share-delete team --delete-data' >/dev/null || true
	fi
	H 'haznedar pool-remove data --destroy' >/dev/null 2>&1 || true

	step "leave the domain, uninstall"
	H "haznedar service-set directory '{\"enabled\":false}'" >/dev/null || fail "leave"
	H 'wbinfo -t >/dev/null 2>&1' && fail "still in the domain" || pass "left the domain"
	H 'haznedar uninstall --yes' >/dev/null || fail uninstall
	nas_dns_back
	H 'rm -f /root/hz /root/install.sh /tmp/hz-ad.txt; sh /root/snapshot.sh /root/dir-after.txt; diff /root/dir-before.txt /root/dir-after.txt' && pass "NAS identical to before" || fail "NAS differs"
	D "samba-tool computer delete \$(echo $NAS | tr a-z A-Z | cut -c1-15) >/dev/null 2>&1; samba-tool computer list" | grep -qi "hz-$NAS" && pass "note: the computer account stays in the domain (as after any realm leave without credentials)" || true
else
	step "DC: an OpenLDAP server with TLS (made by its admin)"
	D "set -e
	   if ! test -f /root/ldap-done; then
	     printf 'slapd slapd/domain string lab.test\nslapd shared/organization string Lab\nslapd slapd/password1 password $ADPW\nslapd slapd/password2 password $ADPW\n' | debconf-set-selections
	     DEBIAN_FRONTEND=noninteractive apt-get install -y -qq slapd ldap-utils openssl >/dev/null
	     cd /etc/ldap && openssl req -x509 -newkey rsa:3072 -nodes -days 30 -subj '/CN=Haznedar Lab CA' -keyout lab-ca.key -out lab-ca.crt 2>/dev/null
	     openssl req -newkey rsa:3072 -nodes -subj '/CN=$DCIP' -addext 'subjectAltName=IP:$DCIP' -keyout ldap.key -out ldap.csr 2>/dev/null
	     openssl x509 -req -in ldap.csr -CA lab-ca.crt -CAkey lab-ca.key -CAcreateserial -days 30 -copy_extensions copy -out ldap.crt 2>/dev/null
	     chown openldap: ldap.key ldap.crt; chmod 600 ldap.key
	     printf 'dn: cn=config\nchangetype: modify\nreplace: olcTLSCertificateFile\nolcTLSCertificateFile: /etc/ldap/ldap.crt\n-\nreplace: olcTLSCertificateKeyFile\nolcTLSCertificateKeyFile: /etc/ldap/ldap.key\n' | ldapmodify -Q -Y EXTERNAL -H ldapi:/// >/dev/null
	     sed -i 's|^SLAPD_SERVICES=.*|SLAPD_SERVICES=\"ldap:/// ldapi:/// ldaps:///\"|' /etc/default/slapd; systemctl restart slapd
	     printf 'dn: ou=people,dc=lab,dc=test\nobjectClass: organizationalUnit\nou: people\n\ndn: ou=groups,dc=lab,dc=test\nobjectClass: organizationalUnit\nou: groups\n\ndn: uid=ldapuser,ou=people,dc=lab,dc=test\nobjectClass: inetOrgPerson\nobjectClass: posixAccount\nuid: ldapuser\ncn: LDAP User\nsn: User\nuidNumber: 20001\ngidNumber: 20001\nhomeDirectory: /nonexistent\nloginShell: /usr/sbin/nologin\nuserPassword: $USERPW\n\ndn: cn=ldapgroup,ou=groups,dc=lab,dc=test\nobjectClass: posixGroup\ncn: ldapgroup\ngidNumber: 20001\nmemberUid: ldapuser\n' | ldapadd -x -D cn=admin,dc=lab,dc=test -w '$ADPW' >/dev/null
	     touch /root/ldap-done
	   fi" || fail "LDAP setup"
	D 'cat /etc/ldap/lab-ca.crt' > "${TMPDIR:-/tmp}/hz-lab-ca.crt"
	pass "LDAP server up at ldaps://$DCIP"

	step "NAS: trust the lab CA (its admin's part), install"
	$L put "$NAS" "${TMPDIR:-/tmp}/hz-lab-ca.crt" /usr/local/share/ca-certificates/hz-lab-ca.crt
	H 'update-ca-certificates >/dev/null 2>&1'
	$L put "$NAS" dist/haznedar-linux-amd64 /root/hz
	$L put "$NAS" scripts/install.sh /root/install.sh
	H 'sh /root/install.sh --binary /root/hz >/dev/null' || fail install

	step "use the directory"
	H "haznedar service-set directory '{\"enabled\":true,\"settings\":{\"kind\":\"ldap\",\"uri\":\"ldaps://$DCIP\",\"baseDn\":\"dc=lab,dc=test\",\"bindDn\":\"cn=admin,dc=lab,dc=test\",\"bindPassword\":\"$ADPW\"}}'" >/dev/null || fail "ldap on"
	H 'id ldapuser' | grep -q 'uid=20001(ldapuser).*ldapgroup' && pass "directory user and group seen (id)" || fail "id ldapuser: $(H 'id ldapuser' 2>&1)"
	H 'getent passwd root' | grep -q '^root:x:0:0' && pass "local accounts still found" || fail "root"
	H 'grep -E "^(passwd|group):" /etc/nsswitch.conf' | grep -vq 'files.*sss' && fail "sss before files: $(H 'grep -E "^(passwd|group):" /etc/nsswitch.conf')" || pass "nsswitch: files first, then sss"
	H 'haznedar services' | grep -q "$ADPW" && fail "the bind password is shown" || pass "the bind password is not shown"

	step "turn the directory off, uninstall"
	H "haznedar service-set directory '{\"enabled\":false}'" >/dev/null || fail "ldap off"
	H 'id ldapuser >/dev/null 2>&1' && fail "directory user still seen" || pass "directory user gone"
	H 'haznedar uninstall --yes' >/dev/null || fail uninstall
	nas_ca_back
	H 'rm -f /root/hz /root/install.sh; sh /root/snapshot.sh /root/dir-after.txt; diff /root/dir-before.txt /root/dir-after.txt' && pass "NAS identical to before" || fail "NAS differs"
fi
pass "all done: $KIND on $NAS"
