# File transfer

Two directions: `/get <path>` downloads a file from the VPS to the
user's Telegram chat, and a file attachment uploads a file from
Telegram to the VPS.

Source: [`internal/files/files.go`](../../internal/files/files.go).

## Upload (Telegram → VPS)

### How a user sends a file

Tap the paperclip → **File** (not Photo; Telegram re-encodes
photos). Optional caption: destination path on the VPS.

- **No caption** → file lands in the user's shell cwd as
  `<original-filename>`.
- **Caption is a relative path** → relative to the user's shell
  cwd (missing parent dirs are created, mode 0755). A trailing `/`
  or an existing directory keeps the original filename.
- **Caption is an absolute path** → rejected; `cd` there first.

### Who writes the file

The write runs with the credentials of the shell whose cwd was
used:

- **Root shells** (admin+, or role=user when `user_shell_user` is
  unset): the bot writes in-process, opening the final component
  with `O_NOFOLLOW`.
- **Non-root shells** (role=user with `user_shell_user` set): a
  helper process running as `user_shell_user` creates directories
  and writes the file. The kernel therefore applies that user's
  permissions — a user who `cd /etc` and uploads `passwd` gets
  "Permission denied", exactly as if they had written it from their
  shell. Partial files (cap exceeded, broken download) are removed
  by the same unprivileged helper.

### Path hardening

On top of that, before writing:

1. **Destination must stay inside the shell cwd.** Captions with
   `..` escapes are rejected regardless of role.
2. **No escape through intermediate symlinks.** The deepest
   existing ancestor of the destination is resolved with
   `EvalSymlinks` and must still be under the resolved cwd.

### File perms

- owner: whoever wrote it — root for root shells,
  `user_shell_user` for non-root shells.
- mode: `0644` (dirs `0755`).

### Size limits

- Telegram's Bot API hard cap: 50 MB. Larger uploads are rejected
  by Telegram itself; the bot just sees a failed getFile call.
- No separate shellboto-side cap.

### Audit

`kind=file_upload`. Detail includes destination path + byte count.

## Download (VPS → Telegram)

### Usage

```
/get /var/log/nginx/access.log
```

Reads the file, uploads via `sendDocument`. Message includes a
caption with the path + size.

### Path checks (read-side)

Same hardening as uploads:

- No `..`.
- `role=user` limited to paths inside
  `user_shell_home/<telegram_id>/`.
- Reads are not via symlink — refuses to follow.

### Size limits

Bot API cap: 50 MB per document. Files larger than 50 MB fail
with a clear error reply. shellboto does not attempt multi-part
upload.

For logs larger than 50 MB:

```
tail -c 50000000 /var/log/nginx/access.log > /tmp/slice.log
/get /tmp/slice.log
```

Or:

```
gzip -c /var/log/nginx/access.log > /tmp/access.log.gz
/get /tmp/access.log.gz
```

(Both run from the caller's shell; `/get` happens afterwards.)

### Binary files

Arbitrary bytes. Telegram uploads as `application/octet-stream`;
the user downloads and keeps it. Telegram may preview known
formats (images, PDFs) in-chat; unknown formats download-only.

### Audit

`kind=file_download`. Detail includes source path + byte count.

## Why `/get` and not a shell redirect

You could `cat file` in the shell and get it streamed into
Telegram messages. That works but:

- Binary files get HTML-escaped and mangled.
- Telegram caps each message at 4096 chars.
- No convenient re-download on the user's side.

`/get` sends the raw bytes as a file attachment — binary-safe,
downloadable, obvious name.

## Why uploads via caption, not `/upload`

Telegram's Bot API delivers file attachments with an optional
caption field. We repurpose that field as "destination path" so
uploading is a one-step gesture (paperclip → File → caption path →
Send) instead of a multi-step wizard.

If you forget the caption, the file lands in the shell cwd with
its original name. You can always `mv` it afterwards.

## Not supported

- **Streaming downloads.** File must fit entirely in memory
  during the upload to Bot API. For very large files, use
  `scp` / `rsync` from outside the bot.
- **Recursive directory transfer.** `/get /some/dir` fails (it's
  not a regular file). Tar it up first:
  ```
  tar czf /tmp/dir.tar.gz -C /some/parent dir
  /get /tmp/dir.tar.gz
  ```
- **Pre-signed URL / time-limited links.** Telegram hosts the file
  at a URL for ~1 hour after upload; shellboto doesn't track or
  manage that link.

## Security notes

- **Uploads are written as the shell user.** A role=user upload
  can only create or overwrite files that `user_shell_user` could
  write from its own shell.
- **Download errors never carry the bot token.** The Bot API file
  URL embeds it (`/file/bot<TOKEN>/…`); it is stripped before the
  error reaches the chat reply or the audit row.
- **`/get` on `/etc/shadow` for admin** — works. The root shell
  has read access; the bot doesn't add extra gates. If this is
  wrong for your ops posture, run role=user shells and use
  uploads from a user who can't read shadow anyway.

## Read next

- [../shell/user-shells.md](../shell/user-shells.md) — per-user
  home-dir setup (relevant for `role=user` upload path
  resolution).
- [../security/secret-redaction.md](../security/secret-redaction.md)
  — uploads are NOT redacted (unlike shell output). Don't upload
  a raw `.env` into the bot unless you mean to.
