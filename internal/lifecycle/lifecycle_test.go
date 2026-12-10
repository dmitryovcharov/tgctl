// Package lifecycle_test proves feature:platform-ops-lifecycle Must 1–4
// (install → mint → interrupt → upgrade → resume on Explicit archive binaries).
package lifecycle_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tgctl/internal/bfparser"
	"tgctl/internal/dialogue"
	"tgctl/internal/newbot"
	"tgctl/internal/opdiag"
)

func productRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func loadBF(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(productRoot(t), "internal", "bfparser", "testdata", "botfather", "en", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func goosArch() (string, string) {
	return runtime.GOOS, runtime.GOARCH
}

func buildAndPack(t *testing.T, version, cellDir string) (archive, sums string) {
	t.Helper()
	root := productRoot(t)
	osName, arch := goosArch()
	binName := "tgctl"
	if osName == "windows" {
		binName = "tgctl.exe"
	}
	bin := filepath.Join(t.TempDir(), binName)
	ld := "-s -w -X tgctl/internal/buildinfo.Version=" + version + " -X tgctl/internal/buildinfo.Commit=lifecycle-test"
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags", ld, "-o", bin, "./cmd/tgctl")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+osName, "GOARCH="+arch)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", version, err, out)
	}
	if err := os.MkdirAll(cellDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pack := exec.Command("python3", "scripts/ci/pack_release.py", "pack",
		"--binary", bin, "--version", version, "--os", osName, "--arch", arch, "--out-dir", cellDir)
	pack.Dir = root
	if out, err := pack.CombinedOutput(); err != nil {
		t.Fatalf("pack %s: %v\n%s", version, err, out)
	}
	archive = filepath.Join(cellDir, "tgctl_"+version+"_"+osName+"_"+arch+".tar.gz")
	sums = filepath.Join(cellDir, "SHA256SUMS")
	if _, err := os.Stat(archive); err != nil {
		t.Fatal(err)
	}
	return archive, sums
}

func installCell(t *testing.T, archive, sums, installRoot string) string {
	t.Helper()
	root := productRoot(t)
	cmd := exec.Command("python3", "scripts/ci/install_release.py", "install",
		"--archive", archive, "--sums", sums, "--install-root", installRoot)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	bin := filepath.Join(installRoot, "current", "tgctl")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if _, err := os.Stat(bin); err != nil {
		t.Fatal(err)
	}
	return bin
}

func versionOf(t *testing.T, bin string) string {
	t.Helper()
	cmd := exec.Command(bin, "version", "--json")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("version: %v\n%s", err, out)
	}
	var d map[string]any
	if err := json.Unmarshal(out, &d); err != nil {
		t.Fatalf("json: %v body=%s", err, out)
	}
	v, _ := d["version"].(string)
	if v == "" {
		t.Fatalf("empty version in %s", out)
	}
	return v
}

func opsRoot(installRoot string) string {
	return filepath.Join(installRoot, ".tgctl", "ops")
}

func TestLifecycleBranchA(t *testing.T) {
	// A: pending_result → interrupt → upgrade → delivery-only · no remint.
	priorCell := t.TempDir()
	curCell := t.TempDir()
	priorArc, priorSums := buildAndPack(t, "0.3.1", priorCell)
	curArc, curSums := buildAndPack(t, "0.3.2", curCell)

	root := t.TempDir()
	priorBin := installCell(t, priorArc, priorSums, root)
	if got := versionOf(t, priorBin); got != "0.3.1" {
		t.Fatalf("prior version=%s", got)
	}

	prep, err := newbot.Prepare(newbot.Request{
		Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json",
	})
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(opsRoot(root), "op-a")
	sess, err := newbot.CreateSession(jp, prep, "op-a", ip)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.BeginNewBot(); err != nil {
		t.Fatal(err)
	}
	_ = sess.OnReply(bfparser.LocaleEN, loadBF(t, "ask_name.txt"))
	_ = sess.OnReply(bfparser.LocaleEN, loadBF(t, "ask_username.txt"))
	if err := sess.OnReply(bfparser.LocaleEN, loadBF(t, "success.txt")); err != nil {
		t.Fatal(err)
	}
	if sess.Journal.Tip().State != dialogue.StatePendingResult {
		t.Fatalf("state=%s want pending_result", sess.Journal.Tip().State)
	}

	// Interrupt after durable pending (cancel context on resume attempt).
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	x := &newbot.ScriptedExchange{}
	re, err := newbot.OpenSession(jp, ip, prep)
	if err != nil {
		t.Fatal(err)
	}
	_ = re.Drive(ctx, x, bfparser.LocaleEN, &dialogue.MemSink{})
	if len(x.Sent) != 0 {
		t.Fatalf("interrupt reminted: Sent=%v", x.Sent)
	}

	curBin := installCell(t, curArc, curSums, root)
	if got := versionOf(t, curBin); got != "0.3.2" {
		t.Fatalf("current version=%s", got)
	}
	if _, err := os.Stat(filepath.Join(root, "prior")); err != nil {
		t.Fatalf("upgrade Must keep prior/: %v", err)
	}

	re2, err := newbot.OpenSession(jp, ip, prep)
	if err != nil {
		t.Fatal(err)
	}
	if re2.Journal.Tip().State != dialogue.StatePendingResult {
		t.Fatalf("after upgrade state=%s want pending_result", re2.Journal.Tip().State)
	}
	x2 := &newbot.ScriptedExchange{}
	sink := &dialogue.MemSink{}
	// Drive on pending_result is delivery-only (no BotFather remint).
	if err := re2.Drive(context.Background(), x2, bfparser.LocaleEN, sink); err != nil {
		t.Fatal(err)
	}
	if len(x2.Sent) != 0 {
		t.Fatalf("after upgrade reminted: Sent=%v", x2.Sent)
	}
	if re2.Journal.Tip().State != dialogue.StateCompleted {
		t.Fatalf("state=%s want completed", re2.Journal.Tip().State)
	}
	x3 := &newbot.ScriptedExchange{Replies: []string{loadBF(t, "ask_name.txt")}}
	re3, err := newbot.OpenSession(jp, ip, prep)
	if err != nil {
		t.Fatal(err)
	}
	if err := re3.Drive(context.Background(), x3, bfparser.LocaleEN, &dialogue.MemSink{}); err != nil {
		t.Fatal(err)
	}
	if len(x3.Sent) != 0 {
		t.Fatalf("second run reminted: Sent=%v", x3.Sent)
	}
}

