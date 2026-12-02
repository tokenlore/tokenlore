---
description: Pairs this device with your tokenlore server
argument-hint: "<https://server> <code> [--ca <fingerprint>] [--name <device-name>] [--vorgaenger gleich|neu|spaeter]"
allowed-tools: Bash(sh "${CLAUDE_PLUGIN_ROOT}/bin/tokenlore" connect:*)
disable-model-invocation: true
---
!`sh "${CLAUDE_PLUGIN_ROOT}/bin/tokenlore" connect --args '$ARGUMENTS'`

Repeat the output above exactly as it is and add nothing.

