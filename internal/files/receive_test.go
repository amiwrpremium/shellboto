package files

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// testToken has the shape of a real bot token so redaction patterns
// that key on the format are exercised too.
const testToken = "123456789:AAH4testtokenTESTTOKENtesttoken12345"

// fakeTelegram serves getFile plus the file-download endpoint. The
// download handler is pluggable so tests can return content or break
// the connection mid-request.
func fakeTelegram(t *testing.T, download http.HandlerFunc) *bot.Bot {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/bot"+testToken+"/getFile", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"file_id":"fid","file_unique_id":"u","file_path":"documents/file_1.bin"}}`))
	})
	mux.HandleFunc("/file/bot"+testToken+"/documents/file_1.bin", download)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	b, err := bot.New(testToken, bot.WithServerURL(srv.URL), bot.WithSkipGetMe())
	if err != nil {
		t.Fatalf("bot.New: %v", err)
	}
	return b
}

func serveBytes(data []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(data) }
}

// TestReceiveDownloadErrorDoesNotLeakToken: the file-download URL is
// `/file/bot<TOKEN>/...`, and *url.Error quotes the full URL. The
// error text ends up in the user's Telegram reply and the audit row,
// so it must never contain the token.
func TestReceiveDownloadErrorDoesNotLeakToken(t *testing.T) {
	b := fakeTelegram(t, func(w http.ResponseWriter, _ *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Fatalf("no hijacker")
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			t.Fatalf("hijack: %v", err)
		}
		_ = conn.Close() // client sees EOF → *url.Error
	})
	cwd := t.TempDir()
	_, _, err := Receive(context.Background(), b, &models.Document{FileID: "fid", FileName: "a.bin"}, "", cwd, nil)
	if err == nil {
		t.Fatalf("expected a download error")
	}
	if strings.Contains(err.Error(), testToken) || strings.Contains(err.Error(), "AAH4testtoken") {
		t.Fatalf("download error leaks bot token: %q", err.Error())
	}
}

// TestReceiveAsRootWritesFile covers the in-process path used for
// root (admin) shells.
func TestReceiveAsRootWritesFile(t *testing.T) {
	b := fakeTelegram(t, serveBytes([]byte("hello")))
	cwd := t.TempDir()
	dest, n, err := Receive(context.Background(), b, &models.Document{FileID: "fid", FileName: "a.txt"}, "sub/dir/", cwd, nil)
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if n != 5 || dest != filepath.Join(cwd, "sub", "dir", "a.txt") {
		t.Fatalf("got dest=%q n=%d", dest, n)
	}
	if got, _ := os.ReadFile(dest); string(got) != "hello" {
		t.Fatalf("content = %q", got)
	}
}

// ownCreds is a credential set equal to the test process's own ids:
// setuid/setgid to yourself needs no privilege, and NoSetGroups skips
// setgroups(2), which would. Exercises the helper-process path anywhere.
func ownCreds() *syscall.Credential {
	return &syscall.Credential{Uid: uint32(os.Getuid()), Gid: uint32(os.Getgid()), NoSetGroups: true}
}

func TestReceiveWithCredsWritesFile(t *testing.T) {
	requireBash(t)
	b := fakeTelegram(t, serveBytes([]byte("hello")))
	cwd := t.TempDir()
	existing := filepath.Join(cwd, "sub", "a.txt")
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("old content that is longer"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Overwrite an existing file the user owns.
	dest, n, err := Receive(context.Background(), b, &models.Document{FileID: "fid", FileName: "a.txt"}, "sub/", cwd, ownCreds())
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if dest != existing || n != 5 {
		t.Fatalf("got dest=%q n=%d", dest, n)
	}
	if got, _ := os.ReadFile(dest); string(got) != "hello" {
		t.Fatalf("content = %q (not truncated?)", got)
	}

	// Caption creates missing directories.
	dest, _, err = Receive(context.Background(), b, &models.Document{FileID: "fid", FileName: "b.txt"}, "new/deeper/", cwd, ownCreds())
	if err != nil {
		t.Fatalf("Receive into new dirs: %v", err)
	}
	if got, _ := os.ReadFile(dest); string(got) != "hello" {
		t.Fatalf("content = %q", got)
	}
	st, err := os.Stat(filepath.Join(cwd, "new"))
	if err != nil {
		t.Fatalf("stat created dir: %v", err)
	}
	if st.Mode().Perm() != 0o755 {
		t.Fatalf("created dir mode = %v, want 0755", st.Mode().Perm())
	}
}

// TestReceiveWithCredsReportsPermissionError: the helper's diagnostic
// (not a bare EPIPE / exit status) reaches the caller.
func TestReceiveWithCredsReportsPermissionError(t *testing.T) {
	requireBash(t)
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	b := fakeTelegram(t, serveBytes([]byte("hello")))
	cwd := t.TempDir()
	if err := os.Chmod(cwd, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(cwd, 0o755) })
	_, _, err := Receive(context.Background(), b, &models.Document{FileID: "fid", FileName: "a.txt"}, "", cwd, ownCreds())
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "permission denied") {
		t.Fatalf("err = %v, want permission denied", err)
	}
	if _, statErr := os.Stat(filepath.Join(cwd, "a.txt")); statErr == nil {
		t.Fatalf("file was created despite read-only dir")
	}
}

