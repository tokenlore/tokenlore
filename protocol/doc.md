# Ingest protocol, version 2

A delivery batch is a JSON object (`Batch`). It contains numbers and metadata, never message content, tool inputs or outputs, file paths, project names or a project ID. Text appears only in the fields that the tables below mark as text, for example model and tool names or short values in `usage`.

Every request, every API error and every history day is stored in the plugin's archive as a signed line and goes to the server unchanged in that form. The server accepts only lines whose signature matches a signing key of the delivering device.

## Limits

| Limit | Value |
|---|---|
| Batch size (JSON) | ≤ 1,048,576 bytes |
| Lines in `requests` per batch (requests and errors together) | ≤ 2000 |
| History days per batch (`legacy_days`) | ≤ 10,000 |
| Sessions per batch | ≤ 10,000 |
| Envelope | JSON object with exactly the keys `z` and `s` |
| `z` | text, valid UTF-8, ≤ 8192 bytes; a JSON object (see content line), compact: no whitespace (space, tab, line feed, carriage return) outside strings; no key twice in one object, at any level |
| `s` | Base64 (standard alphabet, with `=`), exactly 88 characters, decodes to 64 bytes |
| Signing key (`sign_public_key`, entries of `sign_public_keys_previous`) | Base64 (standard alphabet, with `=`), exactly 44 characters, decodes to 32 bytes |
| `sign_public_keys_previous` | ≤ 16 entries |
| Signing keys per device on the server | ≤ 32 distinct (all ever reported together, also after merging; the most recently reported `sign_public_key` stays, beyond that the oldest drop out, see Pairing) |
| `sign_public_key_proof` | Base64 (standard alphabet, with `=`), exactly 88 characters, decodes to 64 bytes |
| Model name (`model`, `requested_model`, keys in `models`) | `^[A-Za-z0-9._-]{1,64}$` |
| `effort`, `entrypoint`, `stop_reason`, `prompt_cache_requested`, `cache_miss_reason`, `error`, `rate_limit_type`, `limit_status`, `overage_status` | `^[A-Za-z0-9_.-]{1,32}$` |
| `attribution_plugin`, `attribution_agent` | `^[A-Za-z0-9._:-]{1,64}$` |
| `tool_input_stream_ms`, `thinking_duration_ms` | integer 0 – 86,400,000 (milliseconds) |
| `api_error_status` | integer 100 – 599 |
| `resets_at` | integer 0 – 100,000,000,000 (Unix seconds) |
| Email | ≤ 254 characters, contains `@`, no control characters, Unicode format characters (Cf, Zl, Zp, Co), spaces, `<>"` |
| IDs (`*_id`, `uuid`, `parent_uuid`) | `^[A-Za-z0-9._:-]{1,128}$`; `request_id` may be empty (some backends send none) |
| Tool name | `^[A-Za-z0-9._:-]{1,128}$`, ≤ 64 tools per request, count 1 – 10,000; the plugin writes other names as `_invalid` |
| `cc_version`, `plugin_version` | `^[0-9A-Za-z.+-]{1,32}$` |
| `min_plugin_version` | `^[0-9]+\.[0-9]+\.[0-9]+$` |
| Counter fields in `usage` (table "Counters") | integer 0 – 100,000,000; `web_search_requests`, `web_fetch_requests` 0 – 10,000 |
| `usage` otherwise | JSON object; at most 4 levels deep (`usage` itself is level 1); ≤ 256 values in total; keys `^[A-Za-z0-9_]{1,64}$`; lists ≤ 64 entries; values are a finite number, `true`, `false`, `null`, text ≤ 64 characters without control and Unicode format characters (Cf, Zl, Zp, Co), object or list |
| `utc_offset_min` | −840 – 840 |
| `ts` | `^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`, not before 2024-01-01 and not more than 5 min in the future; the plugin checks with its own clock, the server with its own |
| `device` | `os` ∈ windows, linux, darwin; `arch` ∈ amd64, arm64; `tz` a loadable IANA name, ≤ 64 characters, not `Local`; `plugin_version` as above |
| History day | `date` `YYYY-MM-DD` from 2024-01-01 up to and including tomorrow (UTC); numbers 0 – 10^12; ≤ 64 models per day |
| `complete_before` | `^[0-9]{4}-[0-9]{2}-[0-9]{2}$` (10 characters) and a valid calendar date; may be in the future |
| Device name | 1 – 64 characters, valid UTF-8, no control or format characters |
| Device key | `^tl_dk_[A-Za-z0-9_-]{43}$` |
| `device_source`, `predecessor_source`, `server_id` | `^[0-9a-f]{64}$` (exactly 64 hex characters, lower case) |
| `predecessor_answer` | `same`, `new` or `later`, spelled exactly like this |

Plugin and server check every batch against these rules, each with its own implementation; this file is authoritative for both. The plugin's implementation is in `protocol/validate.go` in the repo tokenlore/tokenlore. The plugin leaves out invalid or wrongly signed lines before sending (with a warning), so that a single line never blocks the whole sync. For an account with an invalid address, the plugin sends the account without the address.

## Signed line

### Envelope

Every line in the archive and every entry in `requests` and `legacy_days` is an envelope:

| Field | Type | Meaning |
|---|---|---|
| `z` | string | the content line: a JSON object as text, compact on one line |
| `s` | string | Ed25519 signature over the content line, Base64 |

**Signing:** Ed25519 as in RFC 8032 (pure Ed25519, not Ed25519ph), detached signature of 64 bytes. The signed bytes are `tokenlore-archiv-v1` + a line feed (byte `0x0A`) + the UTF-8 bytes of the decoded value of `z`, that is the content line itself, not its escaped form in the envelope's JSON (where `\"` stands for `"`). The 8192-byte limit applies to this decoded value. The prefix makes sure a signature never counts for anything else. Go: `ed25519.Sign`; PHP: `sodium_crypto_sign_verify_detached($s, "tokenlore-archiv-v1\n" . $z, $key)`.

