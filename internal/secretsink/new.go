package secretsink

import (
	"io"
	"os"

	"tgctl/internal/dialogue"
)

// Options configures sink construction for stdout-json writers.
type Options struct {
	Stdout io.Writer // default os.Stdout
	Stderr io.Writer // default os.Stderr
}

// New returns a dialogue.Sink for a validated sink spec (Must 1).
// Catalog aggregate Must use Collector directly — not stdout-json.
func New(spec string, opts Options) (dialogue.Sink, error) {
	kind, path, err := Parse(spec)
	if err != nil {
		return nil, err
	}
	switch kind {
	case KindFile:
		return &FileSink{Path: path}, nil
	case KindStdoutJSON:
		out, errW := opts.Stdout, opts.Stderr
		if out == nil {
			out = os.Stdout
		}
		if errW == nil {
			errW = os.Stderr
		}
		return &StdoutJSONSink{Out: out, Err: errW}, nil
	default:
		return nil, refuse(CodeUnknownSink, "sink not in {file:<path>, stdout-json}")
	}
}
