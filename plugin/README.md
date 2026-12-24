# tokenlore (Claude Code plugin)

The plugin reads the local Claude Code session files and sends **numbers and metadata, never content** to your own tokenlore server. The metadata includes some text, such as tool names and short values in `usage` (see [What is sent?](#what-is-sent)).

There is no central tokenlore server: everyone runs their own, and the plugin only sends to the server you pair it with. The server lives in the repo [tokenlore/tokenlore-server](https://github.com/tokenlore/tokenlore-server).

**Contents:** [What is sent?](#what-is-sent) · [Archive](#archive) · [Requirements](#requirements) · [Installation](#installation) · [Usage](#usage) · [One computer, one device](#one-computer-one-device) · [Storage and keys](#storage-and-keys) · [Uninstalling](#uninstalling) · [License](#license) · [Changes](CHANGELOG.md)

## What is sent?

Please read this before you pair. The full field list with all limits is in [`PROTOCOL.md`](PROTOCOL.md); that file is the authoritative source. <!-- doku-ok: Ziel liegt im veröffentlichten Paket -->

**What the plugin reads:** the Claude Code session files under `~/.claude/projects/` (only the usage data of each API request), `stats-cache.json` (daily totals for the history), the account ID and email address from `~/.claude.json` (the login of `claude` in the terminal) and from the environment variables `CLAUDE_CODE_ACCOUNT_UUID` and `CLAUDE_CODE_USER_EMAIL` (the account the Claude desktop app uses for a session), and its own identity file `~/.claude/tokenlore-id` (see [One computer, one device](#one-computer-one-device)).

**Archive first, then the server:** The plugin first writes every finished request as a signed line into its [archive](#archive) on this computer. It sends only from the archive, line by line, unchanged. So nothing is lost when Claude Code deletes old session files.

**What is sent:**

- Per API request: request, message and session ID, the IDs of the log line and of the line before it (`uuid`, `parentUuid`), timestamp (UTC) and local time offset, model name and requested model, `effort` level, entry point (`entrypoint`, for example `cli`), Claude Code version, `stop_reason`, whether the request came from a subagent, the list of tools used with their counts, account ID, the requested cache duration (`prompt_cache_requested`, for example `1h`), how long tool inputs were streamed and how long the model was thinking (in milliseconds), the plugin and agent that Claude Code assigns the request to (`attribution_plugin`, `attribution_agent`, for example `codecycle:builder`), the reason the cache missed (`cache_miss_reason`, for example `ttl_expired`), and the whole block with the usage data (`usage`: token counts for input, output, cache and thinking, web searches and fetches, plus short values such as `service_tier` or `speed`). The plugin cuts text in `usage` to 64 characters.
- Per API error (for example a usage limit reached): request, message and session ID, the IDs of the log line and of the line before it, timestamp (UTC) and local time offset, entry point, Claude Code version, whether the error hit a subagent, account ID, the HTTP status, the error type (for example `rate_limit`) and the limit details: which limit, its status, status and use of extra usage (overage), and when it resets. Never the error text.
- Per request and API error: the signature of that line (see below).
- Per session: session ID, Claude Code version, account ID, taken from the requests.
- Per device: the device name you choose when pairing, operating system, architecture, time zone, plugin version.
- When pairing: the plugin version, this computer's public signing key with a proof of possession (its signature over the server ID and the pairing code; it shows that the computer has the private key without revealing it), the public parts of earlier signing keys, and `device_source`, this computer's ID for exactly this server. `device_source` is an HMAC-SHA256 of the server ID (`server_id`, which the server names before pairing), keyed with the ID from `tokenlore-id`. Every server gets a different value, the ID cannot be worked out from it, and moving the server to a new address does not change it. If the configuration folder comes from another computer, also `predecessor_source`: the same calculation with that computer's ID, so the server can find it among your devices (see [Copied configuration folder](#copied-configuration-folder)); only to servers that support this.
- History: the daily totals from `stats-cache.json` (date, tokens per model, messages, sessions, tool calls, and the date up to which Claude Code had finished computing the file), only for days without single requests in the session files. The plugin takes them into the archive once, signed like the requests.

**What never leaves the device towards the tokenlore server:** message content, tool inputs and outputs, file paths, project names, a project ID, git branches, working folders, the name from the Claude account, the private signing key. The plugin's warnings (they can contain paths and project folders) never go to the server.

**New fields in the session files:** The plugin takes only fields from a fixed list. When a new field shows up in the session files, the plugin does not take it and only shows its name in `/tokenlore:status`, until a version of the plugin knows the field.

**Signature:** Every line in the archive carries an Ed25519 signature made with this computer's signing key. The server accepts only lines whose signature matches a key this device reported when pairing, and stores the signature too. A copied or later edited line is therefore not accepted. The private key stays on the computer (see [Storage and keys](#storage-and-keys)). Anyone who can read your key on your computer can also sign their own lines with it: the signature protects against copies and mistakes, not against intent.

**What Claude reads along:** The plugin shows the output of a `/tokenlore:…` command itself; Claude does not repeat it, but it stays in the conversation and so reaches Claude's context with your next message. That is why `/tokenlore:email` never shows an address there; Claude does not read the command's selection dialog. For the same reason `/tokenlore:status` shows only the number of warnings. `/tokenlore:status --warnings` shows their texts (Claude then reads the paths too), `/tokenlore:status --next` shows the whole next batch (Claude then reads account IDs, tool names and the addresses allowed by the email level too).

**Tool names:** Built-in tools (`Bash`, `Read`, …) are sent in full. Names of MCP tools (`mcp__<server>__<tool>`) never go into the archive in clear text, because a server name can contain a company or customer name: the plugin replaces them with `mcp__s<8 hex>__t<8 hex>`, an HMAC-SHA256 under a random key that exists only on this computer (`tool-alias.key` in the data directory). The same server always gets the same short name, so the server can still count how often a server or tool is used, but cannot read or guess its name. Which short name belongs to which tool is written only locally to `tool-aliases.tsv` next to the key. If the key cannot be read or created, every MCP tool is sent as `mcp__hidden`.

**Email address of the account (default: off):** The archive holds the full address once per account in `konten.jsonl`; the level decides what of it is sent. The level applies to all accounts. `/tokenlore:email` without an argument opens a selection dialog with the levels Off, Short and Full and the address of this session's account. Without a selection dialog (older Claude Code versions) the command shows the level and the account without the address; you then set it with `/tokenlore:email off|short|full`.

- `off` sends nothing and deletes a stored address on the server.
- `short` sends a shortened form (the first two characters, or one for very short names, and the domain); the full address does not leave the device.
- `full` sends the full address.

**Plugin too old:** Every server names the oldest plugin version it accepts. If your plugin is older, the server refuses pairing and delivery; `/tokenlore:status` then shows "Please update tokenlore to at least …" with the command for it. The data waits in the archive and goes out after the update.

**Server too old:** If your server does not know the details on cache, duration, plugin and agent, or the API errors, the plugin delivers in order up to the first line with such details and stops there. `/tokenlore:sync`, `/tokenlore:status` and session start tell you so. The lines wait in the archive; once the server is updated, they go out with the next sync.

**Preview:** `/tokenlore:status --next` shows exactly the next batch from the archive that would be sent.

## Archive

The archive is the only source for the server. It keeps every request of this computer, even when Claude Code deletes the session files (by default after 30 days), and it can be delivered again at any time, for example to a new server.

**What is in it:** one line per request and per API error, with exactly the details listed for them under [What is sent?](#what-is-sent), plus the signature; the history from `stats-cache.json`; per Claude account the account ID and the full email address. No content, no paths, no projects. Requests and API errors go in only when they are finished: when a later request follows in the same session file, when the file has been idle for 5 minutes, or when the session ends. A line is never changed.

**Where:** in the data directory (see [Storage and keys](#storage-and-keys)) under `archiv/rechner-<id>/`, where `<id>` is the ID from `tokenlore-id`. Only your user can read the folder.

| File | Contents |
|---|---|
| `YYYY-MM.jsonl` | requests and API errors of the current month (by UTC), one line per request or error |
| `YYYY-MM.jsonl.gz` and `.sig` | a finished month, packed, with a signature over the whole file |
| `YYYY-MM.nachtrag.jsonl` | requests and API errors that were only finished after their month was packed |
| `vorgeschichte.jsonl` | daily totals from `stats-cache.json`, taken in once |
| `konten.jsonl` | per account the account ID and full email address |
| `sitzungen.jsonl` | one entry per session with the session's account at its start; never goes to the server; entries older than 90 days are dropped, at most 10,000 stay, also without a connection |
| `geliefert.json` | how many lines of each file the server already has; pairing again resets only this file, and then the whole archive is sent once more |

Before sending, the plugin checks every line itself: if the signature does not match (for example after an edit by hand) or the line breaks a limit, it is left out, and `/tokenlore:status` shows the number of lines set aside. The other lines still go out.

The plugin delivers only from the folder of its own ID. A folder with a different ID, for example from a copy, stays where it is and is never sent.

**Size:** One line is about 1.4 KB. So 10,000 requests a month come to about 14 MB for the current month; packed, a finished month needs about a seventh of that (measured on about 2,500 real requests).

**Deleting:** `/tokenlore:disconnect` keeps the archive and the signing key; both belong to the computer, not to the connection. If you delete the folder `archiv`, the plugin creates it again at the next sync, takes in everything that is still in the session files and in `stats-cache.json`, and says so in `/tokenlore:status`; nothing counts twice on the server. Requests whose session files Claude Code has deleted are then only on the server. To remove everything: see [Uninstalling](#uninstalling).

## Requirements

| What | For | Check |
|---|---|---|
| Claude Code | installing and running the plugin | `claude --version` |
| A tokenlore server with HTTPS | where the data goes | `curl -s https://<server>/healthz` prints `ok` (without rewrite rules: `…/index.php/healthz`) |
| Windows/amd64, Linux/amd64, Linux/arm64 or macOS/arm64 | ready-built programs exist only for these | `/tokenlore:status` reports no platform error |

There are no ready-built programs for Windows/arm64 and macOS on Intel (amd64). The plugin ships the ready-built programs (`bin/`, checksums in `bin/SHA256SUMS`) and never downloads program code. The source code is in the same repo; how to rebuild the programs yourself and compare them is described under [Rebuild it yourself](https://github.com/tokenlore/tokenlore#rebuild-it-yourself). On other platforms the launcher says so and does nothing.

**Only in Claude Code:** The plugin runs in Claude Code on your computer. In Claude's chat (claude.ai in the browser, chat in the desktop app, mobile app) it does nothing: no hooks run there, and there are no session files the plugin could read. If you control a Claude Code session on your computer from your phone (Remote Control), the session runs on the computer, and the plugin counts it there. Claude Code in the cloud (claude.ai/code) is not tested.

## Installation

1. In a `claude` session in the terminal:

   ```
   /plugin marketplace add tokenlore/tokenlore
   /plugin install tokenlore@tokenlore
   ```

   Or in the shell: `claude plugin marketplace add tokenlore/tokenlore`, then `claude plugin install tokenlore@tokenlore`.
2. Check: `/tokenlore:status` answers with "Not connected. Run /tokenlore:connect first."

### Updating

- **Automatically:** in a `claude` session in the terminal, `/plugin` → tab *Marketplaces* → *tokenlore* → *Enable auto-update*. Once per device; the Code tab of the desktop app has no `/plugin`. Claude Code then fetches new versions shortly after a session starts; they become active with `/reload-plugins` or in the next session.
- **From the menu:** `/tokenlore:menu` → *Update plugin*. Afterwards `/reload-plugins` is in the input field; Enter loads the new version.
- **By hand:** `claude plugin marketplace update tokenlore`, then `claude plugin update tokenlore@tokenlore`, then `/reload-plugins`.

What changes in each version is in [CHANGELOG.md](CHANGELOG.md).

## Usage

### Pairing

1. On the server's website, on the page "Add a device" (Settings → "Devices & accounts"), create a pairing code. The page shows the "Ready-made line for Claude Code" `/tokenlore:connect …` with code and expiry time; if a CA certificate is stored on the server under Settings → "Server", its fingerprint (`--ca`) is already included.
2. Enter this command in Claude Code on the device, for example:

   ```
   /tokenlore:connect https://tokenlore.example.org 123456 --name "My PC"
   /tokenlore:connect https://tokenlore.lan 123456 --ca <fingerprint> --name "My PC"
   ```

   The first line is for a server with a publicly trusted certificate (for example Let's Encrypt), the second for a server with its own CA. Without `--name`, a new device is named after the computer; when pairing again, the name on the server stays. For spaces in the name, use double quotes. Single quotes and apostrophes (`'`) are not allowed in the arguments.
3. Check: `/tokenlore:status` shows the connection instead of "Not connected".

**Careful:** Type the line yourself or check it closely, and paste only lines that your own server produced. A line from someone else pairs your device with someone else's server.

**Server address:** `https://` is required. A path is allowed when the server is not at the root, for example `https://example.org/tokenlore` or, on web hosting without rewrite rules, `https://example.org/tokenlore/index.php`. The API paths are appended (`…/index.php/api/plugin/ingest`). Query, fragment and user info are not allowed.

**With `--ca`** (server with its own CA): The plugin downloads the CA certificate, compares the fingerprint and then trusts only this CA (chain check with host name check, no proxy, no redirects). An empty fingerprint is rejected, and the server must confirm the same fingerprint during pairing.

**Without `--ca`** (server with a publicly trusted certificate): The plugin trusts the device's system certificates (with host name check, without proxy, without redirects) and stores no CA. A fingerprint in the pairing answer is then not checked; if the server reports one, the plugin pairs and adds a line pointing to `--ca`. If your server uses its own CA, give `--ca`: without the fingerprint, a fake server could not be detected. Also keep in mind: the system certificates may have been extended by a company proxy or security software that reads HTTPS traffic. If you want to rule that out, give `--ca`.

**Stored CA:** A connection paired with `--ca` always trusts only this CA and never falls back to the system certificates.

**Pairing again:** Another `/tokenlore:connect` with a fresh code pairs this device again, also after it was revoked on the server or after the plugin was reinstalled. The server recognises the computer and keeps the same device; `connect` then reports "Existing device paired again". Details under [One computer, one device](#one-computer-one-device).

### Commands

| Command | Effect |
|---|---|
| `/tokenlore:menu` | menu: device and last sync at the top, below that detailed status, change email level and update plugin |
| `/tokenlore:connect <https://server> <code> [--ca <fingerprint>] [--name <device name>] [--vorgaenger gleich\|neu\|spaeter]` | pair the device or pair it again; for a [copied folder](#copied-configuration-folder) it asks whether this computer is the old device, `--vorgaenger` answers the question in advance |
| `/tokenlore:sync` | sync right away |
| `/tokenlore:status [--next] [--warnings]` | show connection and sync; with `--next` the next batch, with `--warnings` the texts of the warnings |
| `/tokenlore:email [off\|short\|full]` | choose the email level (selection dialog) or set it |
| `/tokenlore:disconnect` | disconnect the device |

`/tokenlore:status` and `/tokenlore:email` are missing from the list when you type `/`, because the menu leads to both; typed in full, they run like the others.

### What happens at session start

The plugin registers a hook with Claude Code that runs at every session start, **also without pairing**:

1. It reads the session ID that Claude Code passes to it, and the session's account ID: the account the desktop app passes, otherwise the logged-in account from `~/.claude.json`. It appends both as one line to `sitzungen.jsonl` in the archive folder (see [Archive](#archive)). A session belongs to exactly one account; this way it keeps that account even if you later log in with another one. Without an identity file (never paired) it writes nothing.
2. Only if the device is paired does it start the sync in a detached process. Without pairing it stops after step 1, without network traffic.
3. If the device is paired and there is a problem you need to fix, it shows a message that starts with "tokenlore:" (see [Messages](#messages)).

The account of a request is stored in the archive. If its session already has an account there, that one applies; otherwise the account at session start, otherwise `ownerAccountUuid` from the session file, otherwise the account of the session doing the archiving. The account at session start comes first because the session file of a desktop session sometimes names the account from `~/.claude.json`. If Claude starts `claude -p` itself inside a desktop session, that session counts for the desktop app's account, even if it runs with the login from `~/.claude.json`.

Claude Code never waits for this (emergency stop after 2 s, also without network).

### What happens at session end

A second hook runs when a session ends (on exit, on `/clear` and when switching with `/resume`). If the device is paired and the last sync attempt was at least 5 minutes ago, it starts the sync in a detached process. So the session you just ended is on the server without you starting a new one. The last request of this session and of its subagents counts as finished right away. If the last sync attempt was less than 5 minutes ago, the hook does not sync: the other requests of the session come with the next sync, and its last request with the first sync that runs at least 5 minutes after the last line of its session file. Nothing is lost, and nothing counts twice, not even if you continue the session later.

Claude Code never waits for this (emergency stop after 1 s, also without network).

### Messages

The sync runs in the background. Anything you need to fix yourself is shown at session start and in `/tokenlore:status`. If you need to pair again, the message lists the steps: get a code at `<server>/settings/add-device` and paste the command the website shows into Claude Code. You do not need to disconnect first (`/tokenlore:disconnect`); `connect` replaces the old connection.

| Message | Meaning | What to do |
|---|---|---|
| "This folder comes from another computer or another pairing …" | The identity file `tokenlore-id` does not match the one used for pairing, or it comes from another computer, for example because the data folder or `~/.claude` was copied. Until you pair again, nothing goes to the server, neither requests nor history; nothing is lost, everything open follows after pairing. | Pair again. |
| "This device was paired again elsewhere …" | The same device was paired with a newer key; the key here is revoked. This happens, for example, when a copied data folder including the key was paired again on another computer. | If this computer should keep delivering: pair again. |
| "This device was revoked on the server …" | The device or the key was revoked on the website. | If it should deliver again: pair again. It stays the same device with its numbers. |
| "The server doesn't know this device's key …" | The server does not know the key, for example after the server was set up from scratch. | Pair again. |
| "The server no longer knows this device's signing key …" | Another device reported the same signing key when pairing and so took it over, for example because the data folder including `sign.key` was copied to another computer. Until you pair again, nothing goes to the server; your numbers wait in the archive. | Pair again; the other device then loses the key. If `sign.key` is also missing, see the note "… older archive lines are not sent to the server …". | <!-- doku-ok: Wortlaut der Meldung -->
| "Signing key is missing, please pair again." | The private signing key is missing or does not match the stored public part. Until you pair again, nothing goes to the server. | Pair again; this creates a new key, and the server keeps checking older lines with the replaced one. |
| "Your tokenlore server is older than this plugin …" | The signing key is missing, and the server is too old for this plugin; pairing again fails there. This shows up on a device that was paired by a plugin version without a signing key. Until then nothing goes to the server. | Ask the operator to update the server, then pair again. Your numbers wait on the computer. |
| "The server's database comes from an older version …" | The server runs a new tokenlore version, but its database comes from an older one. Until the operator sets tokenlore up again there, the server accepts nothing; your numbers wait in the archive. | Tell the server's operator; the instructions are on the server's website. Then pair again. |
| "Please update tokenlore to at least …" | The server no longer accepts this plugin version. The data waits in the archive. | Run the command from the message (see [Updating](#updating)); afterwards everything open goes out. You do not need to pair again. |

On top of that there are notes from the server about the last sync, as a line `Note: …` in `/tokenlore:status`, after `/tokenlore:sync` and at the next session start. There is nothing to do:

| Note | Meaning |
|---|---|
| "… requests were already on the server …" | The server already had these requests, for example after pairing again or after the archive was created again. It does not count them twice. |
| "… already with another user …" | Every request counts only once on the server, for the user who delivered it first. This happens, for example, when someone copied a Claude folder. The server only gives the number, never the other user. New work on this computer counts normally. |
| "The server did not accept … from before pairing …" | Another device delivered exactly the same numbers from `stats-cache.json` for these days; they count there. The plugin remembers the days in `geliefert.json` and does not send them again until you pair again. |
| "… older archive lines are not sent to the server …" | These lines are signed with an earlier signing key of this computer that the server assigns to another device (for example taken over through a copied `sign.key`, lost here). They stay unchanged in the archive and are not sent; whatever of them was never delivered is missing on the server. New requests keep going out, nothing counts twice. The plugin remembers such keys until the next pairing; the number is in `geliefert.json`. `status`, `sync` and `connect` show this note. If the other device is the same computer: merge both on the website under Settings → "Devices & accounts", then pair this device again; then the lines go out. Pairing again alone is not enough. | <!-- doku-ok: Fachbegriff früherer Signaturschlüssel -->

In `/tokenlore:status`, a foreign folder or computer appears as a line `Important: …`, a rejected key as `Last error: …` or, if a different error came after it, as `Key rejected: …`. If the computer's system ID cannot be read, the plugin still delivers and shows a line `Warning: …` in `/tokenlore:status`, because it then cannot detect a copied folder.

## One computer, one device

A computer stays one device on every server, whether you revoke it, pair it again or reinstall the plugin. More precisely: a device is a Claude configuration folder (`~/.claude`, or the folder from `CLAUDE_CONFIG_DIR`), recognised by the identity file `tokenlore-id` in it.

- **Pairing again:** A new `/tokenlore:connect` to a server that knows this computer pairs the same device again. Its numbers stay, all older keys of this device are revoked afterwards, and a revocation on the website is lifted. The device name on the server stays, for example one you set on the website; only with `--name` does the device get the new name.
- **Server moves:** The server is recognised by its ID (`server_id`), not by its address. If it moves to a new address with its database, you pair again with the new address and stay the same device.
- **Another server:** On another server the computer becomes a device of its own there. The signing key stays; earlier signing keys are sent along when pairing, so the server can check older lines too.
- **After every pairing:** The whole archive, including the history from `stats-cache.json`, goes to the server once more, on every server, each line once. Whatever the server already has, it leaves unchanged. So everything arrives completely everywhere and never counts twice, not even after pairing several times.
- **Merging:** If two devices on the server show the same finished days, it is probably the same computer. The website then asks "Merge?"; devices are merged only after you confirm. After that the plugin keeps delivering without pairing again. If you chose "No" when asked about the predecessor, the website never suggests merging these two devices.
- **Computer set up again:** If you restore `~/.claude` from a backup onto the freshly set-up computer, `/tokenlore:connect` asks whether this is the old device. With "Yes" it stays one device with all its numbers (see [Copied configuration folder](#copied-configuration-folder)).
- **Another computer:** Another computer is a device of its own, also when you switch to a new computer; the server adds both together. Revoke the old device on the website. If you copied `~/.claude` to the new computer, `/tokenlore:connect` asks; choose "No" if the old computer keeps running.
- **Check before every delivery:** Before every sync the plugin compares the identity file with the pairing, and the system ID with the one in the identity file. If either does not match, it delivers nothing and tells you (see [Messages](#messages)). The check does not detect a computer, virtual machine or container cloned after the plugin was installed, because the copy has the same system ID and the same identity file.

### The identity file

`tokenlore-id` is in the Claude configuration folder, usually `~/.claude/tokenlore-id`. The plugin creates it at the first pairing and never deletes it, not on `/tokenlore:disconnect` and not on uninstall. It is a small JSON file with these fields:

| Field | Meaning |
|---|---|
| `id` | The ID of this folder: 32 hex characters. The plugin creates it at random (128 bits); it is not derived from the system ID or the folder path, so a computer cloned from another one before the plugin was installed still gets an ID of its own. An existing ID stays as it is. From it and the server ID (`server_id`) the plugin computes `device_source`. |
| `machine` | Hash (HMAC-SHA256 with a fixed key) of this computer's system ID (Linux `/etc/machine-id`, macOS the hardware UUID, Windows the `MachineGuid`). From it the plugin can tell whether the folder was copied from another computer. Empty if the system ID cannot be read. |
| `predecessor` | For a copied folder, the ID of the computer it comes from; otherwise empty. From it the plugin computes `predecessor_source` when pairing (see [Copied configuration folder](#copied-configuration-folder)). |

A copy of the file is kept in the state file `state.json`. If the file is missing or damaged, `/tokenlore:connect` restores it from the copy. If file and copy differ, the file wins. If the copy is missing too (for example because you deleted the file and the data directory), `/tokenlore:connect` creates a new random ID. If the file exists but cannot be read (for example because of missing permissions), `/tokenlore:connect` changes nothing and stops with an error.

If the file is damaged and there is no copy, it is kept next to it as `tokenlore-id.kaputt`, and the folder gets a new random ID too.

In both cases with a new ID: To keep the same device, get a code for the old device first: on the website under Settings → "Devices & accounts", choose "Pair again" on its card, and use that code with `/tokenlore:connect`. If you pair with an ordinary code instead, the computer becomes a new device and the old one stays on the server without sending. The website suggests "Merge?" for the two only if both show at least three identical finished days from Claude Code's history. Your totals stay correct either way; until the two are merged, the box "From before tokenlore" on the website can also list days that the old device already covers with its requests. Otherwise revoke the old device.

### Copied configuration folder

If the identity file comes from another computer (you copied `~/.claude` or restored it from a backup), the plugin delivers nothing until you pair again. When pairing, the folder gets a new ID; the ID it came from is stored as `predecessor` in the file. It gets an archive of its own; it never delivers the archive of the original computer.

**The question when pairing:** If the original computer is one of your devices on the server, `/tokenlore:connect` asks in Claude Code, in a selection dialog, whether this computer is the old device. The question is short: it names the old device and its last delivery; a different operating system and the old device's signing key only when they apply. Each answer says in a few words what happens next, and the recommended one comes first:

- If the old device delivered in the last 24 hours, it seems to be in use. The question warns about this and recommends "No".
- Otherwise it recommends "Yes", for example after a computer was set up again.

You have to decide; the plugin and the server never decide alone. The three answers and what they do, in more detail (the dialog shows the old device's name, here "Laptop"):

| Answer | What happens next |
|---|---|
| "Yes: this computer becomes "Laptop" …" | This computer pairs the old device again and stays one device with all its numbers. History days of this folder do not count on top of days on which the old device delivered requests. Another computer that delivers as this device stops delivering ("This device was paired again elsewhere …") until you pair it again. |
| "No: separate device …" | This computer becomes a device of its own; the old one keeps delivering as before. The question never comes back for these two devices, neither in Claude Code nor on the website. Requests that the original computer already delivered are not counted twice, and history days with exactly the same numbers are rejected; days with different numbers can count twice. |
| "Later: separate device, decide on the website" | This computer becomes a device of its own and delivers. The website shows the question under Settings → "Devices & accounts"; "Yes" there merges both devices and has the same effect as "Yes" here, "No" the same as "No" here. |

If you skip the dialog or type your own answer, the plugin does not pair. The code stays valid until it expires (10 minutes after it was created on the website), and the message lists the three ready-made commands. You can also give the answer directly, for example when no selection dialog appears; the plugin then prints the question as text with the same commands:

```
/tokenlore:connect https://tokenlore.example.org 123456 --vorgaenger gleich
/tokenlore:connect https://tokenlore.example.org 123456 --vorgaenger neu
/tokenlore:connect https://tokenlore.example.org 123456 --vorgaenger spaeter
```

`gleich` means "Yes", `neu` means "No", `spaeter` (also `später`) means "Later". If no question is pending, the server ignores the answer and pairs as without it.

No question comes in these cases; pairing then works as without a copied folder:

- The original computer is not one of your devices on this server (it belongs to another user, was deleted, or was never paired there). This computer becomes a device of its own. If both devices show the same finished days, the website suggests merging them.
- The pairing code is for a specific device. Then it pairs exactly that device again.
- The server already knows this computer, for example from an earlier answer. Then it pairs the same device again.
- The server does not support the question. This computer becomes a device of its own, and the website suggests merging as in the first case.

If the copy also contained `sign.key`, the new computer takes over this signing key when pairing: the original one then reports "The server no longer knows this device's signing key …" and gets it back by pairing again, after which the other one loses it. If the original computer has also lost `sign.key` by then, it gets a new key when pairing and keeps delivering new requests; older lines with the taken-over key are not sent (note "… older archive lines are not sent to the server …"). If the other device is the same computer, merge both on the website under Settings → "Devices & accounts" and then pair again; then the older lines go out too. So do not copy the data folder to another computer. <!-- doku-ok: Wortlaut der Meldung -->

## Storage and keys

- **Data directory:** `$TOKENLORE_DATA_DIR`, otherwise `<user config folder>/tokenlore` (Windows `%AppData%\tokenlore`, Linux `~/.config/tokenlore`, macOS `~/Library/Application Support/tokenlore`). It holds the state file `state.json`, the connection `connection.json`, the result of the last sync `status.json`, the archive `archiv/` (see [Archive](#archive)) the key and local mapping for MCP tool names `tool-alias.key` and `tool-aliases.tsv` (see [What is sent?](#what-is-sent), never sent), and, if needed, `device.key` and `sign.key`.
- **Why not in the Claude folder:** The data directory belongs to tokenlore alone. The program finds the same data whether Claude Code starts it or you run it in a terminal, and removing the plugin does not delete the archive; you delete it yourself (see [Uninstalling](#uninstalling)).
- **Identity file:** `tokenlore-id` in the Claude configuration folder, usually `~/.claude/tokenlore-id` (see [The identity file](#the-identity-file)); a copy is kept in the state file.
- **Cache folder:** `<user cache folder>/tokenlore` (Windows `%LocalAppData%\tokenlore`, Linux `~/.cache/tokenlore`, macOS `~/Library/Caches/tokenlore`) with the lock file `tokenlore.lock`.
- **Device key:** in the system keychain (Windows Credential Manager, macOS Keychain, Linux Secret Service), otherwise in the file `device.key` (readable only by your user) in the data directory. It never appears in `settings.json`, on a command line, in output or in a log.
- **Signing key:** stored the same way as the device key, under its own entry, otherwise in the file `sign.key` (readable only by your user) in the data directory. It is created at the first pairing and stays on `/tokenlore:disconnect` and every later pairing. If pairing creates a new ID and the state file has no signing key on record (for example on a computer cloned before installation, or after you deleted the identity file and the data directory), the plugin creates a new signing key and does not take over one that is still stored under the same name. If it is missing, the plugin does not create a new one when delivering, but reports "please pair again".
- **Limit of the protection:** The keychain encrypts the key at rest, but does **not** shield it from other programs running as the same user. Anyone who can run code as your user can read it. A key that was passed on by mistake can be revoked on the server.
- **Your own data directory:** If you set `TOKENLORE_DATA_DIR`, use only a folder that belongs to you alone and that no other user can write to. A folder outside your user profile (Windows) or home folder (Linux, macOS), for example under `/tmp` or on a shared drive, can inherit loose permissions or may already have been created by someone else. The default is the safest choice.

## Uninstalling

1. `/tokenlore:disconnect` removes the device key and the connection on the device. Then also revoke the device on the server, otherwise its key stays valid there.
2. Remove the plugin: `/plugin uninstall tokenlore@tokenlore`
3. Delete the data directory and the cache folder (see above).

The identity file `~/.claude/tokenlore-id` stays. If you install the plugin again later, this computer pairs as the same device. If it should become a new device, delete that file too.

## License

MIT, see [LICENSE](LICENSE). The programs in `bin/` include libraries under other licenses; their texts are in [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES). <!-- doku-ok: Ziele liegen im veröffentlichten Paket -->

tokenlore is not a product of Anthropic and is not affiliated with Anthropic. "Claude" and "Claude Code" are trademarks of Anthropic.