**Reading:** The receiver decodes the envelope, checks the signature over the decoded text `z` and then reads the fields from exactly this text. There is no rebuilt byte form: the order of the keys and the way numbers are written in `z` are decided only by the plugin when writing, and nobody recomputes them. `z` goes into the batch unchanged. The server additionally checks two form rules, because JSON readers handle them differently: `z` is compact (no whitespace outside strings), and no object in `z` has a key twice; otherwise 400 with the path of the line. The plugin always writes `z` this way (Go: `encoding/json` from structs and maps).

**Example line** (a request; test key, only for examples and tests):

```json
{"z":"{\"kind\":\"request\",\"request_id\":\"req_011CBeispiel0000000001\",\"message_id\":\"msg_01Beispiel000000000001\",\"session_id\":\"0d6c5e7a-1f2b-4c3d-9e8f-0a1b2c3d4e5f\",\"uuid\":\"5b1c2d3e-4f50-4617-8293-a4b5c6d7e8f9\",\"parent_uuid\":\"4a0b1c2d-3e4f-4506-9718-293a4b5c6d7e\",\"ts\":\"2026-10-23T21:30:00Z\",\"utc_offset_min\":120,\"model\":\"claude-opus-5-5\",\"requested_model\":\"claude-opus-5-5\",\"effort\":\"medium\",\"entrypoint\":\"cli\",\"cc_version\":\"2.1.309\",\"stop_reason\":\"tool_use\",\"subagent\":false,\"tools\":{\"Bash\":1,\"Read\":1},\"account_id\":\"6f1e2d3c-4b5a-4968-8776-655443322110\",\"prompt_cache_requested\":\"1h\",\"tool_input_stream_ms\":850,\"thinking_duration_ms\":4200,\"attribution_plugin\":\"codecycle\",\"attribution_agent\":\"codecycle:builder\",\"cache_miss_reason\":\"ttl_expired\",\"usage\":{\"input_tokens\":10,\"cache_creation_input_tokens\":300,\"cache_read_input_tokens\":4000,\"output_tokens\":200,\"output_tokens_details\":{\"thinking_tokens\":50},\"server_tool_use\":{\"web_search_requests\":1,\"web_fetch_requests\":0},\"service_tier\":\"standard\",\"cache_creation\":{\"ephemeral_1h_input_tokens\":300,\"ephemeral_5m_input_tokens\":0},\"inference_geo\":\"global\",\"iterations\":[],\"speed\":\"standard\"}}","s":"hv28cJW3XjIMHkOgV+CYeuz3A12Dk9UfYMoup/KgrpX7is7pRdMquB4Q/Mz5xGAYcz6PWbGL1YW5zZCMBeryAw=="}
```

A history day with the same key:

```json
{"z":"{\"kind\":\"day\",\"date\":\"2026-03-14\",\"models\":{\"claude-opus-5-5\":182000,\"claude-haiku-4-5\":4100},\"activity\":{\"messages\":240,\"sessions\":3,\"tool_calls\":57},\"complete_before\":\"2026-10-20\"}","s":"dlyp5qNc5zqK1sfBwAE1iQjWOhCDb/2LL7IWwo+uJm0Znuf2a5BopXYaZkJcFf5nlo+mLnlAgE3nJCFmu71ACw=="}
```

Test key: private seed (hex) `000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f`, public key (Base64) `A6EHv/POEL4dcN0Y50vAmWfk1jCbpQ1fHdyGZBJVMbg=`. The signatures of all example lines in this file are valid; if one byte of `z` changes, the signature is no longer valid. IDs and numbers are made up.

### Content line: request

`kind` is `request`. Unique by (`request_id`, `message_id`), across all users. A request is in the archive exactly once, and only when it is finished: in the same log file a line of another request with a later timestamp follows, the file has not changed for at least 5 minutes, or the session has ended (hook `SessionEnd`; this also covers the files of its subagents). If more lines of an archived request show up later, the archive line stays unchanged.

The content line contains only the keys of this table; any other key is an error. Optional fields are left out entirely when the log does not have the value; an optional text (`uuid`, `parent_uuid`, `requested_model`, `effort`, `entrypoint`, `cc_version`, `stop_reason`, `prompt_cache_requested`, `attribution_plugin`, `attribution_agent`, `cache_miss_reason`) and an optional duration (`tool_input_stream_ms`, `thinking_duration_ms`) are also left out when they break their limit. If any other field breaks its limit, or the line gets longer than 8192 bytes, the plugin does not take the request and counts it as a warning.