func TestLifecycleBranchB(t *testing.T) {
	// B: external accept + lost reply → dialogue_unknown after upgrade · no remint.
	priorCell := t.TempDir()
	curCell := t.TempDir()
	priorArc, priorSums := buildAndPack(t, "0.3.1", priorCell)
	curArc, curSums := buildAndPack(t, "0.3.2", curCell)

	root := t.TempDir()
	_ = installCell(t, priorArc, priorSums, root)

	prep, err := newbot.Prepare(newbot.Request{
		Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json",
	})
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(opsRoot(root), "op-b")
	sess, err := newbot.CreateSession(jp, prep, "op-b", ip)
	if err != nil {
		t.Fatal(err)
	}
	lost := &newbot.LostReplyExchange{}
	err = sess.Drive(context.Background(), lost, bfparser.LocaleEN, &dialogue.MemSink{})
	if err == nil {
		t.Fatal("expected lost-reply error")
	}
	if len(lost.Accepted) != 1 {
		t.Fatalf("Must prove external accept, got %#v", lost.Accepted)
	}
	if code := newbot.CodeOf(err); code != "botfather_lost_reply" {
		t.Fatalf("code=%q want botfather_lost_reply", code)
	}
	if _, ok := opdiag.Lookup("botfather_lost_reply"); !ok {
		t.Fatal("botfather_lost_reply Must be registered in opdiag")
	}
	if tip := sess.Journal.Tip().State; tip != dialogue.StateDialogueUnknown {
		t.Fatalf("state=%s want dialogue_unknown", tip)
	}

	curBin := installCell(t, curArc, curSums, root)
	if got := versionOf(t, curBin); got != "0.3.2" {
		t.Fatalf("current version=%s", got)
	}

	lost2 := &newbot.LostReplyExchange{}
	re, err := newbot.OpenSession(jp, ip, prep)
	if err != nil {
		t.Fatal(err)
	}
	_ = re.Drive(context.Background(), lost2, bfparser.LocaleEN, &dialogue.MemSink{})
	if len(lost2.Accepted) != 0 {
		t.Fatalf("remint after upgrade: Accepted=%v", lost2.Accepted)
	}
	if re.Journal.Tip().State != dialogue.StateDialogueUnknown {
		t.Fatalf("state=%s", re.Journal.Tip().State)
	}
}

func TestLifecycleIsolationExplicitBinary(t *testing.T) {
	cell := t.TempDir()
	arc, sums := buildAndPack(t, "0.3.2", cell)
	root := t.TempDir()
	bin := installCell(t, arc, sums, root)
	if strings.Contains(bin, string(os.PathListSeparator)) {
		t.Fatal("binary path Must not be PATH-like")
	}
	// Deny treating bare "tgctl" as proof — Absolute unpacked path Required.
	if filepath.Base(bin) != "tgctl" && filepath.Base(bin) != "tgctl.exe" {
		t.Fatalf("unexpected binary name %s", bin)
	}
	if !filepath.IsAbs(bin) {
		t.Fatalf("want absolute Explicit path, got %s", bin)
	}
	if !strings.HasPrefix(bin, root) {
		t.Fatalf("binary %s not under install root %s", bin, root)
	}
	_ = versionOf(t, bin)
}
