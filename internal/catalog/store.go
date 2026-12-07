package catalog

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultCatalogRoot = ".tgctl/catalog"
	tipFileName        = "tip.json"

	RecordExclude = "exclude"
	RecordInclude = "include"
)

// RowRecord is one durable cross-execution link (Must 2 history).
type RowRecord struct {
	PriorExecutionID string `json:"prior_execution_id"`
	Index            int    `json:"index"`
	OperationID      string `json:"operation_id,omitempty"`
	Outcome          string `json:"outcome"` // created|failed|skipped
	Record           string `json:"record"`  // Exact exclude|include
}

// TipFile is the durable catalog-execution tip (v1).
type TipFile struct {
	ID                string            `json:"id"`
	Fingerprint       string            `json:"fingerprint"`
	SinkPlan          []string          `json:"sink_plan"` // ordered normalized sink Specs (pinned)
	Usernames         []string          `json:"usernames"` // ordered normalized usernames (remint SSOT)
	Status            ExecutionStatus   `json:"status"`
	PriorExecutionIDs []string          `json:"prior_execution_ids"`       // durable links (may be empty)
	RowRecords        []RowRecord       `json:"row_records"`               // exclude/include across executions
	RowOps            map[string]string `json:"row_ops,omitempty"`         // index → operation_id
	RowStatus         map[string]string `json:"row_status,omitempty"`      // index → created|failed (skipped is runtime-only)
	Publication       string            `json:"publication,omitempty"`     // pending|attempted|done
	AggregateDraft    []AggregateRow    `json:"aggregate_draft,omitempty"` // reconstructible before publish
	BotTokens         map[string]string `json:"bot_tokens,omitempty"`      // username → token (durable for broadcast bind)
}

// DirStore persists catalog execution tips under <cwd>/.tgctl/catalog/.
type DirStore struct {
	Root string
}

// OpenDirStore resolves catalog store root under cwd.
func OpenDirStore(cwd string) (*DirStore, error) {
	if strings.TrimSpace(cwd) == "" {
		return nil, refuse(CodeInvalidArgs, "cwd required for catalog store")
	}
	root := filepath.Join(cwd, defaultCatalogRoot)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, refuse(CodeInvalidArgs, "cannot create catalog store")
	}
	return &DirStore{Root: root}, nil
}

// UnfinishedTip implements Store — the unique unfinished tip if any.
// Corrupt / missing tip.json under an execution dir → Exact refuse
// (unproven mint outcome Deny treating as safe to rerun).
// Two or more unfinished tips → Exact catalog_resume_ambiguous (Deny guessing).
func (d *DirStore) UnfinishedTip() (ExecutionTip, bool, error) {
	if d == nil {
		return ExecutionTip{}, false, nil
	}
	tips, err := d.listTips()
	if err != nil {
		return ExecutionTip{}, false, err
	}
	var found *ExecutionTip
	for _, tip := range tips {
		if !tip.Status.isUnfinished() {
			continue
		}
		meta := ExecutionTip{
			ID:          tip.ID,
			Fingerprint: tip.Fingerprint,
			SinkPlan:    append([]string(nil), tip.SinkPlan...),
			Status:      tip.Status,
		}
		if found != nil {
			return ExecutionTip{}, false, refuse(CodeResumeAmbiguous,
				"multiple unfinished catalog executions (Deny guessing which to resume)")
		}
		cp := meta
		found = &cp
	}
	if found == nil {
		return ExecutionTip{}, false, nil
	}
	return *found, true, nil
}

// HasAnyExecution implements Store.
func (d *DirStore) HasAnyExecution() (bool, error) {
	if d == nil {
		return false, nil
	}
	tips, err := d.listTips()
	if err != nil {
		return false, err
	}
	return len(tips) > 0, nil
}

