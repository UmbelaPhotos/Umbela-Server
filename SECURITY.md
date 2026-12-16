# Security policy

## Reporting a vulnerability

**Please do not open a public issue.** Report it privately through GitHub:

**[Report a vulnerability](https://github.com/umbela-photos/umbela-server/security/advisories/new)**

Only you and the maintainers can see the report. It helps to include:

- What an attacker can do, and what they need to have first
- The steps to reproduce it, or a proof of concept
- The version or commit, and your operating system

Test against your own server and your own photos. Never include real passwords, recovery keys, pairing codes or `.onion` addresses in a report.

We will work on a fix with you, and credit you when it is published unless you prefer otherwise. Please give us time to release the fix before disclosing it.

## Supported versions

Umbela is young: security fixes go into the latest version only.

## What we care most about

- Reading photos or their metadata without the user's password or recovery key
- Reaching the server without being a paired phone
- Getting keys or plaintext out of the server's disk, memory or logs
- Anything that reveals the server's IP address
- Losing or corrupting a library

What Umbela protects against, what it does not and its known limitations are in [docs/security.md](docs/security.md). Problems in the app go to [umbela-app](https://github.com/umbela-photos/umbela-app/security/advisories/new).

Umbela has not had an independent security audit.
