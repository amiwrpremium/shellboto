# Telegram command reference

Every slash command the bot accepts.

A message is a command only when its **first word** is exactly
`/name` or, in a group chat, `/name@<your_bot_username>`. Anything
else — `echo /kill`, `/killall`, `/usr/bin/env`, or a command
addressed to another bot — is run as shell text. Command names use
only `[a-z0-9_]` (Telegram's rule), hence `/audit_out` and
`/audit_verify`.

| Command | Role | Args | Effect | Rate-limit exempt |
|---------|:----:|------|--------|:-----------------:|
| `/start` | any | — | Register metadata, reply greeting | no |
| `/help` | any | — | List commands for caller's role | no |
| `<plain text>` | user+ | the command | Runs as shell command in the caller's pty | no (danger-matched first) |
| `/status` | user+ | — | idle/running + timestamps | no |
| `/cancel` | user+ | — | SIGINT to foreground process group | **yes** |
| `/kill` | user+ | — | SIGKILL to foreground process group | **yes** |
| `/reset` | user+ | — | Close + respawn the caller's pty | no |
| `/get <path>` | admin+ | filesystem path | Download file from VPS | no |
| `/auditme` | user+ | — | Caller's own last 10 audit events | no |
| file attachment | user+ | (caption = dest path) | Upload file to VPS | no |
| `/users` | admin+ | — | Open inline users browser | no |
| `/adduser <id>` | admin+ | target Telegram ID | Wizard: validate + name + confirm | no |
| `/adduser <id> admin` | superadmin | target + role | Same wizard, promote to admin at end | no |
| `/deluser <id>` | admin+* | target | Confirm → soft-delete | no |
| `/audit [N]` | admin+ | optional count (default 20) | Recent audit events, all users | no |
| `/audit_out <event_id>` | admin+ | audit row id | Fetch + send captured output | no |
| `/audit_verify` | admin+ | — | Walk hash chain, reply ✅/❌ | no |
| `/promote` | admin+ | — | Pick a `role=user` to promote to admin | no |
| `/demote` | admin+\*\* | — | Pick an admin to demote to user | no |

\*Admin can `/deluser` only `role=user` targets. Superadmin can
delete any non-superadmin.

\*\*Admin sees only admins they promoted; superadmin sees every admin.

## Inline-keyboard callbacks

Callback data is `<namespace>:<action>[:<id or token>]`, built in
`internal/telegram/namespaces` (see also
[../telegram/callbacks-and-flows.md](../telegram/callbacks-and-flows.md)):

| Data | Purpose |
|------|---------|
| `j:c` | /cancel-equivalent button on running message |
| `j:k` | /kill-equivalent button |
| `dc:y:<token>` | Run the danger-matched command |
| `dc:n:<token>` | Cancel it |
| `au:y:<token>` | Confirm the /adduser summary |
| `au:n:<token>` | Cancel the /adduser wizard |
| `pr:s:<id>` / `dm:s:<id>` | Pick a promote / demote target |
| `pr:y:<id>` / `dm:y:<id>` | Confirm promote / demote |
| `pr:n` / `dm:n` | Cancel promote / demote |
| `pr:l` / `dm:l` | Back to the candidate list |
| `us:l` | Users browser list |
| `us:p:<id>` | User profile |
| `us:a:<id>` / `us:c:<id>` / `us:o:<id>` | Profile's audit / commands / output views |
| `us:r:<id>` → `us:rY:<id>` | Remove user → confirm |
| `us:i:<id>` → `us:iY:<id>` | Reinstate user → confirm |

The danger and /adduser cards carry the token on **both** buttons, so
a No on a stale card can't cancel a newer pending command or wizard.

## Audit kinds fired per command

See [audit-kinds.md](audit-kinds.md) for the full map.