// PriorSuccessfulUsernames implements Store — durable created rows across tips.
// skipped is runtime-only (same execution_id resume) and Must not become remint SSOT.
func (d *DirStore) PriorSuccessfulUsernames() (map[string]struct{}, error) {
	out := map[string]struct{}{}
	if d == nil {
		return out, nil
	}
	tips, err := d.listTips()
	if err != nil {
		return nil, err
	}
	for _, tip := range tips {
		for key, st := range tip.RowStatus {
			if st != "created" {
				continue
			}
			idx, err := strconv.Atoi(key)
			if err != nil || idx < 0 || idx >= len(tip.Usernames) {
				return nil, refuse(CodeTipUnreadable,
					"catalog tip created row missing durable username link")
			}
			u := strings.TrimSpace(tip.Usernames[idx])
			if u == "" {
				return nil, refuse(CodeTipUnreadable,
					"catalog tip created row has empty username")
			}
			out[u] = struct{}{}
		}
	}
	return out, nil
}

func (d *DirStore) tipPath(id string) string {
	return filepath.Join(d.Root, id, tipFileName)
}

func (d *DirStore) listTips() ([]*TipFile, error) {
	ents, err := os.ReadDir(d.Root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]*TipFile, 0, len(ents))
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		tip, err := d.readTip(e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, tip)
	}
	return out, nil
}

func (d *DirStore) readTip(id string) (*TipFile, error) {
	path := d.tipPath(id)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, refuse(CodeTipUnreadable,
				"catalog execution dir missing tip.json (unproven mint outcome)")
		}
		return nil, refuse(CodeTipUnreadable,
			"catalog tip.json unreadable (unproven mint outcome)")
	}
	var tip TipFile
	if err := json.Unmarshal(raw, &tip); err != nil {
		return nil, refuse(CodeTipUnreadable,
			"catalog tip.json malformed (unproven mint outcome)")
	}
	if err := validateTipFile(&tip, id); err != nil {
		return nil, err
	}
	return &tip, nil
}

func knownStatus(st ExecutionStatus) bool {
	switch st {
	case StatusUnfinished, StatusDialogueUnknown, StatusCompleted, StatusFailed:
		return true
	default:
		return false
	}
}

func validateTipFile(tip *TipFile, dirID string) error {
	if tip == nil {
		return refuse(CodeTipUnreadable, "catalog tip.json empty")
	}
	if strings.TrimSpace(tip.ID) == "" || strings.TrimSpace(tip.Fingerprint) == "" || tip.Status == "" {
		return refuse(CodeTipUnreadable,
			"catalog tip.json missing required id/fingerprint/status")
	}
	if tip.ID != dirID {
		return refuse(CodeTipUnreadable,
			"catalog tip.json id mismatches execution directory")
	}
	if !knownStatus(tip.Status) {
		return refuse(CodeTipUnreadable,
			"catalog tip.json unknown status (unproven mint outcome)")
	}
	if tip.SinkPlan == nil {
		return refuse(CodeTipUnreadable,
			"catalog tip.json missing normalized sink_plan")
	}
	if tip.Usernames == nil {
		return refuse(CodeTipUnreadable,
			"catalog tip.json missing usernames (remint identity)")
	}
	if tip.PriorExecutionIDs == nil {
		return refuse(CodeTipUnreadable,
			"catalog tip.json missing prior_execution_ids history links")
	}
	if tip.RowRecords == nil {
		return refuse(CodeTipUnreadable,
			"catalog tip.json missing row_records exclude/include history")
	}
	for _, rec := range tip.RowRecords {
		if strings.TrimSpace(rec.PriorExecutionID) == "" || strings.TrimSpace(rec.Outcome) == "" {
			return refuse(CodeTipUnreadable, "catalog tip row_records incomplete")
		}
		switch rec.Record {
		case RecordExclude, RecordInclude:
		default:
			return refuse(CodeTipUnreadable, "catalog tip row_records unknown record kind")
		}
		switch rec.Outcome {
		case "created", "failed", "skipped":
		default:
			return refuse(CodeTipUnreadable, "catalog tip row_records unknown outcome")
		}
	}
	// created rows Must retain durable operation_id links (Must 2).
	// skipped is Not a durable tip status — Only runtime when already created
	// in the same catalog_execution_id.
	for key, st := range tip.RowStatus {
		switch st {
		case "created":
			op := ""
			if tip.RowOps != nil {
				op = strings.TrimSpace(tip.RowOps[key])
			}
			if op == "" {
				return refuse(CodeTipUnreadable,
					"catalog tip row_status=created missing durable row_ops operation_id")
			}
		case "failed":
			// ok
		case "skipped":
			return refuse(CodeTipUnreadable,
				"catalog tip row_status=skipped is not durable (skipped Only at runtime for same-execution created rows)")
		default:
			return refuse(CodeTipUnreadable,
				"catalog tip row_status unknown value")
		}
	}
	switch tip.Publication {
	case "", PublicationPending, PublicationAttempted, PublicationDone:
	default:
		return refuse(CodeTipUnreadable, "catalog tip unknown publication phase")
	}
	return nil
}

