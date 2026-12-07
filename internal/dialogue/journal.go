package dialogue

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	schemaVersion = 1
	dirMode       = 0o700
	fileMode      = 0o600
)

// Record is one durable journal tip snapshot (append-only NDJSON).
type Record struct {
	SchemaVersion int               `json:"schema_version"`
	OperationID   string            `json:"operation_id"`
	State         State             `json:"state"`
	RawArgs       map[string]string `json:"raw_args,omitempty"`
	ResumeKey     string            `json:"resume_key,omitempty"`
	Sink          string            `json:"sink,omitempty"`
	SendIntent    *SendIntent       `json:"send_intent,omitempty"`
	// Pending holds mint success payload while state==pending_result so
	// delivery-only retry survives process restart (Deny memory-only token).
	Pending       *PendingResult `json:"pending,omitempty"`
	Seq           int            `json:"seq"`
	ProvenNoMint  bool           `json:"proven_no_mint,omitempty"`
	ManualResolve bool           `json:"manual_resolve,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
}

// Journal is a single-operation durable append log under a protected directory.
type Journal struct {
	dir  string
	path string
	tip  Record
	torn bool
}

// CreateOpts seeds a new operation in Exact idle.
type CreateOpts struct {
	OperationID string
	RawArgs     map[string]string
	ResumeKey   string
	Sink        string
}

// OpenJournal opens an existing journal file (parent must be 0700, file 0600).
func OpenJournal(path string) (*Journal, error) {
	if !durabilitySupported() {
		return nil, refuse(CodeDurability, "platform lacks documented fsync durability")
	}
	dir := filepath.Dir(path)
	if err := checkDirMode(dir); err != nil {
		return nil, err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if st.Mode()&os.ModePerm != fileMode {
		return nil, refuse(CodeMode, "journal file mode must be 0600")
	}
	j := &Journal{dir: dir, path: path}
	if err := j.reload(); err != nil {
		return nil, err
	}
	return j, nil
}

// Create writes the first durable idle record before any send intent.
func Create(path string, opts CreateOpts) (*Journal, error) {
	if !durabilitySupported() {
		return nil, refuse(CodeDurability, "platform lacks documented fsync durability")
	}
	if strings.TrimSpace(opts.OperationID) == "" {
		return nil, refuse(CodeStateInvalid, "operation_id required")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, err
	}
	// Re-chmod after MkdirAll (umask may widen).
	if err := os.Chmod(dir, dirMode); err != nil {
		return nil, err
	}
	if err := checkDirMode(dir); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(path); err == nil {
		return nil, refuse(CodeUnfinished, "journal path already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	rec := Record{
		SchemaVersion: schemaVersion,
		OperationID:   opts.OperationID,
		State:         StateIdle,
		RawArgs:       opts.RawArgs,
		ResumeKey:     opts.ResumeKey,
		Sink:          opts.Sink,
		Seq:           1,
		CreatedAt:     time.Now().UTC(),
	}
	j := &Journal{dir: dir, path: path, tip: rec}
	if err := j.appendCommit(rec); err != nil {
		return nil, err
	}
	return j, nil
}

// Tip returns the last intact record.
func (j *Journal) Tip() Record { return j.tip }

// Torn reports a partial trailing append requiring manual resolve.
func (j *Journal) Torn() bool { return j.torn }

// Advance appends a validated state transition. Torn tip → refuse (no auto-repair).
func (j *Journal) Advance(to State, mutate func(*Record)) error {
	if j.torn {
		return refuse(CodeTorn, "torn journal tip; manual resolve required")
	}
	if _, ok := ExactStates[to]; !ok {
		return refuse(CodeStateInvalid, "undocumented journal state")
	}
	if !CanTransition(j.tip.State, to) {
		if to == StateSendPending && j.tip.State != StateIdle {
			return refuse(CodeSkipIdle, "send requires durable idle tip")
		}
		return refuse(CodeTransitionInvalid, fmt.Sprintf("%s→%s", j.tip.State, to))
	}
	next := j.tip
	next.State = to
	next.Seq = j.tip.Seq + 1
	next.SchemaVersion = schemaVersion
	if mutate != nil {
		mutate(&next)
	}
	if to == StateFailed && !next.ProvenNoMint {
		// failed Only when mint absence proven — else dialogue_unknown.
		return refuse(CodeDialogueUnknown, "failed requires proven absence of mint")
	}
	if err := j.appendCommit(next); err != nil {
		return err
	}
	j.tip = next
	return nil
}

// MarkUnproven advances to dialogue_unknown (transport/RPC may have started).
func (j *Journal) MarkUnproven() error {
	return j.Advance(StateDialogueUnknown, nil)
}

// MarkFailedProven advances to failed only when mint absence is proven.
func (j *Journal) MarkFailedProven() error {
	return j.Advance(StateFailed, func(r *Record) { r.ProvenNoMint = true })
}

// ExpireByAge is Denied — age ≠ safety to resend / remint.
func (j *Journal) ExpireByAge(_ time.Duration) error {
	return refuse(CodeTTLDenied, "unfinished ops do not expire by age")
}

// RefuseRemint denies creating a replacement operation while this tip is unfinished/ambiguous.
func RefuseRemint(tip Record) error {
	switch tip.State {
	case StateCompleted, StateFailed:
		return nil
	case StateDialogueUnknown:
		return refuse(CodeUnfinished, "dialogue_unknown blocks new operation_id")
	default:
		return refuse(CodeUnfinished, "unfinished operation blocks remint")
	}
}

func (j *Journal) appendCommit(rec Record) error {
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	line := append(raw, '\n')

	f, err := os.OpenFile(j.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, fileMode)
	if err != nil {
		return err
	}
	defer f.Close()
	// Exact 0600 independent of umask on create.
	if err := f.Chmod(fileMode); err != nil {
		return err
	}
	if _, err := f.Write(line); err != nil {
		return err
	}
	if err := syncFile(f); err != nil {
		return err
	}
	if err := syncDir(j.dir); err != nil {
		return err
	}
	return nil
}

func (j *Journal) reload() error {
	f, err := os.Open(j.path)
	if err != nil {
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	// Large records unlikely; default token size OK for v1.
	var last Record
	var have bool
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var rec Record
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			// Partial/torn trailing line — keep prior tip; mark torn.
			j.torn = true
			j.tip = last
			return nil
		}
		if _, ok := ExactStates[rec.State]; !ok {
			return refuse(CodeStateInvalid, "undocumented journal state on disk")
		}
		// Exact schema_version only — Deny open/advance that would rewrite a
		// newer/unknown journal tip and silently drop unknown fields/semantics.
		if rec.SchemaVersion != schemaVersion {
			return refuse(CodeSchemaUnsupported,
				fmt.Sprintf("unsupported journal schema_version %d", rec.SchemaVersion))
		}
		last = rec
		have = true
		j.torn = false
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if !have {
		return refuse(CodeTorn, "empty journal")
	}
	j.tip = last
	return nil
}

func checkDirMode(dir string) error {
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return refuse(CodeMode, "journal parent must be a directory")
	}
	if st.Mode()&os.ModePerm != dirMode {
		return refuse(CodeMode, "journal parent mode must be 0700")
	}
	return nil
}

type codedError struct {
	code, msg string
}

func (e codedError) Error() string { return e.code + ": " + e.msg }
func (e codedError) Code() string  { return e.code }

func refuse(code, msg string) error { return codedError{code: code, msg: msg} }

// CodeOf extracts a refuse code when present.
func CodeOf(err error) string {
	var c codedError
	if errors.As(err, &c) {
		return c.code
	}
	return ""
}
