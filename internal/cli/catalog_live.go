package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"tgctl/internal/bfparser"
	"tgctl/internal/catalog"
	"tgctl/internal/config"
	"tgctl/internal/dialogue"
	"tgctl/internal/envelope"
	"tgctl/internal/newbot"
	"tgctl/internal/secretsink"
	"tgctl/internal/usersession"
)

// catalogRowResult is one per-row outcome in the catalog aggregate envelope.
type catalogRowResult struct {
	Index       int    `json:"index"`
	OperationID string `json:"operation_id,omitempty"`
	Username    string `json:"username"`
	Status      string `json:"status"` // created|skipped|failed
	Code        string `json:"code,omitempty"`
	Token       string `json:"token,omitempty"` // stdout-json rows only
	SinkKind    string `json:"sink_kind"`
}

func runCatalogLive(
	ctx context.Context,
	s Streams,
	asJSON bool,
	catalogPath string,
	sinkTemplate string,
	newExecution bool,
	creds config.Creds,
) error {
	cf, err := catalog.LoadJSON(catalogPath)
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, catalog.CodeOf(err), err.Error(), false)
	}
	prep, err := catalog.Preflight(cf, sinkTemplate)
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, catalog.CodeOf(err), err.Error(), false)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusFailed, "cwd_unavailable", err.Error(), false)
	}
	catStore, err := catalog.OpenDirStore(cwd)
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, catalog.CodeOf(err), err.Error(), false)
	}
	tip, err := catStore.BeginOrResume(prep, newExecution)
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, catalog.CodeOf(err), err.Error(), false)
	}

	_, opsRoot, err := openOpsStore()
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusFailed, "ops_root_unavailable", err.Error(), false)
	}

	collector := &secretsink.Collector{}
	if err := catalog.GuardCollectorStdout(nil, collector); err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, catalog.CodeOf(err), err.Error(), false)
	}

	rowsOut := make([]catalogRowResult, 0, len(prep.Rows))
	mintAll := func(ctx context.Context, x newbot.Exchange) error {
		for _, row := range prep.Rows {
			rr, err := mintCatalogRow(ctx, tip, catStore, opsRoot, row, x, collector)
			if err != nil {
				if code := dialogueCode(err); code == "botfather_unexpected" || code == "dialogue_unknown" || code == "" {
					_ = catStore.MarkDialogueUnknown(tip)
				}
				return err
			}
			rowsOut = append(rowsOut, rr)
		}
		return nil
	}

	if testLiveExchange != nil {
		if err := mintAll(ctx, testLiveExchange); err != nil {
			return writeResult(s, asJSON, envelope.StatusRefused, dialogueCode(err), err.Error(), false)
		}
	} else if !liveBotFatherOptIn() {
		return writeResult(s, asJSON, envelope.StatusRefused, CodeLiveBotFatherRequired,
			"live BotFather Requires Explicit "+EnvLiveBotFather+"=1 (default CI Denies live Telegram)", false)
	} else {
		if err := withGotdExchange(ctx, creds, mintAll); err != nil {
			code := dialogueCode(err)
			if code == "" {
				code = usersession.CodeOf(err)
			}
			if code == "" {
				code = "bot_create_failed"
			}
			return writeResult(s, asJSON, envelope.StatusRefused, code, err.Error(), false)
		}
	}

	return finishCatalogExecution(s, asJSON, tip, catStore, rowsOut, collector)
}

func mintCatalogRow(
	ctx context.Context,
	tip *catalog.TipFile,
	catStore *catalog.DirStore,
	opsRoot string,
	row catalog.PreparedRow,
	x newbot.Exchange,
	collector *secretsink.Collector,
) (catalogRowResult, error) {
	out := catalogRowResult{
		Index:    row.Index,
		Username: row.NormUsername,
		SinkKind: row.Sink.Kind,
	}
	if tip.RowCompleted(row.Index) {
		out.Status = "skipped"
		out.OperationID = tip.RowOpID(row.Index)
		out.Code = "already_completed"
		return out, nil
	}

	nbPrep, err := newbot.Prepare(newbot.Request{
		Name:     row.Name,
		Username: row.Username,
		Sink:     row.Sink.Spec,
	})
	if err != nil {
		out.Status = "failed"
		out.Code = newbot.CodeOf(err)
		_ = catStore.MarkRow(tip, row.Index, "", "failed")
		return out, err
	}

	store := newbot.OpenDirStore(opsRoot)
	dec, err := newbot.Resolve(store, nbPrep)
	if err != nil {
		out.Status = "failed"
		out.Code = newbot.CodeOf(err)
		_ = catStore.MarkRow(tip, row.Index, "", "failed")
		return out, err
	}
	if dec.Action == newbot.ActionCreate {
		opID, err := newbot.EnsureDurableCreate(opsRoot, nbPrep, dec)
		if err != nil {
			out.Status = "failed"
			out.Code = newbot.CodeOf(err)
			if out.Code == "" {
				out.Code = "journal_unfinished"
			}
			_ = catStore.MarkRow(tip, row.Index, "", "failed")
			return out, err
		}
		dec.OperationID = opID
		dec.Action = newbot.ActionResume
	}
	out.OperationID = dec.OperationID

	jp, ip := newbot.JournalPaths(opsRoot, dec.OperationID)
	sess, err := newbot.OpenSession(jp, ip, nbPrep)
	if err != nil {
		out.Status = "failed"
		out.Code = dialogueCode(err)
		_ = catStore.MarkRow(tip, row.Index, dec.OperationID, "failed")
		return out, err
	}

	var sink dialogue.Sink
	switch row.Sink.Kind {
	case secretsink.KindStdoutJSON:
		sink = collector
	case secretsink.KindFile:
		sink = &secretsink.FileSink{Path: row.Sink.AbsFile}
	default:
		out.Status = "failed"
		out.Code = secretsink.CodeUnknownSink
		_ = catStore.MarkRow(tip, row.Index, dec.OperationID, "failed")
		return out, fmt.Errorf("%s: unsupported catalog sink", out.Code)
	}

	if sess.Journal.Tip().State == dialogue.StatePendingResult {
		if err := sess.DeliverPending(sink, ""); err != nil {
			out.Status = "failed"
			out.Code = dialogueCode(err)
			_ = catStore.MarkRow(tip, row.Index, dec.OperationID, "failed")
			return out, err
		}
	} else {
		if err := sess.Drive(ctx, x, bfparser.LocaleEN, sink); err != nil {
			out.Status = "failed"
			out.Code = dialogueCode(err)
			_ = catStore.MarkRow(tip, row.Index, dec.OperationID, "failed")
			return out, err
		}
	}

	out.Status = "created"
	_ = catStore.MarkRow(tip, row.Index, dec.OperationID, "created")
	return out, nil
}