func (d *DirStore) writeTip(tip *TipFile) error {
	dir := filepath.Join(d.Root, tip.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(tip, "", "  ")
	if err != nil {
		return err
	}
	tmp := d.tipPath(tip.ID) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, d.tipPath(tip.ID))
}

// BeginOrResume returns the tip for this preflight (new id or matching unfinished).
func (d *DirStore) BeginOrResume(prep Prepared, newExecution bool) (*TipFile, error) {
	if err := CheckResume(d, prep, newExecution); err != nil {
		return nil, err
	}
	tipMeta, ok, err := d.UnfinishedTip()
	if err != nil {
		return nil, err
	}
	plan := NormalizedSinkPlan(prep)
	if ok && !newExecution && tipMeta.Fingerprint == prep.Fingerprint && sinkPlanEqual(tipMeta.SinkPlan, plan) {
		tip, err := d.readTip(tipMeta.ID)
		if err != nil {
			return nil, err
		}
		return tip, nil
	}
	priors, err := d.listTips()
	if err != nil {
		return nil, err
	}
	priorIDs, records := buildHistoryLinks(priors)
	id, err := newExecutionID()
	if err != nil {
		return nil, err
	}
	tip := &TipFile{
		ID:                id,
		Fingerprint:       prep.Fingerprint,
		SinkPlan:          plan,
		Usernames:         NormalizedUsernames(prep),
		Status:            StatusUnfinished,
		PriorExecutionIDs: priorIDs,
		RowRecords:        records,
		RowOps:            map[string]string{},
		RowStatus:         map[string]string{},
	}
	if err := d.writeTip(tip); err != nil {
		return nil, err
	}
	return tip, nil
}

// buildHistoryLinks pins prior catalog_execution_id · row operation_id ·
// mint outcome · exclude/include across executions (Must 2).
func buildHistoryLinks(priors []*TipFile) ([]string, []RowRecord) {
	ids := make([]string, 0, len(priors))
	recs := make([]RowRecord, 0)
	for _, p := range priors {
		if p == nil {
			continue
		}
		ids = append(ids, p.ID)
		for key, outcome := range p.RowStatus {
			idx, err := strconv.Atoi(key)
			if err != nil {
				continue
			}
			op := ""
			if p.RowOps != nil {
				op = p.RowOps[key]
			}
			rec := RecordInclude
			if outcome == "created" {
				// Successful prior mint Must be Explicitly excluded from remint.
				rec = RecordExclude
			}
			recs = append(recs, RowRecord{
				PriorExecutionID: p.ID,
				Index:            idx,
				OperationID:      op,
				Outcome:          outcome,
				Record:           rec,
			})
		}
	}
	if ids == nil {
		ids = []string{}
	}
	if recs == nil {
		recs = []RowRecord{}
	}
	return ids, recs
}

// MarkRow records per-row outcome; completed when all rows terminal.
// status=skipped is Denied here — skipped is runtime-only when RowCompleted
// already holds in the same catalog_execution_id (Must 2).
func (d *DirStore) MarkRow(tip *TipFile, index int, opID, status string) error {
	if tip.RowOps == nil {
		tip.RowOps = map[string]string{}
	}
	if tip.RowStatus == nil {
		tip.RowStatus = map[string]string{}
	}
	key := fmt.Sprintf("%d", index)
	op := strings.TrimSpace(opID)
	if status == "skipped" {
		return refuse(CodeInvalidArgs,
			"skipped is not durable; Only runtime when row already created in same catalog_execution_id")
	}
	if status == "created" && op == "" {
		return refuse(CodeInvalidArgs,
			"created catalog row Requires durable operation_id")
	}
	switch status {
	case "created", "failed":
	default:
		return refuse(CodeInvalidArgs, "unknown catalog row status")
	}
	if op != "" {
		tip.RowOps[key] = op
	}
	tip.RowStatus[key] = status
	return d.writeTip(tip)
}

