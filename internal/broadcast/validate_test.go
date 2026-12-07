package broadcast_test

import (
	"strings"
	"testing"

	"tgctl/internal/broadcast"
)

const validToken = "1234567890:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaa"

func TestValidateTokenMissing(t *testing.T) {
	for _, tok := range []string{"", "   ", "\t"} {
		err := broadcast.ValidateToken(tok)
		if broadcast.CodeOf(err) != broadcast.CodeMissingToken {
			t.Fatalf("tok=%q code=%q err=%v", tok, broadcast.CodeOf(err), err)
		}
	}
}

func TestValidateTokenInvalid(t *testing.T) {
	for _, tok := range []string{"not-a-token", "123:short", "abc:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaa"} {
		err := broadcast.ValidateToken(tok)
		if broadcast.CodeOf(err) != broadcast.CodeTokenInvalid {
			t.Fatalf("tok=%q code=%q", tok, broadcast.CodeOf(err))
		}
	}
}

func TestValidateTokenOK(t *testing.T) {
	if err := broadcast.ValidateToken(validToken); err != nil {
		t.Fatal(err)
	}
}

func TestValidateDestMissing(t *testing.T) {
	err := broadcast.ValidateDests(nil)
	if broadcast.CodeOf(err) != broadcast.CodeMissingDest {
		t.Fatalf("code=%q", broadcast.CodeOf(err))
	}
	err = broadcast.ValidateDest("  ")
	if broadcast.CodeOf(err) != broadcast.CodeMissingDest {
		t.Fatalf("code=%q", broadcast.CodeOf(err))
	}
}

func TestValidateDestInvalid(t *testing.T) {
	for _, d := range []string{"@", "@ab", "@abcd", "not valid", "@@x", "0xchat"} {
		err := broadcast.ValidateDest(d)
		if broadcast.CodeOf(err) != broadcast.CodeDestInvalid {
			t.Fatalf("dest=%q code=%q", d, broadcast.CodeOf(err))
		}
	}
}

func TestValidateDestUsernameLengthBoundaries(t *testing.T) {
	// Exact 5–32 excluding @: @abcd (4) refuse; @abcde (5) load; 33 refuse.
	if err := broadcast.ValidateDest("@abcd"); broadcast.CodeOf(err) != broadcast.CodeDestInvalid {
		t.Fatalf("short @abcd code=%q", broadcast.CodeOf(err))
	}
	if err := broadcast.ValidateDest("@abcde"); err != nil {
		t.Fatalf("min-len @abcde: %v", err)
	}
	long33 := "@" + strings.Repeat("a", 33)
	if err := broadcast.ValidateDest(long33); broadcast.CodeOf(err) != broadcast.CodeDestInvalid {
		t.Fatalf("long33 code=%q", broadcast.CodeOf(err))
	}
	long32 := "@a" + strings.Repeat("b", 31) // 1+31=32
	if err := broadcast.ValidateDest(long32); err != nil {
		t.Fatalf("max-len 32: %v", err)
	}
	// Multi-dest: short @username among valid → whole refuse (no partial).
	err := broadcast.ValidateDests([]string{"1001", "@abcd", "@AlphaChat"})
	if broadcast.CodeOf(err) != broadcast.CodeDestInvalid {
		t.Fatalf("partial short username code=%q", broadcast.CodeOf(err))
	}
}

func TestValidateDestPartialRefused(t *testing.T) {
	err := broadcast.ValidateDests([]string{"12345", "bad dest", "@GoodChat"})
	if broadcast.CodeOf(err) != broadcast.CodeDestInvalid {
		t.Fatalf("code=%q err=%v", broadcast.CodeOf(err), err)
	}
}

func TestValidateTextMissing(t *testing.T) {
	for _, tx := range []string{"", " \n\t"} {
		err := broadcast.ValidateText(tx)
		if broadcast.CodeOf(err) != broadcast.CodeMissingText {
			t.Fatalf("code=%q", broadcast.CodeOf(err))
		}
	}
}

func TestDryRunPlanDeterministic(t *testing.T) {
	dir := t.TempDir()
	seedCompletedTip(t, dir, "cat-plan", "AlphaCatBot", validToken)
	req := broadcast.Request{
		CatalogExecutionID: "cat-plan",
		Bot:                "AlphaCatBot",
		Dests:              []string{"1001", "@AlphaChat", "1001"},
		Text:               "hello",
		Cwd:                dir,
	}
	a, err := broadcast.DryRunPlan(req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := broadcast.DryRunPlan(req)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("plan not deterministic:\n%s\n%s", a, b)
	}
	if broadcast.CodeOf(nil) != "" {
		t.Fatal("CodeOf(nil)")
	}
}