| Field | Type | Required | Limit | Source in the Claude Code log |
|---|---|---|---|---|
| `kind` | string | yes | `request` | – |
| `request_id` | string | yes | ID, may be empty | `requestId` |
| `message_id` | string | yes | ID | `message.id` |
| `session_id` | string | yes | ID | `sessionId` |
| `uuid` | string | no | ID | `uuid` of the request's first log line |
| `parent_uuid` | string | no | ID | `parentUuid` of the request's first log line |
| `ts` | string | yes | see `ts` | `timestamp` of the first log line, in UTC |
| `utc_offset_min` | int | yes | −840 – 840 | the device's local time offset at that moment, in minutes |
| `model` | string | yes | model name, not `<synthetic>` | `message.model` |
| `requested_model` | string | no | model name | `requestedModel` |
| `effort` | string | no | like `effort` | `effort` |
| `entrypoint` | string | no | like `entrypoint` | `entrypoint`, e.g. `cli` |
| `cc_version` | string | no | like `cc_version` | `version` (Claude Code version) |
| `stop_reason` | string | no | like `stop_reason` | last non-empty `message.stop_reason` |
| `subagent` | bool | yes | – | request from a subagent (file under `subagents/` or `isSidechain: true`) |
| `tools` | {name: count} | no | tool name, count | names of the `tool_use` blocks from `message.content` with their counts; only the names, never the inputs. MCP tools (`mcp__<server>__<tool>`) appear as `mcp__s<8 hex>__t<8 hex>` (HMAC under a key that stays on the device) or `mcp__hidden`, never in clear text |
| `account_id` | string | no | ID | a session has exactly one account: if the session already has an account in the archive (same or previous month), that one; otherwise the account at session start (`sitzungen.jsonl`), otherwise `ownerAccountUuid`, otherwise the account of the session doing the archiving. Account of a session: the one the desktop app passes in `CLAUDE_CODE_ACCOUNT_UUID`, otherwise `oauthAccount.accountUuid` from `.claude.json` |
| `prompt_cache_requested` | string | no | like `effort` | `promptCacheRequested`, e.g. `1h` or `5m` |
| `tool_input_stream_ms` | int | no | 0 – 86,400,000 | `toolInputStreamMs` |
| `thinking_duration_ms` | int | no | 0 – 86,400,000 | `thinkingDurationMs` |
| `attribution_plugin` | string | no | `^[A-Za-z0-9._:-]{1,64}$` | `attributionPlugin` |
| `attribution_agent` | string | no | `^[A-Za-z0-9._:-]{1,64}$` | `attributionAgent`, e.g. `codecycle:builder` |
| `cache_miss_reason` | string | no | like `effort` | `message.diagnostics.cache_miss_reason.type` |
| `usage` | object | yes | see `usage` | the block `message.usage` of the request's log line with the largest `output_tokens`, on a tie the last one |

The six fields from `prompt_cache_requested` to `cache_miss_reason` come from the log line that `usage` comes from; if a field is missing there, from the last line of the request that has it. A request with one of these fields needs the server feature `request_details` (see "Server ID").

**`usage`** is the whole block from the log, so that new token types are kept without a new plugin. Before signing, the plugin brings it within the limits: text over 64 characters is cut to 64 characters, lists over 64 entries to 64 entries; keys with another pattern, objects and lists beyond the fourth level, values beyond 256 (counted in alphabetical order of the keys, an object or list before its content), text with control and format characters and non-finite numbers are dropped, and so is a counter that is `null` (it then counts as 0). So a line in the archive never breaks the limits.

**Counters:** Plugin and server read the numbers of a request from `usage` like this; a missing value counts as 0:

| Counter | Path in `usage` |
|---|---|
| `input` | `input_tokens` |
| `output` | `output_tokens` |
| `cache_create` | `cache_creation_input_tokens` |
| `cache_read` | `cache_read_input_tokens` |
| `cache_1h` | `cache_creation.ephemeral_1h_input_tokens` |
| `cache_5m` | `cache_creation.ephemeral_5m_input_tokens` |
| `thinking` | `output_tokens_details.thinking_tokens` |
| `web_search` | `server_tool_use.web_search_requests` |
| `web_fetch` | `server_tool_use.web_fetch_requests` |

A counter that is present but is not an integer within its limit is an error. The other top-level keys of `usage` with a number or text as value (for example `service_tier`, `speed`, `inference_geo`) count as `extra`: alphabetical, at most 16.

**Never in a content line:** `message.content` (except the tool names of a request), `apiError`, `wireToolInputs`, `wireIngestContext`, `cwd`, `gitBranch` and any other field outside the tables of the content lines. The plugin does not take new fields from the logs; it only reports their names in `status`: top-level keys and keys of `message` (as `message.<name>`) in lines of a request that are neither on its list of known fields nor on its block list. It skips names with characters other than `A–Z`, `a–z`, `0–9`, `_` and `-`, and cuts names longer than 64 characters.

### Content line: error

`kind` is `error`. An error line records an API error: a log line with `isApiErrorMessage: true` and `message.model` `<synthetic>`. It carries only fixed values and numbers, never the error text `apiError` and never `message.content`; it has no model.

Unique by (`request_id`, `message_id`) among the error lines, across all users. Repeated delivery and precedence work as for requests (see "Server validation rules"). Error lines are in the same archive files as requests and go into `requests` in the batch; the server tells them apart by `kind`. An error line needs the server feature `request_details` (see "Server ID").

The content line contains only the keys of this table; any other key is an error. Optional fields are left out entirely when the log does not have the value or it breaks its limit.

| Field | Type | Required | Limit | Source in the Claude Code log |
|---|---|---|---|---|
| `kind` | string | yes | `error` | – |
| `request_id` | string | yes | ID, may be empty | `requestId` |
| `message_id` | string | yes | ID | `message.id` |
| `session_id` | string | yes | ID | `sessionId` |
| `uuid` | string | no | ID | `uuid` |
| `parent_uuid` | string | no | ID | `parentUuid` |
| `ts` | string | yes | see `ts` | `timestamp`, in UTC |
| `utc_offset_min` | int | yes | −840 – 840 | as for a request |
| `entrypoint` | string | no | like `entrypoint` | `entrypoint` |
| `cc_version` | string | no | like `cc_version` | `version` |
| `subagent` | bool | yes | – | as for a request |
| `account_id` | string | no | ID | as for a request |
| `api_error_status` | int | no | 100 – 599 | `apiErrorStatus` (HTTP status) |
| `error` | string | no | like `effort` | `error`, e.g. `rate_limit` |
| `rate_limit_type` | string | no | like `effort` | `quotaLimits.rateLimitType` |
| `limit_status` | string | no | like `effort` | `quotaLimits.status` |
| `overage_status` | string | no | like `effort` | `quotaLimits.overageStatus` |
| `is_using_overage` | bool | no | – | `quotaLimits.isUsingOverage` |
| `resets_at` | int | no | 0 – 100,000,000,000 | `quotaLimits.resetsAt` (Unix seconds) |

**Example line** (an API error; test key as above):

