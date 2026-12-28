//go:build integration

package http

import (
	"context"
	nethttp "net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appcred "github.com/angwdev/smtp-gateway/internal/application/credential"
	"github.com/angwdev/smtp-gateway/internal/config"
	domainaudit "github.com/angwdev/smtp-gateway/internal/domain/audit"
)

const toolsList = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

func oauthEnv(t *testing.T, scope string, methods ...string) *env {
	t.Helper()
	return newEnv(t, func(c *config.Config) { c.MCPAuth, c.MCPOAuthScope = methods, scope })
}

// accessToken signs what the identity provider would issue for the MCP
// address, with claims replaced or (when nil) removed.
func (e *env) accessToken(claims map[string]any) string {
	full := map[string]any{"iss": e.idp.srv.URL, "aud": []string{"account", e.panel.URL + "/mcp"}, "sub": "u1",
		"email": "admin@example.com", "email_verified": true, "scope": "email smtp-gateway:read",
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix()}
	for k, v := range claims {
		full[k] = v
		if v == nil {
			delete(full, k)
		}
	}
	return e.idp.sign(full)
}

func (e *env) mcpPost(token string) *nethttp.Response {
	resp, _ := e.doRaw(nethttp.MethodPost, "/mcp", toolsList, map[string]string{
		"Accept": "application/json, text/event-stream", "Authorization": "Bearer " + token})
	return resp
}

func TestMCPOAuthDiscovery(t *testing.T) {
	e := oauthEnv(t, "write", "token", "oauth")
	metadata := e.panel.URL + "/.well-known/oauth-protected-resource/mcp"

	resp, _ := e.doRaw(nethttp.MethodPost, "/mcp", toolsList, nil)
	assert.Equal(t, 401, resp.StatusCode)
	assert.Equal(t, `Bearer resource_metadata="`+metadata+`"`, resp.Header.Get("WWW-Authenticate"))

	resp, body := e.do(nethttp.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil, nil)
	require.Equal(t, 200, resp.StatusCode)
	var doc struct {
		Resource string   `json:"resource"`
		Servers  []string `json:"authorization_servers"`
		Scopes   []string `json:"scopes_supported"`
	}
	e.jsonInto(body, &doc)
	assert.Equal(t, e.panel.URL+"/mcp", doc.Resource)
	assert.Equal(t, []string{e.idp.srv.URL}, doc.Servers)
	assert.Equal(t, []string{"smtp-gateway:read", "smtp-gateway:write"}, doc.Scopes)

	// The JSON API does not take part in OAuth.
	resp, _ = e.do(nethttp.MethodGet, "/api/v1/overview", nil, nil)
	assert.Equal(t, "Bearer", resp.Header.Get("WWW-Authenticate"))
	resp, _ = e.bearer(nethttp.MethodGet, "/api/v1/overview", e.accessToken(nil), nil)
	assert.Equal(t, 401, resp.StatusCode)
}

func TestMCPOAuthRead(t *testing.T) {
	// The token was granted write, the gateway allows OAuth to read only.
	e := oauthEnv(t, "read", "oauth")
	s := e.mcpClient(e.accessToken(map[string]any{"scope": "smtp-gateway:read smtp-gateway:write"}))
	assert.NotContains(t, toolNames(t, s), "set_login_enabled")
	callTool(t, s, "list_logins", nil, &struct{}{})
	calls := e.auditByAction("api.call")
	require.Len(t, calls, 1)
	assert.Equal(t, "admin@example.com", calls[0].Actor)
	assert.Equal(t, domainaudit.ActorUser, calls[0].ActorType)
}

func TestMCPOAuthWrite(t *testing.T) {
	e := oauthEnv(t, "write", "oauth")
	cred, _, err := e.creds.Create(context.Background(), appcred.CreateCommand{Username: "leaked", Enabled: true})
	require.NoError(t, err)
	assert.NotContains(t, toolNames(t, e.mcpClient(e.accessToken(nil))), "set_login_enabled", "granted read only")

	s := e.mcpClient(e.accessToken(map[string]any{"scope": "smtp-gateway:write"}))
	callTool(t, s, "set_login_enabled", map[string]any{"id": cred.ID, "enabled": false}, &struct{}{})
	events := e.auditByAction("credential.disable")
	require.Len(t, events, 1)
	assert.Equal(t, "admin@example.com", events[0].Actor)
}

