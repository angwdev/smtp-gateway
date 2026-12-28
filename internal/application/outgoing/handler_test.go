package outgoing

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appmsg "github.com/angwdev/smtp-gateway/internal/application/message"
	"github.com/angwdev/smtp-gateway/internal/domain/credential"
	"github.com/angwdev/smtp-gateway/internal/domain/message"
	"github.com/angwdev/smtp-gateway/internal/domain/shared"
)

// fake is every dependency at once.
type fake struct {
	mu       sync.Mutex
	cred     *credential.Credential
	getErr   error
	countErr error
	sendErr  error
	recErr   error
	log      []appmsg.RecordCommand
	sent     [][]byte
	rcpts    []string
}

func (f *fake) Get(context.Context, int64) (*credential.Credential, error) { return f.cred, f.getErr }

//nolint:gocritic // hugeParam: matches the interface
func (f *fake) Record(_ context.Context, cmd appmsg.RecordCommand) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, cmd)
	return f.recErr
}

func (f *fake) CountSince(context.Context, int64, time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for i := range f.log {
		if f.log[i].Status != message.StatusRejected {
			n++
		}
	}
	return n, f.countErr
}

func (f *fake) Send(_ context.Context, _ string, rcpts []string, msg []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return "", f.sendErr
	}
	f.sent, f.rcpts = append(f.sent, msg), rcpts
	return "queued as 1", nil
}

func setup(t *testing.T) (*Handler, *fake) {
	t.Helper()
	cred, _, err := credential.New("agent@example.com", "", []string{"agent@example.com"}, []string{"@example.com"}, 3, true, "", time.Now())
	require.NoError(t, err)
	cred.ID = 5
	f := &fake{cred: cred}
	return NewHandler(f, f, f, slog.New(slog.DiscardHandler)), f
}

func email() Command {
	return Command{CredentialID: 5, Name: "Report agent", To: []string{"ana@example.com"}, Subject: "Weekly report", Text: "All good.", RemoteIP: "203.0.113.9"}
}

func TestSend(t *testing.T) {
	h, f := setup(t)
	cmd := email()
	cmd.To = []string{" ana@example.com ", "ANA@example.com"}
	cmd.Cc = []string{"bo@example.com"}
	cmd.Subject = strings.Repeat("Informe año ", 12)
	cmd.Text = "Hola Señor,\n.\nFrom: x\n" + strings.Repeat("long ", 300)
	res, err := h.Send(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, &Result{From: "agent@example.com", Recipients: []string{"ana@example.com", "bo@example.com"}, Reply: "queued as 1"}, res)

	require.Len(t, f.sent, 1)
	for _, line := range strings.Split(string(f.sent[0]), "\r\n") {
		assert.LessOrEqual(t, len(line), 998)
		assert.NotContains(t, line, "\n", "bare line feed")
	}
	m, err := mail.ReadMessage(bytes.NewReader(f.sent[0]))
	require.NoError(t, err)
	assert.Equal(t, `"Report agent" <agent@example.com>`, m.Header.Get("From"))
	to, err := m.Header.AddressList("To")
	require.NoError(t, err)
	assert.Len(t, to, 2)
	subject, err := (&mime.WordDecoder{}).DecodeHeader(m.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, strings.TrimSpace(cmd.Subject), subject)
	assert.Regexp(t, `^<\w{24}@example\.com>$`, m.Header.Get("Message-ID"))
	_, err = m.Header.Date()
	require.NoError(t, err)
	body, err := io.ReadAll(quotedprintable.NewReader(m.Body))
	require.NoError(t, err)
	assert.Equal(t, strings.TrimSpace(cmd.Text), strings.TrimSpace(strings.ReplaceAll(string(body), "\r\n", "\n")))

	require.Len(t, f.log, 1)
	got := f.log[0]
	assert.Equal(t, message.StatusSent, got.Status)
	assert.Equal(t, "queued as 1", got.Detail)
	assert.Equal(t, int64(len(f.sent[0])), got.Size)
	assert.Equal(t, "203.0.113.9", got.RemoteIP)
	assert.NotContains(t, string(got.Header), "Hola", "the text is not logged")
}

