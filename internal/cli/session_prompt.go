package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gotd/td/tg"
	"golang.org/x/term"
)

// ttyPrompt reads phone/code/password from the controlling terminal.
// Values are never written to logs or stdout envelopes.
type ttyPrompt struct {
	errOut io.Writer
}

func (p ttyPrompt) Phone(ctx context.Context) (string, error) {
	return p.line(ctx, "phone number (international): ")
}

func (p ttyPrompt) Code(ctx context.Context, _ *tg.AuthSentCode) (string, error) {
	return p.line(ctx, "login code: ")
}

func (p ttyPrompt) Password(ctx context.Context) (string, error) {
	if p.errOut == nil {
		p.errOut = os.Stderr
	}
	fmt.Fprint(p.errOut, "2FA password: ")
	// Read password without echo when stdin is a terminal.
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(p.errOut)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(b)), nil
	}
	return "", fmt.Errorf("session_login_notty")
}

func (p ttyPrompt) line(ctx context.Context, label string) (string, error) {
	if p.errOut == nil {
		p.errOut = os.Stderr
	}
	fmt.Fprint(p.errOut, label)
	type result struct {
		s   string
		err error
	}
	ch := make(chan result, 1)
	go func() {
		sc := bufio.NewReader(os.Stdin)
		s, err := sc.ReadString('\n')
		ch <- result{strings.TrimSpace(s), err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-ch:
		return r.s, r.err
	}
}
