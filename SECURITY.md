# Security Policy

## Supported Versions

Security fixes are applied only to the **latest release**. Older releases are not backported.

| Version | Supported |
|---|---|
| Latest release | Yes |
| Earlier releases | No |

## Reporting a Vulnerability

**Please do not open a public GitHub issue for security vulnerabilities.**

Report security issues privately using GitHub's **Private vulnerability reporting**:

- Go to the repository's **Security** tab → **Advisories** → **Report a vulnerability**, or open:
  `https://github.com/1molchuan/Trizano/security/advisories/new`

Please include as much of the following as you can:

- Affected component (Hub `trizano-carbon`, Node `trizano-h3`, Web, Desktop, or Android) and Trizano version
- Clear reproduction steps or a minimal proof of concept
- Expected impact and any suggested remediation

Trizano is maintained by a single maintainer on a best-effort basis. Reports will be acknowledged as promptly as possible, and we will coordinate a fix and disclosure timeline with you before any public advisory.

## Security Model & Scope

Before reporting, please review the [Security Model](https://github.com/1molchuan/Trizano/wiki/Security) ([简体中文](https://github.com/1molchuan/Trizano/wiki/Security-zh)) to understand what Trizano defends against and what is explicitly outside its threat model (for example, unsandboxed coding agents run as the local Node user by design, and any paired client device has full administrative control over the Hub).
