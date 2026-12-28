// Package credential holds the use cases for SMTP logins.
package credential

// CreateCommand creates a credential.
type CreateCommand struct {
	Username          string
	Description       string
	AllowedSenders    []string
	AllowedRecipients []string
	RatePerHour       int
	Enabled           bool
	CreatedBy         string
}

// CreateAgentCommand creates the credential an AI agent sends email with. The
// address is both its username and its only sender.
type CreateAgentCommand struct {
	Address     string
	Description string
	Recipients  []string
	RatePerHour int
	CreatedBy   string
}

// UpdateCommand changes a credential. Nil fields are left alone.
type UpdateCommand struct {
	ID                int64
	Description       *string
	AllowedSenders    *[]string
	AllowedRecipients *[]string
	RatePerHour       *int
	Enabled           *bool
}

// AuthenticateCommand checks an SMTP login.
type AuthenticateCommand struct {
	Username string
	Password string
	IP       string
}