// MarkCompleted sets tip status completed. Callers Must only invoke after
// successful catalog stdout publish when NeedsStdoutAggregate (Must 3).
func (d *DirStore) MarkCompleted(tip *TipFile) error {
	if NeedsStdoutAggregate(tip.SinkPlan) && tip.Publication != PublicationDone {
		return refuse(CodeInvalidArgs,
			"MarkCompleted denied before durable publication_done (catalog stdout)")
	}
	tip.Status = StatusCompleted
	// Promote draft tokens into durable BotTokens for catalog-bound broadcast
	// (Outcome: using catalog bot tokens). Then clear the publish draft.
	if tip.BotTokens == nil {
		tip.BotTokens = map[string]string{}
	}
	for _, row := range tip.AggregateDraft {
		u := strings.TrimSpace(row.Username)
		if u == "" || strings.TrimSpace(row.Token) == "" {
			continue
		}
		tip.BotTokens[u] = row.Token
	}
	tip.AggregateDraft = nil
	return d.writeTip(tip)
}

// LoadTip returns the durable tip for catalog_execution_id (fail-closed).
func (d *DirStore) LoadTip(id string) (*TipFile, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, refuse(CodeInvalidArgs, "catalog execution id required")
	}
	return d.readTip(id)
}

// StageBotToken pins one username→token binding on the tip (file-sink rows).
func (d *DirStore) StageBotToken(tip *TipFile, username, token string) error {
	u := strings.TrimSpace(username)
	t := strings.TrimSpace(token)
	if u == "" || t == "" {
		return refuse(CodeInvalidArgs, "username and token required for catalog bot_tokens")
	}
	if tip.BotTokens == nil {
		tip.BotTokens = map[string]string{}
	}
	tip.BotTokens[u] = t
	return d.writeTip(tip)
}

// MarkPublication sets Exact publication phase on the unfinished tip.
func (d *DirStore) MarkPublication(tip *TipFile, phase string) error {
	switch phase {
	case PublicationPending, PublicationAttempted, PublicationDone:
	default:
		return refuse(CodeInvalidArgs, "unknown catalog publication phase")
	}
	tip.Publication = phase
	return d.writeTip(tip)
}

// StageAggregateDraft pins reconstructible aggregate rows before publish.
func (d *DirStore) StageAggregateDraft(tip *TipFile, rows []AggregateRow) error {
	tip.AggregateDraft = append([]AggregateRow(nil), rows...)
	return d.writeTip(tip)
}

// MarkDialogueUnknown sets tip status dialogue_unknown.
func (d *DirStore) MarkDialogueUnknown(tip *TipFile) error {
	tip.Status = StatusDialogueUnknown
	return d.writeTip(tip)
}

func newExecutionID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", refuse(CodeInvalidArgs, "cannot allocate catalog_execution_id")
	}
	return "cat-" + hex.EncodeToString(b[:]), nil
}

// NormalizedSinkPlan returns ordered canonical sink Specs for durable tip pin.
func NormalizedSinkPlan(prep Prepared) []string {
	out := make([]string, len(prep.Rows))
	for i, r := range prep.Rows {
		out[i] = r.Sink.Spec
	}
	return out
}

// NormalizedUsernames returns ordered normalized usernames for remint SSOT.
func NormalizedUsernames(prep Prepared) []string {
	out := make([]string, len(prep.Rows))
	for i, r := range prep.Rows {
		out[i] = r.NormUsername
	}
	return out
}

func sinkPlanEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// RowCompleted reports skipped-eligible completed row in this execution.
// Requires durable operation_id link (Deny created-without-ops as completed).
func (t *TipFile) RowCompleted(index int) bool {
	if t == nil || t.RowStatus == nil {
		return false
	}
	key := fmt.Sprintf("%d", index)
	if t.RowStatus[key] != "created" {
		return false
	}
	return strings.TrimSpace(t.RowOpID(index)) != ""
}

// RowOpID returns prior operation id for index if any.
func (t *TipFile) RowOpID(index int) string {
	if t == nil || t.RowOps == nil {
		return ""
	}
	return t.RowOps[fmt.Sprintf("%d", index)]
}
