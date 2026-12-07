//go:build unix

package usersession_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gotd/td/session"
	"github.com/gotd/td/tg"
	"golang.org/x/sys/unix"

	"tgctl/internal/config"
	"tgctl/internal/usersession"
)

func unixMkfifo(path string, mode uint32) error {
	return unix.Mkfifo(path, mode)
}

func TestDryRunNoSessionTouch(t *testing.T) {
	dir := localTemp(t)
	path := filepath.Join(dir, "nested", "session.json")
	res := usersession.Login(context.Background(), usersession.Options{
		Creds: config.Creds{
			APIID:       "1",
			APIHash:     "0123456789abcdef0123456789abcdef",
			SessionPath: path,
		},
		DryRun: true,
	})
	if res.Status != "success" || res.Code != usersession.CodeDryRunPlan {
		t.Fatalf("%+v", res)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("dry-run must not create session file: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("dry-run must not create session dir: %v", err)
	}
}

func TestLoginNoTTYRefused(t *testing.T) {
	dir := localTemp(t)
	path := filepath.Join(dir, ".tgctl", "session.json")
	res := usersession.Login(context.Background(), usersession.Options{
		Creds: config.Creds{
			APIID:       "1",
			APIHash:     "0123456789abcdef0123456789abcdef",
			SessionPath: path,
		},
		Interactive: false,
	})
	if res.Status != "refused" || res.Code != usersession.RefuseNoTTY {
		t.Fatalf("%+v", res)
	}
}

func TestLoginInjectedAuthWrites0600(t *testing.T) {
	dir := localTemp(t)
	path := filepath.Join(dir, ".tgctl", "session.json")
	res := usersession.Login(context.Background(), usersession.Options{
		Creds: config.Creds{
			APIID:       "1",
			APIHash:     "0123456789abcdef0123456789abcdef",
			SessionPath: path,
		},
		Interactive: true,
		Prompt:      stubPrompt{},
		RunAuth: func(ctx context.Context, apiID int, apiHash string, storage session.Storage, p usersession.Prompt) error {
			return storage.StoreSession(ctx, []byte(`{"Version":1,"Data":{"DC":2}}`))
		},
	})
	if res.Status != "success" || res.Code != usersession.CodeLoginOK {
		t.Fatalf("%+v", res)
	}
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode=%o", fi.Mode().Perm())
	}
}

func TestLoginMissingAPIHashRefused(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".tgctl", "session.json")
	res := usersession.Login(context.Background(), usersession.Options{
		Creds: config.Creds{
			APIID:       "12345",
			APIHash:     "",
			SessionPath: path,
		},
		Interactive: true,
		Prompt:      stubPrompt{},
	})
	if res.Status != "refused" || res.Code != config.RefuseMissingAPIHash {
		t.Fatalf("want missing_telegram_api_hash, got %+v", res)
	}
}

func TestLoginReuseRequiresCreds(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "session.json")
	// Minimal valid-looking session bytes are not needed — refuse happens before Prepare.
	res := usersession.Login(context.Background(), usersession.Options{
		Creds: config.Creds{
			APIID:       "",
			APIHash:     "",
			SessionPath: path,
		},
		Interactive: false,
	})
	if res.Status != "refused" || res.Code != config.RefuseMissingCreds {
		t.Fatalf("want missing_telegram_creds before reuse, got %+v", res)
	}
}

func TestBoundStorageWriteIsDirfdRelative(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessDir, "session.json")
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := usersession.OpenBoundStorage(r)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.StoreSession(context.Background(), []byte(`{"Version":1,"Data":{}}`)); err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureMode0600At(); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode=%v err=%v", fi, err)
	}
}

