# Security policy

Haznedar runs as root and manages disks, accounts and network services, so security reports get
priority over everything else.

## Reporting a vulnerability

Please report privately through GitHub: **Security → Report a vulnerability** on
<https://github.com/onurbaydas/haznedar/security/advisories/new>. Do not open a public issue.

Include what is affected (version: `haznedar version`), how to reproduce it, and what an attacker
gains. You will get an answer within 7 days; a fix for a confirmed vulnerability is released as
soon as it is ready, with a GitHub security advisory and credit to you unless you prefer otherwise.

## Supported versions

Only the latest release gets security fixes while Haznedar is at 0.x.

## What is in scope

- The service (`haznedar serve`): web interface, API, sign-in, sessions, the local socket.
- Anything Haznedar writes to the system (Samba, NFS, mount, firewall, PAM configuration) that
  opens more access than the person configured.
- The installer and the release binaries.

Not in scope: weaknesses of Samba, NFS, ZFS or the distribution themselves (report them upstream),
and attacks that need root on the server already.

## How Haznedar is built to be safe

See [How Haznedar works — security model](docs/architecture.md#security-model).
