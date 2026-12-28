package outgoing

import (
	"bytes"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"time"

	"github.com/angwdev/smtp-gateway/internal/domain/shared"
)

// compose returns a plain-text message as its header block, blank line
// included, and its body. Every value was validated before: addresses are
// plain ASCII and the subject has no control characters, so nothing can add
// a header of its own.
func compose(from string, cmd *Command, now time.Time) (header, body []byte) {
	id, _ := shared.RandomString(24, shared.SecretAlphabet) // fixed, valid arguments: cannot fail
	domain := from[strings.LastIndexByte(from, '@')+1:]

	var h bytes.Buffer
	field := func(name, value string) { h.WriteString(name + ": " + value + "\r\n") }
	sender := mail.Address{Name: cmd.Name, Address: from}
	field("From", sender.String())
	field("To", strings.Join(cmd.To, ",\r\n "))
	if len(cmd.Cc) > 0 {
		field("Cc", strings.Join(cmd.Cc, ",\r\n "))
	}
	// An encoded subject is a row of encoded words; fold between them.
	field("Subject", strings.ReplaceAll(mime.QEncoding.Encode("utf-8", cmd.Subject), "?= =?", "?=\r\n =?"))
	field("Date", now.Format(time.RFC1123Z))
	field("Message-ID", "<"+id+"@"+domain+">")
	field("MIME-Version", "1.0")
	field("Content-Type", "text/plain; charset=utf-8")
	field("Content-Transfer-Encoding", "quoted-printable")
	field("Auto-Submitted", "auto-generated") // RFC 3834: keeps out-of-office replies away
	h.WriteString("\r\n")

	var b bytes.Buffer
	w := quotedprintable.NewWriter(&b)
	_, _ = w.Write([]byte(strings.TrimRight(cmd.Text, "\r\n") + "\n")) // a bytes.Buffer does not fail
	_ = w.Close()
	return h.Bytes(), b.Bytes()
}
