// Package outgoing sends the email an AI agent writes. The limits of the
// agent's login apply here as they do on the SMTP listener.
package outgoing

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"

	appmsg "github.com/angwdev/smtp-gateway/internal/application/message"
	"github.com/angwdev/smtp-gateway/internal/domain/credential"
	"github.com/angwdev/smtp-gateway/internal/domain/message"
	"github.com/angwdev/smtp-gateway/internal/domain/shared"
)

const (
	maxRecipients = 10
	maxSubject    = 200 // characters
	// sendTimeout stays under the HTTP server's 60-second write timeout, so
	// the agent gets an answer instead of a dropped connection it would retry.
	sendTimeout   = 45 * time.Second
	recordTimeout = 5 * time.Second
)

// Credentials is what sending needs from the credential use cases.
type Credentials interface {
	Get(ctx context.Context, id int64) (*credential.Credential, error)
}

// Messages is what it needs from the message log.
type Messages interface {
	Record(ctx context.Context, cmd appmsg.RecordCommand) error
	CountSince(ctx context.Context, credentialID int64, since time.Time) (int, error)
}

// Transport hands a complete message to the upstream server.
type Transport interface {
	Send(ctx context.Context, from string, rcpts []string, msg []byte) (reply string, err error)
}

// Command is one email to send.
type Command struct {
	CredentialID int64
	Name         string // display name next to the address
	To, Cc       []string
	Subject      string
	Text         string
	RemoteIP     string
}

// Result is what was sent.
type Result struct {
	From       string
	Recipients []string
	Reply      string // of the upstream server
}

// Sender describes what an agent may send.
type Sender struct {
	Address           string
	AllowedRecipients []string
	RatePerHour       int
	UsedLastHour      int
	Enabled           bool
}

// Handler implements the use cases.
type Handler struct {
	creds     Credentials
	msgs      Messages
	transport Transport
	log       *slog.Logger
	now       func() time.Time
	// slot lets one message through at a time. Without it, parallel calls
	// would all pass the hourly limit before any of them is counted.
	slot chan struct{}
}

// NewHandler wires the use cases.
func NewHandler(creds Credentials, msgs Messages, transport Transport, log *slog.Logger) *Handler {
	return &Handler{creds: creds, msgs: msgs, transport: transport, log: log, now: time.Now, slot: make(chan struct{}, 1)}
}

// Sender returns the address and limits behind a login.
func (h *Handler) Sender(ctx context.Context, credentialID int64) (*Sender, error) {
	cred, err := h.creds.Get(ctx, credentialID)
	if err != nil {
		return nil, err
	}
	from, err := cred.AgentSender()
	if err != nil {
		return nil, err
	}
	used, err := h.used(ctx, credentialID)
	if err != nil {
		return nil, err
	}
	return &Sender{Address: from, AllowedRecipients: cred.AllowedRecipients, RatePerHour: cred.RatePerHour, UsedLastHour: used, Enabled: cred.Enabled}, nil
}

func (h *Handler) used(ctx context.Context, credentialID int64) (int, error) {
	return h.msgs.CountSince(ctx, credentialID, h.now().Add(-time.Hour))
}

// Send checks the login's limits, sends the message and logs the attempt.
//
//nolint:gocritic // hugeParam: same value API as the other use cases
func (h *Handler) Send(ctx context.Context, cmd Command) (*Result, error) {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	select {
	case h.slot <- struct{}{}:
		defer func() { <-h.slot }()
	case <-ctx.Done():
		return nil, shared.ErrRateLimited
	}

	cred, err := h.creds.Get(ctx, cmd.CredentialID)
	if err != nil {
		return nil, err
	}
	if !cred.Enabled {
		return nil, shared.Invalid("login", "The login of this agent is turned off.")
	}
	from, err := cred.AgentSender()
	if err != nil {
		return nil, err
	}
	rcpts, err := normalize(&cmd)
	if err != nil {
		return nil, err
	}

	attempt := appmsg.RecordCommand{CredentialID: &cred.ID, Username: cred.Username, RemoteIP: cmd.RemoteIP, MailFrom: from, RcptTo: rcpts}
	for _, r := range rcpts {
		if !cred.AllowedRecipients.Allows(r) {
			h.record(ctx, attempt, message.StatusRejected, "recipient "+r+" not allowed for this credential")
			return nil, shared.Invalid("to", r+" is not on the list of addresses this agent may write to.")
		}
	}
	used, err := h.used(ctx, cred.ID)
	if err != nil {
		return nil, err
	}
	if used >= cred.RatePerHour {
		h.record(ctx, attempt, message.StatusRejected, "hourly rate limit reached")
		return nil, shared.Invalid("rate_per_hour", fmt.Sprintf("The limit of %d emails per hour is reached. Try again later.", cred.RatePerHour))
	}

	header, body := compose(from, &cmd, h.now())
	attempt.Header, attempt.Size = header, int64(len(header)+len(body))
	reply, err := h.transport.Send(ctx, from, rcpts, slices.Concat(header, body))
	if err != nil {
		h.record(ctx, attempt, message.StatusFailed, "upstream: "+err.Error())
		return nil, shared.Invalid("upstream", "Sending failed: "+err.Error())
	}
	h.record(ctx, attempt, message.StatusSent, reply)
	return &Result{From: from, Recipients: rcpts, Reply: reply}, nil
}

// normalize validates what the agent wrote and returns every recipient once.
func normalize(cmd *Command) ([]string, error) {
	if len(cmd.To) == 0 {
		return nil, shared.Invalid("to", "Enter at least one recipient.")
	}
	var rcpts []string
	for _, list := range [][]string{cmd.To, cmd.Cc} {
		for i, a := range list {
			a = strings.TrimSpace(a)
			if !shared.IsAddress(a) {
				return nil, shared.Invalid("to", fmt.Sprintf("%q is not a plain address such as ana@example.com.", a))
			}
			list[i] = a
			if !slices.ContainsFunc(rcpts, func(r string) bool { return strings.EqualFold(r, a) }) {
				rcpts = append(rcpts, a)
			}
		}
	}
	if len(rcpts) > maxRecipients {
		return nil, shared.Invalid("to", "Use at most 10 recipients.")
	}
	cmd.Subject = strings.TrimSpace(cmd.Subject)
	switch {
	case cmd.Subject == "":
		return nil, shared.Invalid("subject", "Enter a subject.")
	case len([]rune(cmd.Subject)) > maxSubject:
		return nil, shared.Invalid("subject", "Keep the subject under 200 characters.")
	case strings.ContainsFunc(cmd.Subject, unicode.IsControl):
		return nil, shared.Invalid("subject", "Write the subject on one line.")
	case strings.TrimSpace(cmd.Text) == "":
		return nil, shared.Invalid("text", "Enter a message.")
	}
	return rcpts, nil
}

//nolint:gocritic // hugeParam: the copy lets each outcome fill its own fields
func (h *Handler) record(ctx context.Context, cmd appmsg.RecordCommand, status message.Status, detail string) {
	cmd.Status, cmd.Detail = status, detail
	// The attempt is logged even when the agent has hung up: the hourly limit
	// counts these rows.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	if err := h.msgs.Record(ctx, cmd); err != nil {
		h.log.Error("log message", "err", err)
	}
}
