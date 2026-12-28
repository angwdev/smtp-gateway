// Package apitoken models bearer tokens for the HTTP API.
package apitoken

import (
	"regexp"
	"strings"
	"time"

	"github.com/angwdev/smtp-gateway/internal/domain/shared"
)

// Scope is what a token may do.
type Scope string

// Scopes. Write includes read.
const (
	ScopeRead  Scope = "read"
	ScopeWrite Scope = "write"
)

// Allows reports whether a principal holding s may do something that needs need.
func (s Scope) Allows(need Scope) bool {
	return s == ScopeWrite || (s == ScopeRead && need == ScopeRead)
}

// Token format: Prefix followed by SecretLength random characters.
const (
	Prefix       = "sgw_"
	SecretLength = 40
	hintLength   = 4
)

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,63}$`)

// Token is one API token. Only the hash of the secret is kept.
type Token struct {
	ID         int64
	Name       string
	Hash       string
	Hint       string // last characters of the secret, to tell tokens apart
	Scope      Scope
	CreatedAt  time.Time
	CreatedBy  string
	ExpiresAt  *time.Time
	LastUsedAt *time.Time
	LastUsedIP string
	RevokedAt  *time.Time

	CredentialID    *int64 // the login it sends email with, nil = cannot send
	CanCreateTokens bool   // may create short-lived read-only tokens
	ParentID        *int64 // the token that created this one
}

// Limits of the tokens a token can create.
const (
	MaxChildHours = 24
	MaxChildren   = 10 // active at the same time
)

// AllowAgent lets the token send email with a login, create tokens, or both.
// Only a read token qualifies: a write token can edit logins, and with that
// the limits of its own email.
func (t *Token) AllowAgent(credentialID *int64, createTokens bool) error {
	if t.Scope != ScopeRead && (credentialID != nil || createTokens) {
		return shared.Invalid("scope", "An agent that sends email or creates tokens must be read only.")
	}
	t.CredentialID, t.CanCreateTokens = credentialID, createTokens
	return nil
}

// NewChild returns a read-only token created by t. It cannot send email or
// create tokens, and it never outlives t.
func (t *Token) NewChild(name string, hours int, now time.Time) (*Token, string, error) {
	if !t.CanCreateTokens {
		return nil, "", shared.ErrForbidden
	}
	if hours < 1 || hours > MaxChildHours {
		return nil, "", shared.Invalid("hours", "Use 1 to 24 hours.")
	}
	expires := now.Add(time.Duration(hours) * time.Hour)
	if t.ExpiresAt != nil && t.ExpiresAt.Before(expires) {
		expires = *t.ExpiresAt
	}
	child, secret, err := New(name, ScopeRead, &expires, t.Name, now)
	if err != nil {
		return nil, "", err
	}
	id := t.ID
	child.ParentID = &id
	return child, secret, nil
}

// New validates the input and returns the token with its plaintext secret,
// which is shown once and never stored.
func New(name string, scope Scope, expiresAt *time.Time, createdBy string, now time.Time) (*Token, string, error) {
	// Names are trimmed before validation, so " lead" is accepted as "lead".
	name = strings.TrimSpace(name)
	if !nameRe.MatchString(name) {
		return nil, "", shared.Invalid("name", "Use 1-64 letters, digits, spaces or . _ -")
	}
	if scope != ScopeRead && scope != ScopeWrite {
		return nil, "", shared.Invalid("scope", "Choose read or write.")
	}
	if expiresAt != nil && !expiresAt.After(now) {
		return nil, "", shared.Invalid("expires_at", "Pick a date in the future.")
	}
	random, _ := shared.RandomString(SecretLength, shared.SecretAlphabet) // SecretLength and SecretAlphabet are fixed, valid constants: this call can only fail on bad input (tested directly in secret_test.go), which it never does here.
	secret := Prefix + random
	return &Token{
		Name: name, Hash: shared.HashSecret(secret), Hint: random[SecretLength-hintLength:],
		Scope: scope, CreatedAt: now, CreatedBy: createdBy, ExpiresAt: expiresAt,
	}, secret, nil
}

// Active reports whether the token may be used at now.
func (t *Token) Active(now time.Time) bool {
	return t.RevokedAt == nil && (t.ExpiresAt == nil || now.Before(*t.ExpiresAt))
}
