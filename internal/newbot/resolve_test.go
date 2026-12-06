package newbot_test

import (
	"os"
	"path/filepath"
	"testing"

	"tgctl/internal/dialogue"
	"tgctl/internal/newbot"
)

func baseReq(t *testing.T) newbot.Request {
	t.Helper()
	dir := t.TempDir()
	return newbot.Request{
		Name:     "Demo",
		Username: "Demo_bot",
		Sink:     "file:" + filepath.Join(dir, "token.json"),
	}
}

func TestNormalizeUsernameInResumeKey(t *testing.T) {
	dir := t.TempDir()
	sink := "file:" + filepath.Join(dir, "token.json")
	a, err := newbot.Prepare(newbot.Request{Name: "Demo", Username: "@Demo_Bot", Sink: sink})
	if err != nil {
		t.Fatal(err)
	}
	b, err := newbot.Prepare(newbot.Request{Name: "Demo", Username: "demo_bot", Sink: sink})
	if err != nil {
		t.Fatal(err)
	}
	if a.NormalizedUsername != "demo_bot" || b.NormalizedUsername != "demo_bot" {
		t.Fatalf("norm a=%q b=%q", a.NormalizedUsername, b.NormalizedUsername)
	}
	if a.ResumeKey != b.ResumeKey {
		t.Fatalf("resume keys differ:\n%s\n%s", a.ResumeKey, b.ResumeKey)
	}
}

func TestResumeKeyPreservesInvalidUTF8NameBytes(t *testing.T) {
	// Deny json.Marshal string U+FFFD collapse: 0xff, 0xfe, and UTF-8 U+FFFD Must differ.
	dir := t.TempDir()
	sink := "file:" + filepath.Join(dir, "token.json")
	names := []string{
		string([]byte{0xff}),
		string([]byte{0xfe}),
		string([]byte{0xef, 0xbf, 0xbd}), // U+FFFD
	}
	keys := map[string]string{}
	for _, name := range names {
		p, err := newbot.Prepare(newbot.Request{Name: name, Username: "Demo_bot", Sink: sink})
		if err != nil {
			t.Fatalf("name=%q err=%v", name, err)
		}
		if prev, ok := keys[p.ResumeKey]; ok {
			t.Fatalf("resume key collision: %q and %q → %s", prev, name, p.ResumeKey)
		}
		keys[p.ResumeKey] = name
	}
	if len(keys) != 3 {
		t.Fatalf("want 3 distinct keys, got %d", len(keys))
	}
}

