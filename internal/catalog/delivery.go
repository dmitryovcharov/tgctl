package catalog

import (
	"io"

	"tgctl/internal/secretsink"
)

// RowPhase tracks mint vs delivery Distinct (Must 3).
type RowPhase string

const (
	PhaseIdle            RowPhase = "idle"
	PhasePendingResult   RowPhase = "pending_result" // mint done, delivery pending
	PhaseCompleted       RowPhase = "completed"      // delivery done
	PhasePublicationPend RowPhase = "publication_pending"
)

// AssertDeliveryDistinct refuses treating mint-done as delivery-done.
func AssertDeliveryDistinct(phase RowPhase) error {
	if phase == PhasePendingResult {
		return refuse(CodeMintNotDelivery,
			"BotFather success (pending_result) is mint-done, not delivery-done")
	}
	return nil
}

// GuardCollectorStdout refuses wiring a Collector to a real stdout writer
// (Deny printing N envelopes from the sink itself under catalog).
func GuardCollectorStdout(w io.Writer, c *secretsink.Collector) error {
	if c == nil {
		return refuse(CodeInvalidArgs, "collector sink is nil")
	}
	if w != nil {
		return refuse(CodeCollectorStdoutForbidden,
			"catalog Collector must not write per-row envelopes to stdout")
	}
	return nil
}