```json
{"z":"{\"kind\":\"error\",\"request_id\":\"req_011CBeispiel0000000002\",\"message_id\":\"msg_01Beispiel000000000002\",\"session_id\":\"0d6c5e7a-1f2b-4c3d-9e8f-0a1b2c3d4e5f\",\"uuid\":\"6c2d3e4f-5061-4728-93a4-b5c6d7e8f9a0\",\"parent_uuid\":\"5b1c2d3e-4f50-4617-8293-a4b5c6d7e8f9\",\"ts\":\"2026-10-23T21:31:00Z\",\"utc_offset_min\":120,\"entrypoint\":\"cli\",\"cc_version\":\"2.1.309\",\"subagent\":false,\"account_id\":\"6f1e2d3c-4b5a-4968-8776-655443322110\",\"api_error_status\":429,\"error\":\"rate_limit\",\"rate_limit_type\":\"five_hour\",\"limit_status\":\"rejected\",\"overage_status\":\"disabled\",\"is_using_overage\":false,\"resets_at\":1792800000}","s":"nOuq0dtyHwV4JjVZAYiv0ShJYBw8cWDWHas1Guz+0Dfs4YgTPzlz9hHdFI5qBe2iwDXLYssSTTljPwgWQRgHCA=="}
```

### Content line: history day

`kind` is `day`. A daily total from `stats-cache.json` for a day with no single request, compared by the local date as in `stats-cache.json`. The plugin takes the history into the archive once. Account unknown.

| Field | Type | Required | Limit | Meaning |
|---|---|---|---|---|
| `kind` | string | yes | `day` | – |
| `date` | string | yes | see history day | local date from `stats-cache.json` |
| `models` | {model name: tokens} | no | ≤ 64 models, tokens 0 – 10^12 | tokens per model on this day |
| `activity` | object | no | fields `messages`, `sessions`, `tool_calls`, each 0 – 10^12, all three required | activity on this day |
| `complete_before` | string | no | see `complete_before` | `lastComputedDate` from `stats-cache.json` when the history was taken in |

At least one of `models` and `activity` is present. Other keys are an error.

## Batch

| Field | Type | Meaning |
|---|---|---|
| `v` | int | protocol version, `2` |
| `device` | DeviceInfo | delivering machine |
| `accounts` | Account[] | only in the first batch of a delivery |
| `sessions` | Session[] | a session is in the batch of its first request |
| `requests` | envelope[] | requests and API errors, one content line with `kind: request` or `kind: error` per envelope |
| `legacy_days` | envelope[] | history days, one content line with `kind: day` per envelope |

An envelope in `requests` with `kind: day`, or in `legacy_days` with `kind: request` or `kind: error`, is an error.

## DeviceInfo

| Field | Type | Meaning |
|---|---|---|
| `os` | string | `windows`, `linux`, `darwin` |
| `arch` | string | `amd64`, `arm64` |
| `tz` | string | IANA time zone, e.g. `Europe/Berlin` |
| `plugin_version` | string | version of the plugin |

## Account

| Field | Type | Meaning |
|---|---|---|
| `account_id` | string | `accountUuid` of the Claude account |
| `email_mode` | string | `off`, `short` or `full` |
| `email` | string | only with `short` (shortened, e.g. `ma…@example.com`) or `full` |

The full address is in the archive once per account in `konten.jsonl`; the chosen level decides at sending time what of it goes into `email`. `email_mode: off` ⇒ the server deletes a stored address of this account.

## Session

| Field | Type | Meaning |
|---|---|---|
| `session_id` | string | Claude Code session ID |
| `cc_version` | string | Claude Code version |
| `account_id` | string | account, if known |

Sessions have no archive line of their own and no signature: the plugin derives them from the content lines of the delivery, once per `session_id`, with `cc_version` and `account_id` from the request of this session with the earliest `ts`.

A session exists on the server exactly once, across all users: it belongs to the user who delivered it first (as a session or with a request in it). If another user delivers the same `session_id`, the server skips the session and all requests in it (see **Precedence**).

An account is stored for a user only if that user has a request or session of their own with this `account_id` (already stored or in the same batch). Accounts in the first batch of a delivery whose own requests come only in a later batch are therefore created with the next delivery that sends the account list.

## Server validation rules

The server checks a delivery in this order and rejects the whole delivery on any violation, without storing anything:

1. Device key (401, see Delivery).
2. **Minimum version:** if `device.plugin_version` is older than the server's minimum version, it answers with 426 (see Minimum version).
3. Batch form and limits (400).
4. **Signature per line:** every envelope in `requests` and `legacy_days` needs a signature `s` that matches a signing key of the delivering device (see Signing keys of a device). If `s` is missing, is not valid Base64 of 64 bytes, or matches no key, it answers with 400 and the path of the envelope, for example `requests[3].s`. A line edited later, a line with someone else's key or a line without a signature therefore never reaches the database.
5. **Content line:** `z` is valid JSON, an object with exactly the allowed keys and values within their limits; otherwise 400 with path, for example `requests[3].z.usage.input_tokens`.

Then, per request and per history day, it stores the content line `z` and the signature `s` unchanged, plus the values read from it.

**Signing keys of a device:** The server knows, per device, the signing keys it reported when pairing, as `sign_public_key` or in `sign_public_keys_previous`, including those on revoked device keys, at most 32 (see Pairing, "Limit per device").

A signing key belongs to exactly one device, across all devices and users of the server. The server does not take an earlier key that already belongs to another device; `sign_public_key` with proof of possession always goes to the pairing device (see Pairing). <!-- doku-ok: Fachbegriff früherer Signaturschlüssel -->

A line is valid if one of the device's keys matches; the server first checks the key that was reported with the delivering device key. When two devices are merged, the target keeps the signing keys of both; the limit applies there too. Lines are never re-signed: old lines stay valid with the old key.

**Repeated delivery:** If a request the server has already stored comes again (same `request_id` and `message_id`, from the same user), it changes nothing: the line stored first stays, with its signature, even if the new line carries different numbers. The answer counts it in `known_requests`. The same goes for a history day the device already has: the first line stays as a whole; there is no per-field maximum. Stored values and signature always belong to exactly one line.