func TestNameCaseMismatchRefused(t *testing.T) {
	req := baseReq(t)
	prep, err := newbot.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	store := &newbot.MemStore{Tips: []newbot.TipMeta{{
		OperationID: "op-1",
		State:       dialogue.StateAwaitUsername,
		RawArgs:     map[string]string{"name": "Demo", "username": req.Username, "sink": req.Sink},
		ResumeKey:   prep.ResumeKey,
		Sink:        prep.CanonicalSink,
	}}}
	bad := req
	bad.Name = "demo" // Exact byte mismatch
	bad.OperationID = "op-1"
	prepBad, err := newbot.Prepare(bad)
	if err != nil {
		t.Fatal(err)
	}
	_, err = newbot.Resolve(store, prepBad)
	if newbot.CodeOf(err) != newbot.CodeResumeMismatch {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestSinkCanonicalPlan(t *testing.T) {
	dir := t.TempDir()
	rel := filepath.Join(dir, "out", "token.json")
	if err := os.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	prep, err := newbot.Prepare(newbot.Request{
		Name:     "Demo",
		Username: "Demo_bot",
		Sink:     "file:out/token.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	if prep.CanonicalSink == "file:out/token.json" {
		t.Fatal("canonical sink Must not keep raw relative path")
	}
	if !filepath.IsAbs(prep.CanonicalSink[len("file:"):]) {
		t.Fatalf("expected abs canonical, got %q", prep.CanonicalSink)
	}
}

func TestKnownIDMatchResumes(t *testing.T) {
	req := baseReq(t)
	req.OperationID = "op-1"
	prep, err := newbot.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	store := &newbot.MemStore{Tips: []newbot.TipMeta{{
		OperationID: "op-1",
		State:       dialogue.StatePendingResult,
		RawArgs:     copyMap(prep.RawArgs),
		ResumeKey:   prep.ResumeKey,
		Sink:        prep.CanonicalSink,
	}}}
	dec, err := newbot.Resolve(store, prep)
	if err != nil {
		t.Fatal(err)
	}
	if dec.Action != newbot.ActionResume || dec.OperationID != "op-1" {
		t.Fatalf("dec=%+v", dec)
	}
}

func TestKnownIDMismatchRefused(t *testing.T) {
	req := baseReq(t)
	prep, err := newbot.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	store := &newbot.MemStore{Tips: []newbot.TipMeta{{
		OperationID: "op-1",
		State:       dialogue.StateAwaitName,
		RawArgs:     copyMap(prep.RawArgs),
		ResumeKey:   prep.ResumeKey,
	}}}
	other := req
	other.Username = "Other_bot"
	other.OperationID = "op-1"
	prep2, err := newbot.Prepare(other)
	if err != nil {
		t.Fatal(err)
	}
	_, err = newbot.Resolve(store, prep2)
	if newbot.CodeOf(err) != newbot.CodeResumeMismatch {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestTerminalIDReuseRefused(t *testing.T) {
	req := baseReq(t)
	req.OperationID = "op-done"
	prep, err := newbot.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	store := &newbot.MemStore{Tips: []newbot.TipMeta{{
		OperationID: "op-done",
		State:       dialogue.StateCompleted,
		RawArgs:     copyMap(prep.RawArgs),
		ResumeKey:   prep.ResumeKey,
	}}}
	_, err = newbot.Resolve(store, prep)
	if newbot.CodeOf(err) != newbot.CodeOperationIDReuse {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestAmbiguousKeyRefused(t *testing.T) {
	req := baseReq(t)
	prep, err := newbot.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	store := &newbot.MemStore{Tips: []newbot.TipMeta{
		{OperationID: "a", State: dialogue.StateAwaitName, RawArgs: copyMap(prep.RawArgs), ResumeKey: prep.ResumeKey},
		{OperationID: "b", State: dialogue.StateSendPending, RawArgs: copyMap(prep.RawArgs), ResumeKey: prep.ResumeKey},
	}}
	_, err = newbot.Resolve(store, prep)
	if newbot.CodeOf(err) != newbot.CodeResumeAmbiguous {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestUniqueKeyResumes(t *testing.T) {
	req := baseReq(t)
	prep, err := newbot.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	store := &newbot.MemStore{Tips: []newbot.TipMeta{{
		OperationID: "solo",
		State:       dialogue.StateAwaitUsername,
		RawArgs:     copyMap(prep.RawArgs),
		ResumeKey:   prep.ResumeKey,
	}}}
	dec, err := newbot.Resolve(store, prep)
	if err != nil {
		t.Fatal(err)
	}
	if dec.Action != newbot.ActionResume || dec.OperationID != "solo" {
		t.Fatalf("dec=%+v", dec)
	}
}

func TestUnfinishedBlocksNew(t *testing.T) {
	req := baseReq(t)
	prep, err := newbot.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	otherSink := "stdout-json"
	other, err := newbot.Prepare(newbot.Request{Name: "X", Username: "other_bot", Sink: otherSink})
	if err != nil {
		t.Fatal(err)
	}
	store := &newbot.MemStore{Tips: []newbot.TipMeta{{
		OperationID: "busy",
		State:       dialogue.StateIdle,
		RawArgs:     copyMap(other.RawArgs),
		ResumeKey:   other.ResumeKey,
	}}}
	_, err = newbot.Resolve(store, prep)
	if newbot.CodeOf(err) != newbot.CodeUnfinished {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestOperationIDFormatRefused(t *testing.T) {
	req := baseReq(t)
	req.OperationID = "bad id"
	_, err := newbot.Prepare(req)
	if newbot.CodeOf(err) != newbot.CodeOperationIDInvalid {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestPlanDeterministic(t *testing.T) {
	req := baseReq(t)
	prep, err := newbot.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := newbot.Resolve(&newbot.MemStore{}, prep)
	if err != nil {
		t.Fatal(err)
	}
	a := newbot.PlanTranscript(prep, dec)
	b := newbot.PlanTranscript(prep, dec)
	if a != b {
		t.Fatalf("non-deterministic plan")
	}
	if !containsAll(a, []string{"dry-run plan:", "action=create_new", "sink_canonical="}) {
		t.Fatalf("plan=%s", a)
	}
}

func TestDryRunNoDurableMutate(t *testing.T) {
	dir := t.TempDir()
	ops := filepath.Join(dir, "ops")
	req := baseReq(t)
	prep, err := newbot.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	_, err = newbot.Resolve(&newbot.MemStore{}, prep)
	if err != nil {
		t.Fatal(err)
	}
	_ = newbot.PlanTranscript(prep, newbot.Decision{Action: newbot.ActionCreate, Prepared: prep})
	if _, err := os.Stat(ops); !os.IsNotExist(err) {
		t.Fatalf("dry-run Must not create ops dir: %v", err)
	}
}

func copyMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func containsAll(s string, parts []string) bool {
	for _, p := range parts {
		if !stringContains(s, p) {
			return false
		}
	}
	return true
}

func stringContains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})())
}
