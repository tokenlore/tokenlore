# Security

## Supported versions

Security fixes are made only for the latest version (the newest tag or the branch `main`). So keep the plugin up to
date; how is described in the [README](README.md#updating).

## Reporting a vulnerability

Please do **not** report security issues in a public issue. Report them privately through GitHub: tab "Security" of
this repo, "Report a vulnerability". Only the project's maintainers see the report.

Helpful details:

- the affected plugin version (field `version` in `.claude-plugin/plugin.json`) and Claude Code version,
- operating system and architecture,
- the steps to reproduce the issue, and what an attacker can achieve with it.

You get a reply as soon as the report has been looked at. If the issue is confirmed, the fix is released as a new
version; the [CHANGELOG](CHANGELOG.md) then says what to do.

## In scope

- the programs in `bin/`, the launcher and the hooks,
- the commands `/tokenlore:…`,
- anything that could let content leave the device that, according to [What is sent?](README.md#what-is-sent), is
  never sent.

Report issues in the server in the repo [tokenlore/tokenlore-server](https://github.com/tokenlore/tokenlore-server).
Bugs in Claude Code belong to Anthropic.

## What tokenlore deliberately does not do

The limits that the [README](README.md) states openly are not vulnerabilities but documented behaviour. Examples:
programs running as the same user can read the device and signing keys, and whoever runs the server sees all numbers
and metadata that are sent.