**Precedence:** Every request exists on the server exactly once. Whoever delivers it first owns it; deliveries from another user change nothing about it. If the session already belongs to another user, the server also skips new requests in it. What is skipped is neither stored nor rejected: the delivery counts as successful, and the answer gives only the number (`elsewhere_requests`), never the other user's name, device or numbers. The same device or another device of the same user is not another user: the rules for repeated delivery apply there.

### History on the server

The server uses a history day only for days (per device and local date) on which this device delivered no single requests; the local date of a request follows from `ts` and `utc_offset_min`. Otherwise it would count twice.

**Same days on other devices:** If the delivering device has no line for `date` yet and another device, of any user, has exactly the same `models` for the same day (same models with the same tokens), the server rejects this day: it is the same history, for example from a copied `~/.claude`. A day without `models` or with only 0 tokens is never rejected. The rest of the delivery is stored; the answer lists the rejected days (`legacy_rejected_days`). Different values on the same day on two devices both count. When two devices with the same day are merged, the line with the larger sum of tokens in `models` stays, as a whole, with its signature.

**Finished days:** `complete_before` says up to when `stats-cache.json` had been fully computed when the history was taken in. A day counts as finished if it is before this date and before today (UTC); so a date in the future only takes effect up to today. If the field is missing, the day does not count as finished. A day that was once finished stays finished.

## Server ID

`GET /api/plugin/info`, public, without device key, rate-limited per IP address.

Answer 200, JSON:

- `server_id` (string): ID of this server, 64 hex characters, lower case (32 random bytes). It is created at setup, stored in the database and never changes; a move with the same database keeps it.
- `min_plugin_version` (string): the oldest plugin version the server accepts, `x.y.z`
- `features` (list of strings): features the server supports beyond the basic form of the protocol. If the field is missing, it counts as an empty list. The plugin ignores unknown entries. Known entries:
  - `predecessor`: when pairing, the server accepts `predecessor_source` and `predecessor_answer` and can ask about the predecessor (see "Pairing", "Predecessor"). A server without this feature rejects the two fields as unknown with 400; so the plugin never sends them to it.
  - `request_details`: the server accepts the fields `prompt_cache_requested`, `tool_input_stream_ms`, `thinking_duration_ms`, `attribution_plugin`, `attribution_agent` and `cache_miss_reason` of the request line, and lines of kind `error`. A server without this feature rejects both with 400 (unknown key, unknown kind); how the plugin delivers then is described under "Delivering from the archive".

Errors: 429 for too many requests from the same IP address, with `Retry-After`; 503 for an old database (see "Old database"). Without an answer 200 the plugin does not pair.

## Minimum version

The minimum version is fixed in the server's code. Versions are compared by the three numbers `x.y.z` at the start, number by number; a suffix from `-` or `+` on does not count. A `plugin_version` that does not start with `x.y.z` counts as too old.

**Error 426** on pairing and delivery, when the reported `plugin_version` is older:

`{"error":"plugin_outdated","min_plugin_version":"x.y.z"}`

The plugin then shows "Please update tokenlore to at least x.y.z" with the command for it; the data stays in the archive and goes out after the update.

## Old database

If the server's database comes from a version before the archive, every call under `/api/` (including server ID, pairing and delivery) answers with 503:

`{"error":"<message for humans>","code":"old_database","reason":"old_database"}`

The case is recognised only by `reason`; the plugin does not evaluate the wording of `error` and ignores `code`. It shows `error` cleaned up (without control characters, shortened) on `connect`, `sync`, in `status` under "Last error" and at session start, as long as the last sync failed because of it, and does not retry right away; if `error` is missing, it shows a fixed text. A 503 without `reason` `old_database` means: server busy, try again later (with `Retry-After`).

## Pairing

Before pairing, the plugin fetches `GET /api/plugin/info` and derives `device_source` from it. Then `POST /api/plugin/pair` with a JSON object; with it, the plugin exchanges a one-time pairing code for a device key. The validation rules are under "Limits".

| Field | Type | Meaning |
|---|---|---|
| `code` | string | pairing code from the website, 6 digits |
| `device_name` | string | device name |
| `device_name_explicit` | bool, optional | `true` if the name was chosen explicitly (`connect --name`); if the field is missing, it counts as `false` |
| `os` | string | `windows`, `linux`, `darwin` |
| `arch` | string | `amd64`, `arm64` |
| `plugin_version` | string | version of the plugin; older than the minimum version ⇒ 426 |
| `device_source` | string | ID of the device for this server (see below) |
| `sign_public_key` | string | public Ed25519 key with which this device signs its lines, Base64 |
| `sign_public_key_proof` | string | proof of possession for `sign_public_key`: Ed25519 signature over `server_id` and pairing code, Base64 (see below) |
| `sign_public_keys_previous` | string[], optional | public parts of earlier, replaced signing keys of this device, each Base64; if the field is missing, it counts as an empty list |
| `predecessor_source` | string, optional | ID, for this server, of the computer this configuration folder comes from (see "Predecessor"); only if `features` lists the feature `predecessor` |
| `predecessor_answer` | string, optional | answer to the predecessor question: `same`, `new` or `later` (see "Predecessor"); only if `features` lists the feature `predecessor` |

**Computing `device_source`:** HMAC-SHA256; the key is the ID from the identity file `tokenlore-id` in the Claude configuration folder as text (32 hex characters, lower case), the message is the `server_id` from `GET /api/plugin/info` as text (64 hex characters, lower case); the result is sent as 64 hex characters, lower case. Without the ID it cannot be worked back, and every server gets a different value. If the server moves to another address with its database, `device_source` stays the same. The server does not store `device_source` raw, but per user as a hex HMAC-SHA256 keyed with a salt of that user's own that never leaves the server; so the same computer cannot be linked in the database across two accounts on the same server.