func finishCatalogExecution(
	s Streams,
	asJSON bool,
	tip *catalog.TipFile,
	catStore *catalog.DirStore,
	rows []catalogRowResult,
	collector *secretsink.Collector,
) error {
	draft := buildAggregateDraft(tip, rows, collector)
	if !catalog.NeedsStdoutAggregate(tip.SinkPlan) {
		if err := catStore.MarkCompleted(tip); err != nil {
			return writeResult(s, asJSON, envelope.StatusFailed, "catalog_tip_persist", err.Error(), false)
		}
		// File-only: optional human/json summary without tokens.
		return emitCatalogFileOnlySummary(s, asJSON, tip.ID, draft)
	}

	// Must 3: stage durable draft → publication_pending → attempted → Exact write
	// → publication_done → MarkCompleted. Deny complete-before-publish.
	if err := catStore.StageAggregateDraft(tip, draft); err != nil {
		return writeResult(s, asJSON, envelope.StatusFailed, "catalog_tip_persist", err.Error(), false)
	}
	if err := catStore.MarkPublication(tip, catalog.PublicationPending); err != nil {
		return writeResult(s, asJSON, envelope.StatusFailed, "catalog_tip_persist", err.Error(), false)
	}
	payload, err := catalog.BuildAggregateEnvelope(tip.ID, tip.AggregateDraft)
	if err != nil {
		return writeResult(s, true, envelope.StatusRefused, catalog.CodeOf(err), err.Error(), false)
	}
	if err := catStore.MarkPublication(tip, catalog.PublicationAttempted); err != nil {
		return writeResult(s, asJSON, envelope.StatusFailed, "catalog_tip_persist", err.Error(), false)
	}
	cw := &countingWriter{w: s.Out}
	if err := catalog.PublishExact(cw, payload); err != nil {
		code := catalog.CodeOf(err)
		if code == "" {
			code = catalog.CodePublishFailed
		}
		if cw.n > 0 {
			Warn(s, "catalog aggregate publish failed after partial stdout write; no second envelope")
			return errExit{envelope.ExitFor(envelope.StatusRefused, code)}
		}
		return writeResult(s, true, envelope.StatusRefused, code, err.Error(), false)
	}
	if err := catStore.MarkPublication(tip, catalog.PublicationDone); err != nil {
		return writeResult(s, asJSON, envelope.StatusFailed, "catalog_tip_persist", err.Error(), false)
	}
	if err := catStore.MarkCompleted(tip); err != nil {
		return writeResult(s, asJSON, envelope.StatusFailed, "catalog_tip_persist", err.Error(), false)
	}
	return nil
}

func buildAggregateDraft(tip *catalog.TipFile, rows []catalogRowResult, collector *secretsink.Collector) []catalog.AggregateRow {
	// Prefer already-staged durable draft on republish (Must reconstructible).
	if tip != nil && len(tip.AggregateDraft) > 0 {
		return append([]catalog.AggregateRow(nil), tip.AggregateDraft...)
	}
	byOp := map[string]string{}
	if collector != nil {
		for _, it := range collector.Items {
			byOp[it.OperationID] = it.Token
		}
	}
	out := make([]catalog.AggregateRow, 0, len(rows))
	for _, r := range rows {
		ar := catalog.AggregateRow{
			Index:       r.Index,
			OperationID: r.OperationID,
			Username:    r.Username,
			Status:      r.Status,
			Code:        r.Code,
			SinkKind:    r.SinkKind,
		}
		if r.SinkKind == secretsink.KindStdoutJSON {
			if tok, ok := byOp[r.OperationID]; ok {
				ar.Token = tok
			}
		}
		out = append(out, ar)
	}
	return out
}

func emitCatalogFileOnlySummary(s Streams, asJSON bool, execID string, rows []catalog.AggregateRow) error {
	data, err := json.Marshal(map[string]any{
		"catalog_execution_id": execID,
		"rows":                 rows,
	})
	if err != nil {
		return writeResult(s, true, envelope.StatusFailed, "envelope_invariant", "marshal catalog data", false)
	}
	exit := emitResult(s, asJSON, envelope.StatusSuccess, "catalog_completed",
		"catalog sequential mint completed", false, data)
	if exit == 0 {
		return nil
	}
	return errExit{exit}
}
