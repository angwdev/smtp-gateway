package middleware

import (
	"context"
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	appaudit "github.com/angwdev/smtp-gateway/internal/application/audit"
	"github.com/angwdev/smtp-gateway/internal/domain/apitoken"
	"github.com/angwdev/smtp-gateway/internal/domain/audit"
	"github.com/angwdev/smtp-gateway/internal/domain/shared"
)

// OAuth scopes, named after the service because an identity provider shares
// one list of scopes between all its applications.
const (
	OAuthScopeRead  = "smtp-gateway:read"
	OAuthScopeWrite = "smtp-gateway:write"
)

// Outcomes of an access token that is not simply invalid.
var (
	// ErrTokenExpired is routine: the client refreshes and tries again.
	ErrTokenExpired = errors.New("access token expired")
	// ErrNoScope is a valid token that was not granted any of our scopes.
	ErrNoScope = errors.New("access token has no scope for this service")
)

// NotAllowedError is a valid token of a person who may not use the gateway.
type NotAllowedError struct{ Actor, Reason string }

func (e *NotAllowedError) Error() string { return e.Actor + " is not allowed: " + e.Reason }

// AccessTokenVerifier checks an OAuth access token. An error that is none of
// the above and not shared.ErrUnauthorized means the check itself failed.
type AccessTokenVerifier interface {
	VerifyAccessToken(ctx context.Context, raw string) (*Principal, error)
}

// Challenge points clients at the OAuth metadata (RFC 9728) when they are
// answered 401.
func Challenge(metadataURL string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(keyChallenge, `Bearer resource_metadata="`+metadataURL+`"`)
		c.Next()
	}
}

func challengeOf(c *gin.Context) string {
	if v := c.GetString(keyChallenge); v != "" {
		return v
	}
	return "Bearer"
}

// BearerKind sends API tokens to one authenticator and every other bearer
// value to another. A nil one is turned off.
func BearerKind(apiToken, accessToken gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		next := accessToken
		if raw, _ := bearer(c.GetHeader("Authorization")); strings.HasPrefix(raw, apitoken.Prefix) {
			next = apiToken
		}
		if next == nil {
			Fail(c, shared.ErrUnauthorized)
			return
		}
		next(c)
	}
}

// AuthenticateOAuth accepts an access token from the identity provider.
func AuthenticateOAuth(tokens AccessTokenVerifier, auditor NoisyAuditor, fails FailCounter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, ip := c.Request.Context(), c.ClientIP()
		if fails.Blocked(ip) {
			Fail(c, shared.ErrRateLimited)
			return
		}
		meta := appaudit.Meta{Actor: "unknown token", ActorType: audit.ActorToken, IP: ip, UserAgent: c.Request.UserAgent(), RequestID: RequestIDOf(c)}
		refuse := func(detail string) {
			auditor.RecordNoisy(appaudit.WithMeta(ctx, meta), appaudit.Entry{
				Action: "token.auth_failed", TargetType: "token", Result: audit.ResultDenied, Detail: detail})
		}

		raw, _ := bearer(c.GetHeader("Authorization"))
		principal, err := tokens.VerifyAccessToken(ctx, raw)
		var notAllowed *NotAllowedError
		switch {
		case err == nil:
		case errors.Is(err, ErrTokenExpired):
			// Not counted as a failure: every client does this once per token
			// lifetime, and hosted assistants share a few addresses.
			Fail(c, shared.ErrUnauthorized)
			return
		case errors.Is(err, ErrNoScope):
			c.Header("WWW-Authenticate", challengeOf(c)+`, error="insufficient_scope", scope="`+OAuthScopeRead+`"`)
			refuse(err.Error())
			Fail(c, shared.ErrForbidden)
			return
		case errors.As(err, &notAllowed):
			meta.Actor, meta.ActorType = notAllowed.Actor, audit.ActorUser
			refuse(notAllowed.Reason)
			Fail(c, shared.ErrForbidden)
			return
		case errors.Is(err, shared.ErrUnauthorized):
			fails.Fail(ip)
			refuse(err.Error())
			Fail(c, err)
			return
		default:
			Fail(c, err)
			return
		}

		fails.Reset(ip)
		meta.Actor, meta.ActorType = principal.Email, audit.ActorUser
		c.Set(keyPrincipal, principal)
		c.Request = c.Request.WithContext(appaudit.WithMeta(ctx, meta))
		c.Next()
	}
}