**The ID:** The plugin creates a new ID at random (128 bits) and does not derive it from the system ID, so two computers with the same system ID (one cloned from the other before installation) send different values of `device_source`.

**Signing key:** The plugin creates the key pair at the first pairing and keeps it at every later pairing, also after `disconnect`. It stores the public part right when it creates the key, because it cannot be derived from a lost private key.

A new one is created when pairing only if the private key is missing, or if the ID was just created and the plugin has no signing key on record for this data directory; a key found under the same name then is not taken over, because it can only come from another computer (for example the original of a cloned disk). The plugin remembers the public part of the replaced key and from then on sends it in `sign_public_keys_previous`, so that a new server can also check old lines.

The server stores `sign_public_key` on the new device key and each entry of `sign_public_keys_previous` on the device; keys this device already has are not stored twice.

- `sign_public_key` comes with proof of possession and always goes to the pairing device. If another device, of any user, has the key (as an earlier key or with proof), the server takes it away from there: the newest valid proof wins. From then on it accepts lines with this key only from the pairing device; the other device gets it back by pairing again. <!-- doku-ok: Fachbegriff früherer Signaturschlüssel -->
- Entries in `sign_public_keys_previous` come without proof. If one already belongs to another device, of any user, the server does not take it, pairs anyway and lists it in `sign_keys_refused`; it does not accept lines with this key from this device.

**Limit per device:** The server keeps at most 32 distinct signing keys per device (all ever reported together), also after merging; it checks every delivered line against all keys of the device.

- The limit rejects no key. The most recently reported `sign_public_key` (on the newest active device key) always stays; all others count as earlier keys, after merging also those on other active device keys. <!-- doku-ok: Fachbegriff früherer Signaturschlüssel -->
- If there are more than 32 after pairing or merging, the oldest drop out, measured by the pairing at which the server stored them (a `sign_public_key` on each device key it was on, so last at the latest of these pairings).
- Within the same pairing, a `sign_public_key` counts as newer than the entries of `sign_public_keys_previous`, and among those the last one sent as the newest (the plugin sends the oldest first).
- The server does not accept new lines with a dropped key from this device; stored lines stay.

**Proof of possession:** `sign_public_key_proof` shows that the device has the private part of `sign_public_key`; someone who only knows another device's public key therefore cannot report it as their own and lock out the real device. It is the Ed25519 signature (64 bytes, Base64 with `=`) over the bytes `tokenlore-pair-v2` + a line feed (byte `0x0A`) + the `server_id` from `GET /api/plugin/info` (64 hex characters, lower case) + a line feed + the pairing code `code`, as sent, made with the private part of `sign_public_key`.

The proof is valid only for this one server and only once: whoever reads it on one server cannot use it on any other.

The server remembers every accepted proof (signing key and code) and rejects a repeat with 400 and `path` `sign_public_key_proof`, even if it hands out the same code again later; the code stays valid in that case. The code alone is not enough for this, because there are only 10^6 codes and a redeemed one becomes free again. The same key pairs with a new code and a new proof as usual. It does not protect against pairing with a wrong server: if a server reports another server's `server_id`, the plugin signs the proof for that other server, and the wrong server can use it there with a code of its own. The real device then gets the key back by pairing again, because the newest valid proof wins.

The server checks it right after the format of `sign_public_key` and before redeeming the code; if it is missing or does not match, it answers 400 with `path` `sign_public_key_proof`, and the code stays valid.

PHP: `sodium_crypto_sign_verify_detached($proof, "tokenlore-pair-v2\n" . $server_id . "\n" . $code, $key)`. Example with the test key of the example line, the `server_id` `0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef` and the code `123456`: `POAMORdew63MOoD3kpQ0xtbrIjADFFCt53mdL1X+2vwbfJ9Lj8f0zFXlqy7NHy9PKXVUO4cXuzgOpMU/VHZyDA==`.

A computer stays one device with the same user: if the server already knows `device_source` on a device of this user, it pairs that device again (new device key, all old device keys revoked, a revocation of the device lifted, operating system and architecture taken over, data and known signing keys unchanged; `device_name` replaces the name only with `device_name_explicit: true`, otherwise the existing name stays, for example one set on the website); otherwise it creates a new device or asks about the predecessor (see "Predecessor"). A pairing code for an existing device pairs exactly that device again and adopts an ID it does not know yet.

**Predecessor:** A configuration folder that comes from another computer (copied, or restored from a backup) gets a new ID when pairing; the old one is stored as `predecessor` in the identity file `tokenlore-id`. The server cannot tell from this whether the computer is the old device (computer set up again) or a second one (folder copied to another computer). So it asks once, and the user decides; the server never decides on its own.

- **`predecessor_source`:** the same calculation as `device_source`, with the ID from `predecessor` as key: HMAC-SHA256 over the `server_id` as text, sent as 64 hex characters, lower case. The plugin sends the field only if `predecessor` is not empty and `features` in `GET /api/plugin/info` lists the feature `predecessor`; otherwise it is missing, and the server pairs as without a predecessor. The server does not store `predecessor_source`; it only compares it with the stored IDs of the user's devices.
- **When the server asks:** when all of these are true:
  1. The pairing code is not for a specific device.
  2. `device_source` is not known on any device of this user.
  3. `predecessor_source` is known on a device A of the same user. If the device with this ID was merged into another one, A is that other device, because the IDs move along when merging. If the device was deleted, the ID is unknown and the server does not ask. A revoked device A counts like any other.
  4. There is no entry (open or declined) for the pair of this computer and A.
  5. `predecessor_answer` is missing.

  If `predecessor_source` belongs to a device of another user, the server does not ask and never names the other device. Because after `new` and `later` the new device knows `device_source`, the server asks only once for the same folder.
