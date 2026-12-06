package catalog_test

import (
	"strings"
	"testing"

	"tgctl/internal/catalog"
)

func TestPlanDeterministic(t *testing.T) {
	cf := catalog.File{Bots: []catalog.Row{
		{Name: "A", Username: "Alpha_bot", Sink: "stdout-json"},
		{Name: "B", Username: "Beta_bot", Sink: "stdout-json"},
	}}
	a, err := catalog.DryRunPlan(cf, "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := catalog.DryRunPlan(cf, "")
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("plan not deterministic:\n%s\n---\n%s", a, b)
	}
	if !strings.Contains(a, "fingerprint=") || !strings.Contains(a, "no MTProto") {
		t.Fatalf("plan=%s", a)
	}
}
