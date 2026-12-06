package gotdinbox

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExactPinMatchesGoMod(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller")
	}
	// internal/gotdinbox → module root
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	want := "github.com/gotd/td " + ExactPin
	if !strings.Contains(string(raw), want) {
		t.Fatalf("go.mod missing %q", want)
	}
}
