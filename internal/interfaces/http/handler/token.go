package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	apptoken "github.com/angwdev/smtp-gateway/internal/application/apitoken"
	appcred "github.com/angwdev/smtp-gateway/internal/application/credential"
	"github.com/angwdev/smtp-gateway/internal/domain/apitoken"
	"github.com/angwdev/smtp-gateway/internal/domain/shared"
	"github.com/angwdev/smtp-gateway/internal/interfaces/http/middleware"
)

// TokenHandler serves /api/v1/tokens.
type TokenHandler struct {
	uc    *apptoken.Handler
	creds *appcred.Handler
}

// NewTokenHandler returns the handler.
func NewTokenHandler(uc *apptoken.Handler, creds *appcred.Handler) *TokenHandler {
	return &TokenHandler{uc: uc, creds: creds}
}

// TokenCreateRequest is the body of POST /tokens.
type TokenCreateRequest struct {
	Name      string         `json:"name" binding:"required"`
	Scope     apitoken.Scope `json:"scope" binding:"required"`
	ExpiresAt *time.Time     `json:"expires_at"`
	// Email gives the token an address to send from, through a login that is
	// created with it.
	Email           *TokenEmailRequest `json:"email"`
	CanCreateTokens bool               `json:"can_create_tokens"`
}

// TokenEmailRequest is the address of an AI agent and its limits.
type TokenEmailRequest struct {
	Address     string   `json:"address"`
	Recipients  []string `json:"recipients"`
	RatePerHour int      `json:"rate_per_hour"`
}

// TokenSecretResponse carries a one-time secret next to its token.
type TokenSecretResponse struct {
	Token  TokenResponse `json:"token"`
	Secret string        `json:"secret"`
}

// List handles GET /tokens.
func (h *TokenHandler) List(c *gin.Context) {
	list, err := h.uc.List(c.Request.Context())
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	items := make([]TokenResponse, 0, len(list))
	for _, t := range list {
		items = append(items, fromToken(t))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// Create handles POST /tokens.
func (h *TokenHandler) Create(c *gin.Context) {
	var req TokenCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.Fail(c, err)
		return
	}
	t, secret, err := h.create(c.Request.Context(), &req, middleware.PrincipalOf(c).Email)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	middleware.MarkAudited(c) // defensive: /tokens is session-only, so no api.call row could be written anyway
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, TokenSecretResponse{Token: fromToken(t), Secret: secret})
}

func (h *TokenHandler) create(ctx context.Context, req *TokenCreateRequest, by string) (*apitoken.Token, string, error) {
	cmd := apptoken.CreateCommand{Name: req.Name, Scope: req.Scope, ExpiresAt: req.ExpiresAt, CreatedBy: by, CanCreateTokens: req.CanCreateTokens}
	if req.Email == nil {
		return h.uc.Create(ctx, cmd)
	}
	login, err := h.creds.CreateAgent(ctx, appcred.CreateAgentCommand{
		Address: req.Email.Address, Description: "Email of the AI agent " + req.Name,
		Recipients: req.Email.Recipients, RatePerHour: req.Email.RatePerHour, CreatedBy: by,
	})
	if errors.Is(err, shared.ErrConflict) {
		return nil, "", shared.Invalid("address", "A login with this address already exists. Delete it under Logins, or use another address.")
	}
	if err != nil {
		return nil, "", err
	}
	cmd.CredentialID = &login.ID
	t, secret, err := h.uc.Create(ctx, cmd)
	if err != nil {
		// Without its token the login is of no use to anyone.
		return nil, "", errors.Join(err, h.creds.Delete(ctx, login.ID))
	}
	return t, secret, nil
}

// Revoke handles DELETE /tokens/:id.
func (h *TokenHandler) Revoke(c *gin.Context) {
	id, err := pathID(c)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	if err := h.uc.Revoke(c.Request.Context(), id); err != nil {
		middleware.Fail(c, err)
		return
	}
	middleware.MarkAudited(c) // defensive: /tokens is session-only, so no api.call row could be written anyway
	c.Status(http.StatusNoContent)
}
