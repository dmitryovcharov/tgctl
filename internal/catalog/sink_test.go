package catalog_test

import (
	"os"
	"path/filepath"
	"testing"

	"tgctl/internal/catalog"
	"tgctl/internal/secretsink"
)

func TestSinkXorMix(t *testing.T) {
	cf := catalog.File{Bots: []catalog.Row{{Name: "A", Username: "Alpha_bot", Sink: "stdout-json"}}}
	err := catalog.ValidateSinkXor(cf, "file:{u}")
	if catalog.CodeOf(err) != catalog.CodeSinkXor {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestSinkMissing(t *testing.T) {
	cf := catalog.File{Bots: []catalog.Row{{Name: "A", Username: "Alpha_bot"}}}
	err := catalog.ValidateSinkXor(cf, "")
	if catalog.CodeOf(err) != catalog.CodeMissingSink {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestUnknownPlaceholder(t *testing.T) {
	_, err := catalog.ExpandTemplate("file:{username}", "A", "Alpha_bot")
	if catalog.CodeOf(err) != catalog.CodeSinkTemplateInvalid {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestPathEscapeViaName(t *testing.T) {
	cf := catalog.File{Bots: []catalog.Row{{Name: "../escape", Username: "Alpha_bot"}}}
	_, err := catalog.Preflight(cf, "file:/tmp/{n}.json")
	code := catalog.CodeOf(err)
	if code != secretsink.CodePathUnsafe {
		t.Fatalf("code=%q err=%v", code, err)
	}
}

func TestDuplicateFileSink(t *testing.T) {
	dir := t.TempDir()
	parent := filepath.Join(dir, "out")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(parent, "same.json")
	spec := "file:" + path
	cf := catalog.File{Bots: []catalog.Row{
		{Name: "A", Username: "Alpha_bot", Sink: spec},
		{Name: "B", Username: "Beta_bot", Sink: spec},
	}}
	_, err := catalog.Preflight(cf, "")
	if catalog.CodeOf(err) != catalog.CodeSinkDuplicateFile {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}