func TestBoundStorage_SymlinkDirRefused(t *testing.T) {
	root := localTemp(t)
	realDir := filepath.Join(root, "real")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(root, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}
	r, err := usersession.Resolve(filepath.Join(linkDir, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.OpenBoundStorage(r)
	if usersession.CodeOf(err) != usersession.RefuseSymlink {
		t.Fatalf("want symlink refuse, got %v", err)
	}
}

func TestBoundStorage_AncestorSymlinkRefused(t *testing.T) {
	root := localTemp(t)
	real := filepath.Join(root, "real")
	if err := os.MkdirAll(filepath.Join(real, ".tgctl"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	// AbsDir walks through ancestor symlink `link`.
	r, err := usersession.Resolve(filepath.Join(link, ".tgctl", "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.OpenBoundStorage(r)
	if usersession.CodeOf(err) != usersession.RefuseSymlink {
		t.Fatalf("want ancestor symlink refuse, got %v", err)
	}
}

func validSessionBytes(t *testing.T) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"Version": 1,
		"Data": map[string]any{
			"DC":        2,
			"Addr":      "10.0.0.1:443",
			"AuthKey":   make([]byte, 256),
			"AuthKeyID": make([]byte, 8),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestBoundStorage_StoreExistingIdentityStable(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessDir, "session.json")
	v1 := validSessionBytes(t)
	if err := os.WriteFile(path, v1, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := usersession.OpenBoundStorage(r)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	v2 := validSessionBytes(t)
	if err := st.StoreSession(context.Background(), v2); err != nil {
		t.Fatalf("Store on stable identity: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(v2) {
		t.Fatalf("got %q", got)
	}
}

func TestBoundStorage_StoreRefusesEmptyExisting(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessDir, "session.json")
	if err := os.WriteFile(path, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := usersession.OpenBoundStorage(r)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.StoreSession(context.Background(), validSessionBytes(t)); usersession.CodeOf(err) != usersession.RefuseCorrupt {
		t.Fatalf("want empty existing refuse, got %v", err)
	}
}

func TestBoundStorage_RefuseStickyFileMode(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessDir, "session.json")
	if err := os.WriteFile(path, validSessionBytes(t), 0o600); err != nil {
		t.Fatal(err)
	}
	// os.Chmod strips special bits on some platforms; Fchmod keeps Exact 01600.
	fd, err := unix.Open(path, unix.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Fchmod(fd, 0o1600); err != nil {
		_ = unix.Close(fd)
		t.Fatal(err)
	}
	_ = unix.Close(fd)
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := usersession.OpenBoundStorage(r)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.LoadSession(context.Background()); usersession.CodeOf(err) != usersession.RefuseFileMode {
		t.Fatalf("want Exact mode refuse for sticky 01600, got %v", err)
	}
}

func TestBoundStorage_RefuseStickyDirMode(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Open(sessDir, unix.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Fchmod(fd, 0o1700); err != nil {
		_ = unix.Close(fd)
		t.Fatal(err)
	}
	_ = unix.Close(fd)
	r, err := usersession.Resolve(filepath.Join(sessDir, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := usersession.OpenBoundStorage(r); usersession.CodeOf(err) != usersession.RefuseDirMode {
		t.Fatalf("want Exact dir mode refuse for sticky 01700, got %v", err)
	}
}

func TestBoundStorage_StoreRefusesCorruptExisting(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessDir, "session.json")
	const prior = "not-json-session"
	if err := os.WriteFile(path, []byte(prior), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := usersession.OpenBoundStorage(r)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.StoreSession(context.Background(), validSessionBytes(t)); usersession.CodeOf(err) != usersession.RefuseCorrupt {
		t.Fatalf("want corrupt refuse on Store, got %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != prior {
		t.Fatalf("must not overwrite corrupt session, got %q", got)
	}
}

func TestBoundStorage_StoreCreateRaceRefusesExisting(t *testing.T) {
	// Simulate lost O_EXCL race: basename appears as 0644 after fstatat ENOENT path
	// would have run — Store must refuse, not open+truncate+heal.
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessDir, "session.json")
	const prior = "raced-unsafe"
	if err := os.WriteFile(path, []byte(prior), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(path, 0o644)
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := usersession.OpenBoundStorage(r)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// exists=true + 0644 → RefuseFileMode (same outcome as create-race refuse: no mutate).
	if err := st.StoreSession(context.Background(), []byte("new")); usersession.CodeOf(err) != usersession.RefuseFileMode {
		t.Fatalf("want refuse unsafe existing, got %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != prior {
		t.Fatalf("must not truncate raced/unsafe file, got %q", got)
	}
}

func TestBoundStorage_StoreRefusesExisting0644(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessDir, "session.json")
	const prior = "do-not-truncate"
	if err := os.WriteFile(path, []byte(prior), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(path, 0o644)
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := usersession.OpenBoundStorage(r)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.StoreSession(context.Background(), []byte("new")); usersession.CodeOf(err) != usersession.RefuseFileMode {
		t.Fatalf("want file mode refuse on Store, got %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != prior {
		t.Fatalf("Store must not truncate unsafe mode file, got %q", got)
	}
}

func TestBoundStorage_EnsureModeRefuses0644(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessDir, "session.json")
	const prior = "unsafe-mode"
	if err := os.WriteFile(path, []byte(prior), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(path, 0o644)
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := usersession.OpenBoundStorage(r)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.EnsureMode0600At(); usersession.CodeOf(err) != usersession.RefuseFileMode {
		t.Fatalf("want Ensure refuse unsafe mode, got %v", err)
	}
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Fatalf("Ensure must not heal mode, got %o", fi.Mode().Perm())
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != prior {
		t.Fatalf("Ensure must not modify content, got %q", got)
	}
}

func TestBoundStorage_LoadRefuses0644(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessDir, "session.json")
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(path, 0o644)
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := usersession.OpenBoundStorage(r)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.LoadSession(context.Background()); usersession.CodeOf(err) != usersession.RefuseFileMode {
		t.Fatalf("want file mode refuse on Load, got %v", err)
	}
}

func TestBoundStorage_DirModeRefused(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(sessDir, 0o755)
	r, err := usersession.Resolve(filepath.Join(sessDir, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.OpenBoundStorage(r)
	if usersession.CodeOf(err) != usersession.RefuseDirMode {
		t.Fatalf("want OpenBoundStorage dir mode refuse, got %v", err)
	}
}

func TestBoundStorage_FIFORefusedWithoutBlock(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessDir, "session.json")
	if err := unixMkfifo(path, 0o600); err != nil {
		t.Skip("mkfifo unavailable:", err)
	}
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := usersession.OpenBoundStorage(r)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	done := make(chan error, 1)
	go func() {
		_, err := st.LoadSession(context.Background())
		done <- err
	}()
	select {
	case err := <-done:
		if usersession.CodeOf(err) != usersession.RefuseUnsafePath {
			t.Fatalf("want unsafe refuse for FIFO, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("LoadSession blocked on FIFO (expected fstatat refuse)")
	}

	done2 := make(chan error, 1)
	go func() {
		done2 <- st.StoreSession(context.Background(), []byte("x"))
	}()
	select {
	case err := <-done2:
		if usersession.CodeOf(err) != usersession.RefuseUnsafePath {
			t.Fatalf("want unsafe refuse on Store FIFO, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StoreSession blocked on FIFO probe")
	}
}

func TestBoundStorage_HardlinkRefusedBeforeWrite(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, ".tgctl")
	if err := os.Mkdir(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessDir, "session.json")
	other := filepath.Join(sessDir, "other.json")
	if err := os.WriteFile(path, []byte("keep-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, other); err != nil {
		t.Skip("hardlink unavailable:", err)
	}
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := usersession.OpenBoundStorage(r)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	err = st.StoreSession(context.Background(), []byte("new-bytes"))
	if usersession.CodeOf(err) != usersession.RefuseHardlink {
		t.Fatalf("want hardlink refuse before write, got %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "keep-me" {
		t.Fatalf("hardlinked content must be intact: %q err=%v", raw, err)
	}
}

type stubPrompt struct{}

func (stubPrompt) Phone(context.Context) (string, error) { return "+100", nil }
func (stubPrompt) Code(context.Context, *tg.AuthSentCode) (string, error) {
	return "12345", nil
}
func (stubPrompt) Password(context.Context) (string, error) { return "pw", nil }
