//go:build unix

package usersession_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tgctl/internal/config"
	"tgctl/internal/usersession"
)

// filepath.Clean must not erase a symlink component via ".." before no-follow walk.
func TestResolve_DotDotThroughSymlinkComponentRefused(t *testing.T) {
	root := localTemp(t)
	parent := filepath.Join(root, "parent")
	sessDir := filepath.Join(parent, "session")
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(parent, "link")
	if err := os.Symlink(sessDir, link); err != nil {
		t.Fatal(err)
	}
	// Lexical Clean would yield parent/session/session.json and never inspect link.
	raw := parent + string(filepath.Separator) + "link" +
		string(filepath.Separator) + ".." +
		string(filepath.Separator) + "session" +
		string(filepath.Separator) + "session.json"
	_, err := usersession.Resolve(raw)
	if usersession.CodeOf(err) != usersession.RefuseUnsafePath {
		t.Fatalf("want .. refuse (symlink bypass Deny), got %v", err)
	}
}

func TestSymlinkSessionFileRefused(t *testing.T) {
	dir := localTemp(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "real.json")
	if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "session.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	r, err := usersession.Resolve(link)
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.Prepare(context.Background(), r)
	if usersession.CodeOf(err) != usersession.RefuseSymlink {
		t.Fatalf("want symlink refuse, got %v", err)
	}
}

func TestSymlinkParentRefused(t *testing.T) {
	root := localTemp(t)
	realDir := filepath.Join(root, "real")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(root, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}
	session := filepath.Join(linkDir, "session.json")
	r, err := usersession.Resolve(session)
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.Prepare(context.Background(), r)
	if usersession.CodeOf(err) != usersession.RefuseSymlink {
		t.Fatalf("want symlink refuse, got %v", err)
	}
}

func TestIntermediateAncestorSymlinkRefused(t *testing.T) {
	// /root/link -> /root/real; session at /root/link/sessions/session.json
	// Lstat(leaf) would follow link; no-follow walk Must refuse.
	root := localTemp(t)
	real := filepath.Join(root, "real")
	if err := os.MkdirAll(filepath.Join(real, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(real, 0o700)
	_ = os.Chmod(filepath.Join(real, "sessions"), 0o700)
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	r, err := usersession.Resolve(filepath.Join(link, "sessions", "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.Prepare(context.Background(), r)
	if usersession.CodeOf(err) != usersession.RefuseSymlink {
		t.Fatalf("want intermediate ancestor symlink refuse, got %v", err)
	}
}

func TestMkdirSessionTree_IntermediateSymlinkRefused(t *testing.T) {
	// /safe/link -> /outside; /outside/existing exists; request /safe/link/existing/new/session.json
	root := localTemp(t)
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(outside, "existing"), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(outside, 0o700)
	_ = os.Chmod(filepath.Join(outside, "existing"), 0o700)
	safe := filepath.Join(root, "safe")
	if err := os.Mkdir(safe, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(safe, "link")); err != nil {
		t.Fatal(err)
	}
	r, err := usersession.Resolve(filepath.Join(safe, "link", "existing", "new", "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.Prepare(context.Background(), r)
	if usersession.CodeOf(err) != usersession.RefuseSymlink {
		t.Fatalf("want mkdir-through-symlink refuse, got %v", err)
	}
	// Must not have created through the symlink.
	if _, err := os.Stat(filepath.Join(outside, "existing", "new")); !os.IsNotExist(err) {
		t.Fatalf("created dirs through symlink: %v", err)
	}
}

func TestHardlinkRefused(t *testing.T) {
	dir := localTemp(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(dir, "session.json")
	b := filepath.Join(dir, "other.json")
	if err := os.WriteFile(a, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, b); err != nil {
		t.Skip("hardlink unavailable:", err)
	}
	r, err := usersession.Resolve(a)
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.Prepare(context.Background(), r)
	if usersession.CodeOf(err) != usersession.RefuseHardlink {
		t.Fatalf("want hardlink refuse, got %v", err)
	}
}

func TestDirModeRefused(t *testing.T) {
	dir := localTemp(t)
	sessDir := filepath.Join(dir, "s")
	if err := os.Mkdir(sessDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(sessDir, 0o755)
	r, err := usersession.Resolve(filepath.Join(sessDir, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.Prepare(context.Background(), r)
	if usersession.CodeOf(err) != usersession.RefuseDirMode {
		t.Fatalf("want dir mode refuse, got %v", err)
	}
}

func TestFileModeRefused(t *testing.T) {
	dir := localTemp(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "session.json")
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(path, 0o644)
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.Prepare(context.Background(), r)
	if usersession.CodeOf(err) != usersession.RefuseFileMode {
		t.Fatalf("want file mode refuse, got %v", err)
	}
}

func TestCorruptSessionRefused(t *testing.T) {
	dir := localTemp(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "session.json")
	if err := os.WriteFile(path, []byte("not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	class, err := usersession.Prepare(context.Background(), r)
	if class != usersession.SessionCorrupt || usersession.CodeOf(err) != usersession.RefuseCorrupt {
		t.Fatalf("want corrupt, class=%v err=%v", class, err)
	}
}

func TestEnsureFileMode0600_SymlinkRefusedBeforeMutate(t *testing.T) {
	dir := localTemp(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "real.json")
	if err := os.WriteFile(target, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(target, 0o644)
	link := filepath.Join(dir, "session.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := usersession.EnsureFileMode0600(link); usersession.CodeOf(err) != usersession.RefuseSymlink {
		t.Fatalf("want symlink refuse, got %v", err)
	}
	fi, err := os.Lstat(target)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Fatalf("Ensure must not chmod symlink target, mode=%o", fi.Mode().Perm())
	}
}

func TestEnsureFileMode0600_HardlinkRefusedBeforeMutate(t *testing.T) {
	dir := localTemp(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(dir, "session.json")
	b := filepath.Join(dir, "other.json")
	if err := os.WriteFile(a, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(a, 0o644)
	if err := os.Link(a, b); err != nil {
		t.Skip("hardlink unavailable:", err)
	}
	if err := usersession.EnsureFileMode0600(a); usersession.CodeOf(err) != usersession.RefuseHardlink {
		t.Fatalf("want hardlink refuse, got %v", err)
	}
	fi, err := os.Lstat(a)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Fatalf("Ensure must not chmod hardlinked inode, mode=%o", fi.Mode().Perm())
	}
}

func TestValidSessionReused(t *testing.T) {
	dir := localTemp(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "session.json")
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
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	res := usersession.Login(context.Background(), usersession.Options{
		Creds: config.Creds{
			APIID:       "1",
			APIHash:     "0123456789abcdef0123456789abcdef",
			SessionPath: path,
		},
		Interactive: false,
	})
	if res.Status != "success" || res.Code != usersession.CodeSessionReused {
		t.Fatalf("want session_reused, got %+v", res)
	}
}
