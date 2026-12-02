# tokenlore

tokenlore is a plugin for Claude Code. It reads the usage numbers of your local Claude Code sessions and sends **numbers and metadata, never content** to your own tokenlore server. There is no central tokenlore server: everyone runs their own, and the plugin only sends to the server you pair it with. The server lives in the repo [tokenlore/tokenlore-server](https://github.com/tokenlore/tokenlore-server).

## Installation

In a `claude` session in the terminal:

```
/plugin marketplace add tokenlore/tokenlore
/plugin install tokenlore@tokenlore
```

What is sent, pairing, commands, updating and uninstalling: [plugin/README.md](plugin/README.md). Please read the section [What is sent?](plugin/README.md#what-is-sent) before you pair.

## Layout

| Where | What |
|---|---|
| `plugin/` | the plugin as Claude Code installs it: commands, hooks, launcher and the ready-built programs in `plugin/bin/` with checksums in `plugin/bin/SHA256SUMS`. Only this folder is copied into your plugin. |
| root | the Go source code of the programs (`cmd/`, `protocol/`, `source/`, …), the build scripts in `scripts/` and the marketplace entry `.claude-plugin/marketplace.json` |
| [`protocol/doc.md`](protocol/doc.md) | the delivery format with all fields and limits (in the plugin as `PROTOCOL.md`) |

The commits "Version x.y.z" contain the source code and the programs built from it. The earliest versions contain only the plugin, without source code.

## Rebuild it yourself

You can check that the programs in `plugin/bin/` were built from exactly this source code. The build is reproducible: the same sources and the same Go version give the same files, byte for byte.

You need:

- Go in exactly the version from [`GO_TOOLCHAIN`](GO_TOOLCHAIN) (check with `go version`); a different version gives different checksums, and `build.sh` then stops. If you have a different Go version installed, Go can download the right one itself: `GOTOOLCHAIN=$(cat GO_TOOLCHAIN) bash scripts/verify-build.sh`.
- bash (Git Bash on Windows) and git.

```bash
git clone https://github.com/tokenlore/tokenlore
cd tokenlore
git checkout v<version>          # the version you installed
bash scripts/verify-build.sh     # rebuilds and compares with plugin/bin
```

Expected: `OK: programs match the source`. If a file differs, the script says which one.

## Security

Please report security issues privately, see [plugin/SECURITY.md](plugin/SECURITY.md).

## License

MIT, see [LICENSE](LICENSE). The programs include libraries under other licenses; their texts are in [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).

tokenlore is not a product of Anthropic and is not affiliated with Anthropic. "Claude" and "Claude Code" are trademarks of Anthropic.