func TestWritersEnforceSizeCap(t *testing.T) {
	requireBash(t)
	for name, write := range map[string]func(dest string) (int64, error){
		"self": func(dest string) (int64, error) { return writeSelf(dest, strings.NewReader("123456"), 5) },
		"as": func(dest string) (int64, error) {
			return writeAs(context.Background(), ownCreds(), dest, strings.NewReader("123456"), 5)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "big.bin")
			if _, err := write(dest); err == nil || !strings.Contains(err.Error(), "cap") {
				t.Fatalf("err = %v, want cap error", err)
			}
			if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Fatalf("partial file left behind (stat err %v)", err)
			}
		})
	}
}

// TestReceiveWithUnprivilegedCredsCannotTouchRootFiles is the
// regression test for user-role uploads being written by the root bot:
// a user-role shell could `cd /etc` and upload `passwd`. With the
// shell user's credentials the kernel refuses; in a directory that user
// owns, the upload works and the file is theirs. Needs root.
func TestReceiveWithUnprivilegedCredsCannotTouchRootFiles(t *testing.T) {
	requireBash(t)
	if os.Geteuid() != 0 {
		t.Skip("needs root to switch to an unprivileged uid")
	}
	const nobody = 65534
	creds := &syscall.Credential{Uid: nobody, Gid: nobody, Groups: []uint32{nobody}}
	b := fakeTelegram(t, serveBytes([]byte("pwned")))

	cwd := t.TempDir() // root-owned, like /etc
	for _, d := range []string{filepath.Dir(cwd), cwd} {
		if err := os.Chmod(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	victim := filepath.Join(cwd, "passwd")
	orig := []byte("root:x:0:0::/root:/bin/bash\n")
	if err := os.WriteFile(victim, orig, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, _, err := Receive(context.Background(), b, &models.Document{FileID: "fid", FileName: "passwd"}, "", cwd, creds); err == nil {
		t.Fatalf("unprivileged upload over root-owned file succeeded")
	}
	if got, _ := os.ReadFile(victim); string(got) != string(orig) {
		t.Fatalf("root-owned file modified: %q", got)
	}
	if uid, _ := ownerOf(t, victim); uid != 0 {
		t.Fatalf("root-owned file re-owned to uid %d", uid)
	}
	if _, _, err := Receive(context.Background(), b, &models.Document{FileID: "fid", FileName: "ld.so.preload"}, "", cwd, creds); err == nil {
		t.Fatalf("unprivileged upload created a file in a root-owned dir")
	}
	if _, _, err := Receive(context.Background(), b, &models.Document{FileID: "fid", FileName: "x"}, "newdir/", cwd, creds); err == nil {
		t.Fatalf("unprivileged upload created a directory in a root-owned dir")
	}

	// A directory the shell user owns: upload succeeds, file is theirs.
	home := filepath.Join(cwd, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(home, nobody, nobody); err != nil {
		t.Fatal(err)
	}
	dest, _, err := Receive(context.Background(), b, &models.Document{FileID: "fid", FileName: "ok.txt"}, "", home, creds)
	if err != nil {
		t.Fatalf("upload into user-owned dir: %v", err)
	}
	if uid, gid := ownerOf(t, dest); uid != nobody || gid != nobody {
		t.Fatalf("uploaded file owned by %d:%d, want %d:%d", uid, gid, nobody, nobody)
	}
}

func ownerOf(t *testing.T, path string) (uid, gid uint32) {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	sys := st.Sys().(*syscall.Stat_t)
	return sys.Uid, sys.Gid
}

func requireBash(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
}