func TestMCPOAuthRefusals(t *testing.T) {
	tests := map[string]struct {
		claims map[string]any
		status int
		actor  string // of the audit event, empty for none
	}{
		"other audience":   {map[string]any{"aud": "nextcloud"}, 401, "unknown token"},
		"id token":         {map[string]any{"aud": "panel"}, 401, "unknown token"},
		"no audience":      {map[string]any{"aud": nil}, 401, "unknown token"},
		"other issuer":     {map[string]any{"iss": "https://evil.test"}, 401, "unknown token"},
		"expired":          {map[string]any{"exp": time.Now().Add(-time.Minute).Unix()}, 401, ""},
		"no expiry":        {map[string]any{"exp": nil}, 401, ""},
		"other person":     {map[string]any{"email": "eve@example.com"}, 403, "eve@example.com"},
		"unverified email": {map[string]any{"email_verified": false}, 403, "admin@example.com"},
		"service account":  {map[string]any{"email": nil, "preferred_username": "service-account-x"}, 403, "service-account-x"},
		"no scope":         {map[string]any{"scope": "openid email"}, 403, "unknown token"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			e := oauthEnv(t, "write", "oauth")
			resp := e.mcpPost(e.accessToken(tc.claims))
			assert.Equal(t, tc.status, resp.StatusCode)
			events := e.auditByAction("token.auth_failed")
			if tc.actor == "" {
				assert.Empty(t, events)
				return
			}
			require.Len(t, events, 1)
			assert.Equal(t, tc.actor, events[0].Actor)
			assert.NotEmpty(t, events[0].Detail)
			if name == "no scope" {
				assert.Contains(t, resp.Header.Get("WWW-Authenticate"), `error="insufficient_scope"`)
			}
		})
	}

	t.Run("forged signature", func(t *testing.T) {
		e := oauthEnv(t, "write", "oauth")
		forged := newMockIDP(t).sign(map[string]any{"iss": e.idp.srv.URL, "aud": e.panel.URL + "/mcp", "email": "admin@example.com",
			"scope": "smtp-gateway:write", "exp": time.Now().Add(time.Minute).Unix()})
		assert.Equal(t, 401, e.mcpPost(forged).StatusCode)
		unsigned := "eyJhbGciOiJub25lIn0." + strings.Split(e.accessToken(nil), ".")[1] + "."
		assert.Equal(t, 401, e.mcpPost(unsigned).StatusCode)
	})
}

func TestMCPAuthMethods(t *testing.T) {
	for name, tc := range map[string]struct {
		methods       []string
		token, access int
	}{
		"token only": {[]string{"token"}, 200, 401},
		"oauth only": {[]string{"oauth"}, 401, 200},
		"both":       {[]string{"token", "oauth"}, 200, 200},
		"off":        {nil, 405, 405},
	} {
		t.Run(name, func(t *testing.T) {
			e := oauthEnv(t, "read", tc.methods...)
			require.Equal(t, 302, e.login(map[string]any{"email": "admin@example.com", "email_verified": true}).StatusCode)
			assert.Equal(t, tc.token, e.mcpPost(e.token("reader", "read")).StatusCode)
			assert.Equal(t, tc.access, e.mcpPost(e.accessToken(nil)).StatusCode)
		})
	}
}

// Clients refresh after a 401, so expired tokens must never lock an address
// out; bad ones must. An unreachable provider is nobody's failure.
func TestMCPOAuthLockout(t *testing.T) {
	e := oauthEnv(t, "read", "oauth")
	expired := e.accessToken(map[string]any{"exp": time.Now().Add(-time.Minute).Unix()})
	for range 10 {
		require.Equal(t, 401, e.mcpPost(expired).StatusCode)
	}
	require.Equal(t, 200, e.mcpPost(e.accessToken(nil)).StatusCode)
	for range 3 {
		require.Equal(t, 401, e.mcpPost("garbage").StatusCode)
	}
	assert.Equal(t, 429, e.mcpPost(e.accessToken(nil)).StatusCode)

	down := oauthEnv(t, "read", "oauth")
	token := down.accessToken(nil)
	down.idp.srv.Close()
	for range 5 {
		assert.Equal(t, 500, down.mcpPost(token).StatusCode)
	}
	assert.Empty(t, down.auditByAction("token.auth_failed"))
}
