package buildinfo

import "testing"

func TestDefaultsNeverEmpty(t *testing.T) {
	Version = ""
	Commit = ""
	if SemVer() != "dev" {
		t.Fatalf("SemVer=%q want dev", SemVer())
	}
	if Rev() != "unknown" {
		t.Fatalf("Rev=%q want unknown", Rev())
	}
	if Line() != "tgctl dev (unknown)" {
		t.Fatalf("Line=%q", Line())
	}
}

func TestDisplayUsesInjected(t *testing.T) {
	Version = "0.1.0"
	Commit = "abc1234"
	if Display() != "0.1.0 (abc1234)" {
		t.Fatalf("Display=%q", Display())
	}
	if Line() != "tgctl 0.1.0 (abc1234)" {
		t.Fatalf("Line=%q", Line())
	}
}
