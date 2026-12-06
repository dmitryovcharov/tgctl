package cli

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/dcs"
	"github.com/gotd/td/tg"
	"golang.org/x/net/proxy"

	"tgctl/internal/config"
	"tgctl/internal/newbot"
	"tgctl/internal/usersession"
)

const (
	defaultBotFatherUser = "BotFather"
	envBotFatherPeer     = "TGCTL_BOTFATHER_PEER" // May: override for tests
	roundTripTimeout     = 120 * time.Second
)

type gotdExchange struct {
	api    *tg.Client
	peer   tg.InputPeerClass
	peerID int64
	inbox  chan string
}

// withGotdExchange acquires the session lock, runs gotd, and invokes fn with a live Exchange.
func withGotdExchange(ctx context.Context, creds config.Creds, fn func(context.Context, newbot.Exchange) error) error {
	apiID, refuse := requireAPICredsLocal(creds)
	if refuse != "" {
		return fmt.Errorf("%s: required Telegram API credentials are not set", refuse)
	}
	r, err := usersession.Resolve(creds.SessionPath)
	if err != nil {
		return err
	}
	class, err := usersession.Inspect(ctx, r)
	if err != nil {
		return err
	}
	if class != usersession.SessionValid {
		return fmt.Errorf("%s: live bot create Requires a valid session (run tgctl session login)", usersession.RefuseNoTTY)
	}
	lock, err := usersession.AcquireSessionLock(r)
	if err != nil {
		return err
	}
	defer lock.Release()

	storage := &session.FileStorage{Path: r.AbsFile}
	dispatcher := tg.NewUpdateDispatcher()
	inbox := make(chan string, 8)
	ex := &gotdExchange{inbox: inbox}

	dispatcher.OnNewMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateNewMessage) error {
		msg, ok := u.Message.(*tg.Message)
		if !ok || msg == nil || ex.peerID == 0 {
			return nil
		}
		if !messageFromPeer(msg, ex.peerID) {
			return nil
		}
		text := strings.TrimSpace(msg.Message)
		if text == "" {
			return nil
		}
		select {
		case inbox <- text:
		default:
		}
		return nil
	})

	client := telegram.NewClient(apiID, strings.TrimSpace(creds.APIHash), telegram.Options{
		SessionStorage: storage,
		UpdateHandler:  dispatcher,
		Resolver: dcs.Plain(dcs.PlainOptions{
			Dial: proxy.Dial,
		}),
	})

	return client.Run(ctx, func(ctx context.Context) error {
		api := client.API()
		ex.api = api
		uname := strings.TrimSpace(os.Getenv(envBotFatherPeer))
		if uname == "" {
			uname = defaultBotFatherUser
		}
		resolved, err := api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: uname})
		if err != nil {
			return err
		}
		peer, peerID, err := inputPeerFromResolved(resolved)
		if err != nil {
			return err
		}
		ex.peer = peer
		ex.peerID = peerID
		return fn(ctx, ex)
	})
}

func (g *gotdExchange) RoundTrip(ctx context.Context, message string, randomID int64) (string, error) {
	if g == nil || g.api == nil || g.peer == nil {
		return "", fmt.Errorf("botfather_unexpected: gotd exchange not ready")
	}
	if randomID == 0 {
		// Deny silent remint — caller Must supply Exact durable SendIntent.RandomID.
		return "", fmt.Errorf("random_id_reuse: RoundTrip Requires non-zero random_id")
	}
	ctx, cancel := context.WithTimeout(ctx, roundTripTimeout)
	defer cancel()

	for {
		select {
		case <-g.inbox:
		default:
			goto sent
		}
	}
sent:
	_, err := g.api.MessagesSendMessage(ctx, &tg.MessagesSendMessageRequest{
		Peer:     g.peer,
		Message:  message,
		RandomID: randomID,
	})
	if err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case text := <-g.inbox:
		return text, nil
	}
}

func inputPeerFromResolved(r *tg.ContactsResolvedPeer) (tg.InputPeerClass, int64, error) {
	if r == nil {
		return nil, 0, fmt.Errorf("botfather_unexpected: empty resolve")
	}
	switch p := r.Peer.(type) {
	case *tg.PeerUser:
		for _, u := range r.Users {
			if user, ok := u.(*tg.User); ok && user.ID == p.UserID {
				return &tg.InputPeerUser{UserID: user.ID, AccessHash: user.AccessHash}, user.ID, nil
			}
		}
		return nil, 0, fmt.Errorf("botfather_unexpected: resolved user missing")
	default:
		return nil, 0, fmt.Errorf("botfather_unexpected: BotFather peer is not a user")
	}
}

func messageFromPeer(msg *tg.Message, peerID int64) bool {
	switch p := msg.PeerID.(type) {
	case *tg.PeerUser:
		return p.UserID == peerID
	default:
		return false
	}
}

func requireAPICredsLocal(c config.Creds) (int, string) {
	id := strings.TrimSpace(c.APIID)
	hash := strings.TrimSpace(c.APIHash)
	switch {
	case id == "" && hash == "":
		return 0, config.RefuseMissingCreds
	case id == "":
		return 0, config.RefuseMissingAPIID
	case hash == "":
		return 0, config.RefuseMissingAPIHash
	}
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return 0, config.RefuseMissingAPIID
	}
	return n, ""
}