- **The question:** answer 409 (field names see below). Before that, the server checks everything else as usual (400, 401, 426, repeated proof of possession); the question comes only if pairing would succeed without it. It changes nothing: the code stays valid, and the proof of possession does not count as used, so the plugin can pair again with the same code and the same proof plus `predecessor_answer`. The code does not last longer than usual because of this.
- **Answer `same`** (this computer is A): the server pairs A again, just as with a pairing code for A: new device key for A, all older device keys of A revoked with reason `repaired`, a revocation of A lifted, operating system and architecture taken over, name as when pairing again (replaced only with `device_name_explicit: true`), data stays. `device_source` is added to A as another ID; the old one stays. Signing keys as with every pairing. Answer 200 with the number of A and `repaired: true`. Another running computer with the old key stops delivering afterwards (message "This device was paired again elsewhere …") until it is paired again.
- **Answer `new`** (another computer): the server creates a new device B as usual and records the pair B, A as declined. After that it never asks again for this pair, neither when pairing nor on the website, and does not suggest merging the two either, even with identical days. Answer 200 as when a device is created, `repaired: false`.
- **Answer `later`** (decide later): the server creates B as with `new` and records the pair as open. The server's website then shows the question in the device list; "Yes" there merges B into A and revokes the device keys A had before with reason `repaired`, "No" records the pair as declined. Answer 200 as with `new`.
- **Answer without a question:** if the plugin sends `predecessor_answer` although no question is pending (no or unknown `predecessor_source`, the pair already has an entry, `device_source` already known, code for a specific device), the server ignores the answer and pairs as without it. An invalid value is still an error 400.

Answer 409 for a question, JSON:

```json
{"error":"predecessor_question","predecessor":{"device_id":7,"name":"Laptop","last_seen_at":"2026-11-12T08:15:00Z","os":"linux","arch":"amd64","recent":true,"sign_key_match":false},"recommended":"new"}
```

- `error` (string): always `predecessor_question`; this is how the plugin recognises the question
- `predecessor` (object): details about device A
  - `device_id` (int): number of A
  - `name` (string): device name of A
  - `last_seen_at` (string or `null`): time of A's last delivery, UTC, like `ts` (milliseconds only if not 0); `null` if A never delivered
  - `os` (string), `arch` (string): operating system and architecture of A, values as when pairing
  - `recent` (bool): `true` if A's last delivery was less than 24 hours ago (server clock); then A is probably in use
  - `sign_key_match` (bool): `true` if `sign_public_key` or an entry of `sign_public_keys_previous` is a signing key of A
- `recommended` (string): `new` if `recent` is true, otherwise `same`. A different operating system or architecture does not change the recommendation, because a reinstall can change both.

The server provides only details and recommendation. The question text, warning and the consequences of each answer are worded by the plugin; it asks the user and then pairs again with the same code and `predecessor_answer`. Without an answer it does not pair.

Answer 200, JSON:

- `device_id` (int): number of the device
- `device_key` (string): device key for delivering
- `ca_fingerprint` (string): fingerprint of the root CA, empty when no certificate is stored
- `repaired` (bool): `true` if an existing device was paired again, otherwise `false`
- `sign_keys_refused` (list of strings): reported signing keys (Base64, as sent) that were not taken because they belong to another device (see "Signing key"); empty if none. The plugin then shows a warning (if it is the current key) or a note (if it is an earlier one). It remembers earlier keys from this list in `state.json` as `sign_keys_refused`, until the next pairing, and does not send archive lines signed with them (see "Delivering from the archive"). <!-- doku-ok: Fachbegriff aktueller/früherer Signaturschlüssel -->

The plugin stores `server_id` with the connection.

Errors:

- 400: a field is missing, has the wrong type (`device_name_explicit` not a boolean, `sign_public_keys_previous` not a list of strings, otherwise not a string) or breaks a validation rule; a missing or wrong proof of possession with `path` `sign_public_key_proof`, and the code then stays valid; an invalid `predecessor_source` or `predecessor_answer` with the field as `path`
- 401: pairing code unknown, expired or already redeemed
- 409 `{"error":"source_taken"}`: the code is for an existing device, but `device_source` belongs to another device of the same user; nothing is changed
- 409 `{"error":"predecessor_question",…}`: question about the predecessor (see "Predecessor"); nothing is changed, the code stays valid
- 426 `{"error":"plugin_outdated","min_plugin_version":"x.y.z"}`: `plugin_version` is older than the minimum version; the code stays valid
- 503 with `reason` `old_database`: the server's database is too old (see "Old database")

## Delivery

**When:** The plugin delivers at every session start, after `connect`, with `sync`, and at session end (hook `SessionEnd`), there only if the last sync attempt was at least 5 minutes ago. If the session-end hook syncs itself, the last request of the ended session comes along right away. Otherwise the other requests of the session come with the next sync, and its last request with the first sync that runs at least 5 minutes after the last line of its session file; there is no deferred sync. No request is lost, and none counts twice, not even if the session is continued later.

`POST /api/plugin/ingest` with a batch and the device key as `Authorization: Bearer <key>`. If the key is not valid, the server answers with 401 and gives the reason:

`{"error":"unauthorized","reason":"repaired"|"revoked"|"unknown"}`

- `repaired`: the key is revoked because the device was paired again elsewhere.
- `revoked`: the device or the key was revoked in the device view, or the user is blocked on the server.
- `unknown`: the server does not know the key.

Other errors (see Server validation rules): 426 `plugin_outdated`; 503 with `reason` `old_database` (see "Old database"); 400 `{"error":"<fixed message>","path":"<path>"}`, for example with path `requests[3].s` for an invalid signature. A message or path never contains values from the batch.

Error answers that the website can also receive (for example 413, 415 and 429 from the checks every route shares, or the 503 for an old database) carry an additional field `code`: a fixed snake_case name the website translates. The plugin ignores `code` and shows `error`, which is always English.

If a signature matches no signing key of the device, the 400 also carries `"reason":"sign_key_unknown"`. Usually another device has taken over the key when pairing, because the newest proof of possession wins (see Pairing). The plugin then evaluates the path (`requests[i].s` or `legacy_days[i].s` in the rejected batch) and checks which of its own keys this line is signed with:

