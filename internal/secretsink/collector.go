package secretsink

// Collector accumulates Results for catalog aggregate envelopes
// (Must 1: Deny printing N envelopes from the sink itself).
// Implements dialogue.Sink.
type Collector struct {
	Items []Result
}

// Deliver appends Exact Result without writing to stdout.
func (c *Collector) Deliver(operationID, username, token string) error {
	if c == nil {
		return refuse(CodeInvalidArgs, "collector sink is nil")
	}
	r, err := NewResult(operationID, username, token)
	if err != nil {
		return err
	}
	c.Items = append(c.Items, r)
	return nil
}
