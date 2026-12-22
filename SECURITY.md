# Security Policy

## Reporting a vulnerability

Please do not open a public issue for security vulnerabilities. Use GitHub Security Advisories ("Report a vulnerability") on this repository so the report stays private.

Please include:

- affected version
- deployment mode (fnOS FPK, Docker, standalone binary, personal or standard mode)
- reproduction steps
- impact assessment

We will acknowledge the report and coordinate a fix and disclosure.

## Scope

Security-relevant areas include personal-mode access control and gateway/network trust decisions, authentication and session handling, note encryption, folder access lock, attachment validation and ownership, MCP input validation, backup/restore integrity, and WebDAV credential handling.

## Personal-mode security boundary

Personal mode is login-free by design: anyone who can reach the app can read and write all notes and attachments. It is intended only for trusted LANs, the controlled fnOS gateway, or VPN access. Do not expose port 13390 directly to the public internet. Direct TCP personal access is restricted to private/link-local source ranges plus explicit `PERSONAL_TRUSTED_CIDRS`; loopback is denied unless `PERSONAL_ALLOW_LOOPBACK=1`; forwarded headers are never trusted. Set `PERSONAL_MODE=0` for standard authenticated multi-user mode.

## Supported versions

Security fixes are provided for the latest release line.
