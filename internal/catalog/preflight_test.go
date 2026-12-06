package catalog_test

import (
	"path/filepath"
	"testing"

	"tgctl/internal/catalog"
	"tgctl/internal/newbot"
)

func TestUsernameInvalid(t *testing.T) {
	cf := catalog.File{Bots: []catalog.Row{{Name: "A", Username: "bad", Sink: "stdout-json"}}}
	_, err := catalog.Preflight(cf, "")
	if catalog.CodeOf(err) != newbot.CodeUsernameInvalid {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestDuplicateUsername(t *testing.T) {
	cf := catalog.File{Bots: []catalog.Row{
		{Name: "A", Username: "Alpha_bot", Sink: "stdout-json"},
		{Name: "B", Username: "@alpha_bot", Sink: "stdout-json"},
	}}
	_, err := catalog.Preflight(cf, "")
	if catalog.CodeOf(err) != catalog.CodeUsernameDuplicate {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestEmptyName(t *testing.T) {
	cf := catalog.File{Bots: []catalog.Row{{Name: "  ", Username: "Alpha_bot", Sink: "stdout-json"}}}
	_, err := catalog.Preflight(cf, "")
	if catalog.CodeOf(err) != catalog.CodeNameInvalid {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestPreflightOKStdout(t *testing.T) {
	cf := catalog.File{Bots: []catalog.Row{
		{Name: "A", Username: "Alpha_bot", Sink: "stdout-json"},
		{Name: "B", Username: "Beta_bot", Sink: "stdout-json"},
	}}
	prep, err := catalog.Preflight(cf, "")
	if err != nil {
		t.Fatal(err)
	}
	if prep.Fingerprint == "" || len(prep.Rows) != 2 {
		t.Fatalf("prep=%+v", prep)
	}
	// Row order in fingerprint: swap → different FP.
	cf2 := catalog.File{Bots: []catalog.Row{
		{Name: "B", Username: "Beta_bot", Sink: "stdout-json"},
		{Name: "A", Username: "Alpha_bot", Sink: "stdout-json"},
	}}
	prep2, err := catalog.Preflight(cf2, "")
	if err != nil {
		t.Fatal(err)
	}
	if prep.Fingerprint == prep2.Fingerprint {
		t.Fatal("row order must affect fingerprint")
	}
	_ = filepath.Separator
}
