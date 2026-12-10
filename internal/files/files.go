package files

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const maxDownloadBytes int64 = 50 * 1024 * 1024 // Telegram sendDocument cap via bot API

// Send reads path and uploads it to the chat as a document. Returns the
// byte size that was sent on success.
func Send(ctx context.Context, b *bot.Bot, chatID int64, path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	if info.IsDir() {
		return 0, fmt.Errorf("%s is a directory", path)
	}
	if info.Size() > maxDownloadBytes {
		return 0, fmt.Errorf("file is %d bytes, exceeds Telegram 50MB bot limit", info.Size())
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	if _, err := b.SendDocument(ctx, &bot.SendDocumentParams{
		ChatID: chatID,
		Document: &models.InputFileUpload{
			Filename: filepath.Base(path),
			Data:     f,
		},
	}); err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// SendBytes uploads an in-memory byte slice as a document.
func SendBytes(ctx context.Context, b *bot.Bot, chatID int64, filename string, data []byte, caption string) error {
	_, err := b.SendDocument(ctx, &bot.SendDocumentParams{
		ChatID: chatID,
		Document: &models.InputFileUpload{
			Filename: filename,
			Data:     bytes.NewReader(data),
		},
		Caption: caption,
	})
	return err
}

// Receive downloads a Telegram document to `<cwd>/<filename>` (or under a
// relative subpath if the message caption gives one). The final destination
// MUST resolve inside cwd — captions with absolute paths or `..` escapes
// are rejected.
//
// `as` selects whose privileges the write runs with:
//   - nil: the bot process itself (root in production). Only for root
//     shells, whose owner could write anywhere anyway.
//   - non-nil: a helper process running with exactly these credentials
//     creates directories and writes the file, so the kernel applies the
//     shell user's permissions. Pass the credentials of the shell whose
//     cwd was used. Without this a user-role shell could `cd /etc` and
//     upload `passwd` or `ld.so.preload` through the root bot.
func Receive(ctx context.Context, b *bot.Bot, doc *models.Document, caption string, cwd string, as *syscall.Credential) (string, int64, error) {
	if doc == nil {
		return "", 0, errors.New("no document")
	}
	dest, err := resolveDest(cwd, caption, sanitizeFilename(doc.FileName))
	if err != nil {
		return "", 0, err
	}
	// resolveDest's containment check is string-level and doesn't
	// catch escapes via INTERMEDIATE symlinks (e.g. cwd/escape → /etc).
	// Re-verify on the filesystem that dest's parent still lives under
	// the real cwd after symlink resolution. For root writes a narrow
	// TOCTOU race with an attacker planting a symlink between this check
	// and the MkdirAll / OpenFile below remains — closing it would
	// require openat2 with RESOLVE_BENEATH (Linux 5.6+). For writes
	// with `as` set the race buys nothing: the kernel checks the shell
	// user's own permissions on whatever path is finally opened.
	if err := verifyNoSymlinkEscape(cwd, dest); err != nil {
		return "", 0, err
	}

	file, err := b.GetFile(ctx, &bot.GetFileParams{FileID: doc.FileID})
	if err != nil {
		return "", 0, err
	}
	link := b.FileDownloadLink(file)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return "", 0, scrubURLError(err, link)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", 0, scrubURLError(err, link)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("download status %s", resp.Status)
	}
	// Defense-in-depth — Telegram's bot API caps uploads at
	// 50 MB, but a misconfigured self-hosted bot API server (or a
	// future protocol change) could serve larger. Writers copy at most
	// cap+1 bytes; if the `+1` byte arrives, the body exceeded our cap
	// and the partial file is removed rather than quietly filling disk.
	var n int64
	if as == nil {
		n, err = writeSelf(dest, resp.Body, maxDownloadBytes)
	} else {
		n, err = writeAs(ctx, as, dest, resp.Body, maxDownloadBytes)
	}
	if err != nil {
		return "", 0, scrubURLError(err, link)
	}
	return dest, n, nil
}

// scrubURLError strips the download URL from err. Telegram file links
// embed the bot token (`/file/bot<TOKEN>/...`) and *url.Error quotes the
// full URL in Error(), which would otherwise reach the user's chat reply
// and the audit log.
func scrubURLError(err error, link string) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = fmt.Errorf("download failed: %w", ue.Err)
	}
	if link != "" && strings.Contains(err.Error(), link) {
		return errors.New(strings.ReplaceAll(err.Error(), link, "[file-url]"))
	}
	return err
}

// writeSelf writes src to dest with the bot's own privileges.
// O_NOFOLLOW: if `dest` already exists and is a symlink, open fails.
// Prevents the "pre-create a symlink, then upload to overwrite its
// target" trick. Intermediate-component symlinks are covered by
// verifyNoSymlinkEscape, modulo the race noted in Receive.
func writeSelf(dest string, src io.Reader, limit int64) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return 0, err
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		return 0, fmt.Errorf("open dest: %w", err)
	}
	n, err := io.Copy(out, io.LimitReader(src, limit+1))
	if err != nil {
		_ = out.Close()
		_ = os.Remove(dest)
		return 0, err
	}
	if n > limit {
		_ = out.Close()
		_ = os.Remove(dest)
		return 0, fmt.Errorf("upload exceeds %d-byte cap", limit)
	}
	// Check Close() on writable files so a flush / fsync failure surfaces
	// as an error rather than silent data loss.
	if err := out.Close(); err != nil {
		_ = os.Remove(dest)
		return 0, fmt.Errorf("close dest: %w", err)
	}
	return n, nil
}

// writeAsScript runs as the shell user. $1 is the absolute destination.
// umask 022 gives the same 0755 dirs / 0644 files as writeSelf.
const writeAsScript = `umask 022; d=${1%/*}; mkdir -p -- "${d:-/}" && exec cat > "$1"`