- With an earlier key: the plugin adds it to `sign_keys_refused`, sets its lines aside (see "Delivering from the archive") and delivers the rest again in the same sync. The batch was rejected as a whole, so nothing counts twice. Pairing again alone does not help as long as the other device holds the key. If the user merges both devices, the key belongs to the remaining device; the next pairing empties `sign_keys_refused` and deletes `geliefert.json`, and then the lines go out. <!-- doku-ok: Fachbegriff früherer Signaturschlüssel -->
- With the current key, or the line cannot be matched: instead of the server's message, the plugin shows its own text with the steps to pair again, on `sync`, in `status` and at session start, and delivers nothing until it is paired again. Pairing again gets the key back. <!-- doku-ok: Fachbegriff aktueller Signaturschlüssel -->

Answer 200, JSON, all fields always present:

- `requests`, `legacy_days`, `sessions`, `accounts` (int): number of entries in the batch, as delivered (including skipped and duplicate ones)
- `known_requests` (int): requests in this batch that this user had already delivered and that the server therefore left unchanged
- `flagged_sessions` (list of strings): sessions of the batch that are flagged for an unusually high number of requests, no matter through which delivery, without sessions of another user, sorted; the delivery still counts
- `elsewhere_requests` (int): number of distinct requests (each `message_id`/`request_id` once) in this batch that already belong to another user or lie in that user's session and were therefore not counted; 0 if none
- `legacy_rejected_days` (list of strings `YYYY-MM-DD`): rejected history days of this batch, sorted

The answer never names the other user, their device or their numbers. That something is skipped or rejected reveals only that exactly this request or exactly these values already exist elsewhere on the server. If a delivery is split across several batches, the numbers apply per batch. The website shows the skipped requests and rejected days as a note on the delivering device; each request and each day counts there once per device, even if the plugin sends them again.

## Plugin archive

The archive is the only source of every delivery. It is in the plugin's data folder under `archiv/rechner-<id>/`, where `<id>` is the ID from `tokenlore-id`; the plugin delivers only from the folder of its own ID. Folders 0700, files 0600.

| File | Contents |
|---|---|
| `YYYY-MM.jsonl` | one envelope per line with a request or an API error; month by UTC of `ts`; only appended to |
| `YYYY-MM.jsonl.gz` | a finished month, packed with gzip, unchangeable afterwards |
| `YYYY-MM.jsonl.gz.sig` | signature of the packed file: Base64 of the Ed25519 signature over `tokenlore-archiv-monat-v1` + `0x0A` + the bytes of the `.gz` file, one line |
| `YYYY-MM.nachtrag.jsonl` | envelopes of requests and API errors that were only finished after their month was packed; never packed |
| `vorgeschichte.jsonl` | one envelope per line with a history day; taken in once |
| `konten.jsonl` | one line per account `{"account_id":"…","email":"…"}` with the full address; `email` is missing as long as the address is unknown (it is known only for accounts on the device: the desktop app's from `CLAUDE_CODE_USER_EMAIL` and the one from `.claude.json`); not signed, leaves the device only according to the email level |
| `sitzungen.jsonl` | one line per entry `{"session_id":"…","account_id":"…","at":"…"}`: the session's account at session start (desktop app, otherwise `.claude.json`); at most one entry per session (a continued session writes no new one); append-only, not signed, never leaves the device; entries older than 90 days are dropped, at most 10,000 stay (the newest), pruned when writing and during sync, so also without pairing |
| `geliefert.json` | marker "delivered", not signed: `zeilen` per archive file (name without `.gz`, for example `2026-10.jsonl`) the number of lines done from the start, counted in the unpacked content; `abgewiesene_tage` (history days rejected by the server), `beschaedigt` (number of lines set aside), `fremder_schluessel` (number of lines with an earlier signing key that the server assigns to another device), `konten_summe` (SHA-256 of the account list delivered last) | <!-- doku-ok: Fachbegriff früherer Signaturschlüssel -->

A line in the archive is never changed. An interrupted write leaves at most a half last line; the plugin cuts it off at the next run and writes the line again.

**Delivering from the archive:** Delivery happens in this order: `vorgeschichte.jsonl`, then per month in ascending order the month file (or the `.gz`) and the late file (`nachtrag`); from each file the lines from the number in `geliefert.json` on.
Before sending, the plugin checks every envelope itself, the way the server does: signature against the current or an earlier public signing key, content line with exactly the allowed keys within their limits. A line that fails is not sent, counts as done and is counted in `beschaedigt`; `status` shows the number. <!-- doku-ok: Fachbegriff aktueller/früherer Signaturschlüssel -->
Likewise, a line whose signature only matches an earlier key from `sign_keys_refused` in `state.json` is not sent: it counts as done and is counted in `fremder_schluessel`, but stays unchanged in the archive; `sync`, `status` and `connect` show the number with the note that these older lines are not sent to the server, and the way out (merge the devices, then pair again). <!-- doku-ok: Fachbegriff aktueller/früherer Signaturschlüssel -->
If the server does not list the feature `request_details`, the plugin delivers in order only up to the first line that needs it (an error line or a request with one of the fields from "Server ID") and stops there; `geliefert.json` moves forward only up to that point. `sync`, `status` and session start give the reason with the way out, updating the server; after the update the rest goes with the next sync. The plugin writes these fields and error lines into the archive regardless of the server, and no archive line is changed for this.
After each accepted batch, `geliefert.json` moves forward to the first undelivered line of each file; if a batch fails, the rest goes in the next sync. Pairing again deletes only `geliefert.json`: then the whole archive goes once more, each line once, and the server does not count what it already stored twice (`known_requests`). The same happens if `geliefert.json` cannot be read.
The account list goes with the first batch of every delivery; if it changes (new account, different email level), it is sent even without new lines.