func TestSendRefusesBadInput(t *testing.T) {
	for name, tc := range map[string]struct {
		field  string
		change func(*Command)
	}{
		"nobody":            {"to", func(c *Command) { c.To = nil }},
		"display name":      {"to", func(c *Command) { c.To = []string{"Ana <ana@example.com>"} }},
		"header in address": {"to", func(c *Command) { c.Cc = []string{"ana@example.com\r\nBcc: x@evil.test"} }},
		"too many": {"to", func(c *Command) {
			c.To = strings.Split("abcdefghijk", "")
			for i := range c.To {
				c.To[i] += "@example.com"
			}
		}},
		"no subject":        {"subject", func(c *Command) { c.Subject = " " }},
		"header in subject": {"subject", func(c *Command) { c.Subject = "hi\r\nBcc: x@evil.test" }},
		"long subject":      {"subject", func(c *Command) { c.Subject = strings.Repeat("a", 201) }},
		"no text":           {"text", func(c *Command) { c.Text = "\n" }},
	} {
		t.Run(name, func(t *testing.T) {
			h, f := setup(t)
			cmd := email()
			tc.change(&cmd)
			_, err := h.Send(context.Background(), cmd)
			var ve *shared.ValidationError
			require.ErrorAs(t, err, &ve)
			assert.Equal(t, tc.field, ve.Field)
			assert.Empty(t, f.sent)
		})
	}
}

func TestSendKeepsTheLimitsOfTheLogin(t *testing.T) {
	ctx := context.Background()
	h, f := setup(t)
	cmd := email()
	cmd.Cc = []string{"stranger@evil.test"}
	_, err := h.Send(ctx, cmd)
	require.ErrorContains(t, err, "stranger@evil.test")
	require.Len(t, f.log, 1)
	assert.Equal(t, message.StatusRejected, f.log[0].Status)

	// Parallel calls must not slip past the limit of 3 together.
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { _, _ = h.Send(ctx, email()) })
	}
	wg.Wait()
	assert.Len(t, f.sent, 3)
	_, err = h.Send(ctx, email())
	require.ErrorContains(t, err, "3 emails per hour")

	s, err := h.Sender(ctx, 5)
	require.NoError(t, err)
	assert.Equal(t, &Sender{Address: "agent@example.com", AllowedRecipients: []string{"@example.com"}, RatePerHour: 3, UsedLastHour: 3, Enabled: true}, s)

	f.cred.Enabled = false
	_, err = h.Send(ctx, email())
	require.ErrorContains(t, err, "turned off")

	f.cred.Enabled, f.cred.AllowedRecipients = true, nil
	_, err = h.Send(ctx, email())
	require.Error(t, err, "an emptied list must not mean anyone")
	_, err = h.Sender(ctx, 5)
	require.Error(t, err)
}

func TestSendFailures(t *testing.T) {
	ctx := context.Background()

	h, f := setup(t)
	f.sendErr, f.recErr = assert.AnError, assert.AnError
	_, err := h.Send(ctx, email())
	require.ErrorContains(t, err, "Sending failed")
	require.Len(t, f.log, 1)
	assert.Equal(t, message.StatusFailed, f.log[0].Status)

	h, f = setup(t)
	f.countErr = assert.AnError
	_, err = h.Send(ctx, email())
	require.ErrorIs(t, err, assert.AnError)
	_, err = h.Sender(ctx, 5)
	require.ErrorIs(t, err, assert.AnError)

	h, f = setup(t)
	f.getErr = shared.ErrNotFound
	_, err = h.Send(ctx, email())
	require.ErrorIs(t, err, shared.ErrNotFound)
	_, err = h.Sender(ctx, 5)
	require.ErrorIs(t, err, shared.ErrNotFound)

	h, _ = setup(t)
	h.slot <- struct{}{} // another message is on its way
	gone, cancel := context.WithCancel(ctx)
	cancel()
	_, err = h.Send(gone, email())
	require.ErrorIs(t, err, shared.ErrRateLimited)
}