// writeAs streams src into dest through a helper process running with
// `as`, so directory creation, create/truncate and the write itself are
// all permission-checked by the kernel against the shell user — not
// against the root bot. Cleanup of a partial file runs as the same user
// for the same reason: a root unlink could be redirected by a symlink
// the user swaps in.
func writeAs(ctx context.Context, as *syscall.Credential, dest string, src io.Reader, limit int64) (int64, error) {
	var stderr bytes.Buffer
	cmd := helperCmd(ctx, as, writeAsScript, dest)
	cmd.Stderr = &limitedWriter{w: &stderr, n: 4096}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("start upload helper: %w", err)
	}
	n, copyErr := io.Copy(stdin, io.LimitReader(src, limit+1))
	_ = stdin.Close()
	if waitErr := cmd.Wait(); waitErr != nil {
		// The helper's own diagnostic (e.g. "Permission denied") beats
		// the EPIPE that io.Copy saw once it exited.
		if msg := lastLine(stderr.String()); msg != "" {
			return 0, errors.New(msg)
		}
		return 0, fmt.Errorf("upload helper: %w", waitErr)
	}
	if copyErr != nil {
		removeAs(as, dest)
		return 0, copyErr
	}
	if n > limit {
		removeAs(as, dest)
		return 0, fmt.Errorf("upload exceeds %d-byte cap", limit)
	}
	return n, nil
}

// removeAs best-effort deletes dest as `as`.
func removeAs(as *syscall.Credential, dest string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = helperCmd(ctx, as, `rm -f -- "$1"`, dest).Run()
}

// helperCmd builds `bash -c script` running with `as`. The environment
// is fixed and minimal: nothing from the bot's env (SHELLBOTO_* secrets,
// BASH_ENV) reaches the helper. Paths are passed as positional
// arguments, never interpolated into the script.
func helperCmd(ctx context.Context, as *syscall.Credential, script string, args ...string) *exec.Cmd {
	argv := append([]string{"--noprofile", "--norc", "-c", script, "shellboto-upload"}, args...)
	cmd := exec.CommandContext(ctx, "bash", argv...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LC_ALL=C"}
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: as}
	return cmd
}

// lastLine returns the last non-empty line of s, trimmed and capped so a
// chatty helper can't flood the user's reply.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	line := strings.TrimSpace(lines[len(lines)-1])
	if len(line) > 300 {
		line = line[:300]
	}
	return line
}

// limitedWriter keeps the first n bytes written to it and silently
// discards the rest (so the helper never blocks on a full stderr).
type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		_, _ = l.w.Write(p[:k])
		l.n -= k
	}
	return len(p), nil
}

// resolveDest computes the final write path for an upload, enforcing the
// "must stay inside cwd" invariant. Returns an error describing why a
// caption was rejected; the caller surfaces that to the user.
func resolveDest(cwd, caption, filename string) (string, error) {
	cleanCwd, err := filepath.Abs(filepath.Clean(cwd))
	if err != nil {
		return "", fmt.Errorf("cwd: %w", err)
	}

	caption = strings.TrimSpace(caption)
	if caption == "" {
		return filepath.Join(cleanCwd, filename), nil
	}

	if filepath.IsAbs(caption) {
		return "", errors.New("absolute caption paths not allowed — cd into the directory first, or use a relative path")
	}

	resolved := filepath.Clean(filepath.Join(cleanCwd, caption))

	// If the caption has a trailing slash OR names an existing directory,
	// place the upload inside it with its original filename. Otherwise
	// treat the caption as the full destination path.
	if strings.HasSuffix(caption, "/") {
		resolved = filepath.Join(resolved, filename)
	} else if st, err := os.Lstat(resolved); err == nil && st.IsDir() {
		resolved = filepath.Join(resolved, filename)
	}

	// Containment: the cleaned destination must be strictly inside cwd.
	rel, err := filepath.Rel(cleanCwd, resolved)
	if err != nil {
		return "", fmt.Errorf("caption path: %w", err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("caption path %q would escape shell cwd", caption)
	}

	return resolved, nil
}

// verifyNoSymlinkEscape re-asserts that `dest` is contained under `cwd`
// after resolving symlinks on the filesystem. resolveDest only does a
// string-level path-cleanup check, which trusts that no component of
// cwd/... is a symlink pointing elsewhere. This function closes the
// "user pre-planted a symlink in their cwd" escape by walking up from
// dest's parent dir to the deepest existing ancestor, resolving it via
// filepath.EvalSymlinks, and comparing against the resolved cwd.
//
// Non-existent deeper components (e.g. caption creates a new subdir)
// are tolerated: MkdirAll will create them under the already-verified
// real ancestor, and newly-created directories are not symlinks.
func verifyNoSymlinkEscape(cwd, dest string) error {
	realCwd, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return fmt.Errorf("resolve cwd: %w", err)
	}
	dir := filepath.Dir(dest)
	for {
		if _, err := os.Lstat(dir); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return fmt.Errorf("no existing ancestor for %q", dest)
		}
		dir = parent
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("resolve dest parent: %w", err)
	}
	rel, err := filepath.Rel(realCwd, realDir)
	if err != nil {
		return fmt.Errorf("relpath: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return fmt.Errorf("caption path %q escapes shell cwd via symlink", dest)
	}
	return nil
}

func sanitizeFilename(name string) string {
	if name == "" {
		return "upload.bin"
	}
	// strip path separators; Telegram shouldn't send them but be safe.
	name = filepath.Base(name)
	if name == "." || name == ".." || name == "/" {
		return "upload.bin"
	}
	return name
}
