//go:build integration

package http

import (
	"context"
	"encoding/json"
	nethttp "net/http"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appcred "github.com/angwdev/smtp-gateway/internal/application/credential"
	appmsg "github.com/angwdev/smtp-gateway/internal/application/message"
	domainaudit "github.com/angwdev/smtp-gateway/internal/domain/audit"
	"github.com/angwdev/smtp-gateway/internal/domain/message"
)

type bearerTransport struct{ token string }

func (b bearerTransport) RoundTrip(r *nethttp.Request) (*nethttp.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return nethttp.DefaultTransport.RoundTrip(r)
}

func (e *env) token(name, scope string) string {
	e.t.Helper()
	resp, body := e.do(nethttp.MethodPost, "/api/v1/tokens", map[string]any{"name": name, "scope": scope}, nil)
	require.Equal(e.t, 201, resp.StatusCode, string(body))
	var out struct {
		Secret string `json:"secret"`
	}
	e.jsonInto(body, &out)
	return out.Secret
}

func (e *env) mcpClient(token string) *mcp.ClientSession {
	e.t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: e.panel.URL + "/mcp", HTTPClient: &nethttp.Client{Transport: bearerTransport{token}},
		DisableStandaloneSSE: true,
	}, nil)
	require.NoError(e.t, err)
	e.t.Cleanup(func() { _ = s.Close() })
	return s
}

func callTool(t *testing.T, s *mcp.ClientSession, name string, args, out any) *mcp.CallToolResult {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	if out != nil {
		require.False(t, res.IsError, "%s: %+v", name, res.Content)
		raw, err := json.Marshal(res.StructuredContent)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, out))
	}
	return res
}

func toolNames(t *testing.T, s *mcp.ClientSession) []string {
	t.Helper()
	res, err := s.ListTools(context.Background(), nil)
	require.NoError(t, err)
	names := make([]string, 0, len(res.Tools))
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	return names
}

func mcpEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t, nil)
	resp := e.login(map[string]any{"email": "admin@example.com", "email_verified": true, "name": "Ana"})
	require.Equal(t, 302, resp.StatusCode)
	return e
}

func TestMCPReadToken(t *testing.T) {
	e := mcpEnv(t)
	ctx := context.Background()
	cred, secret, err := e.creds.Create(ctx, appcred.CreateCommand{Username: "nextcloud", Enabled: true})
	require.NoError(t, err)
	for _, st := range []message.Status{message.StatusSent, message.StatusFailed, message.StatusSent} {
		require.NoError(t, e.msgs.Record(ctx, appmsg.RecordCommand{CredentialID: &cred.ID, Username: "nextcloud", MailFrom: "a@b.test",
			RcptTo: []string{"c@d.test"}, Status: st, Header: []byte("Subject: hi\r\nX-A: 1\r\n\r\n")}))
	}

	s := e.mcpClient(e.token("reader", "read"))
	assert.Equal(t, []string{"get_message", "get_overview", "list_audit_events", "list_logins", "list_messages"}, toolNames(t, s))

	type page struct {
		Items      []map[string]any `json:"items"`
		NextBefore *int64           `json:"next_before"`
	}
	var logins, failed, first, second page
	res := callTool(t, s, "list_logins", nil, &logins)
	require.Len(t, logins.Items, 1)
	assert.Equal(t, "nextcloud", logins.Items[0]["username"])
	raw, err := json.Marshal(res)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), secret)

	callTool(t, s, "list_messages", map[string]any{"status": "failed", "from": "2020-01-01T00:00:00Z"}, &failed)
	require.Len(t, failed.Items, 1)
	callTool(t, s, "list_messages", map[string]any{"limit": 2}, &first)
	require.NotNil(t, first.NextBefore)
	callTool(t, s, "list_messages", map[string]any{"limit": 2, "before": *first.NextBefore}, &second)
	assert.Len(t, second.Items, 1)
	assert.Nil(t, second.NextBefore)

	var detail map[string]any
	callTool(t, s, "get_message", map[string]any{"id": failed.Items[0]["id"]}, &detail)
	assert.Equal(t, "hi", detail["subject"])
	assert.Len(t, detail["headers"], 2)
	assert.NotContains(t, detail, "headers_raw")

	var overview struct {
		Counts map[string]int `json:"counts_24h"`
	}
	callTool(t, s, "get_overview", nil, &overview)
	assert.Equal(t, 1, overview.Counts["failed"])

	var events page
	callTool(t, s, "list_audit_events", map[string]any{"action": "credential."}, &events)
	assert.Len(t, events.Items, 1)

	for name, args := range map[string]map[string]any{
		"list_messages": {"status": "nope"}, "get_message": {"id": 999999}, "list_audit_events": {"result": "nope"},
	} {
		assert.True(t, callTool(t, s, name, args, nil).IsError, name)
	}
	for _, key := range []string{"from", "to"} {
		assert.True(t, callTool(t, s, "list_messages", map[string]any{key: "yesterday"}, nil).IsError)
		assert.True(t, callTool(t, s, "list_audit_events", map[string]any{key: "yesterday"}, nil).IsError)
	}

	// A tool outside the scope does not exist for this token.
	_, err = s.CallTool(ctx, &mcp.CallToolParams{Name: "set_login_enabled", Arguments: map[string]any{"id": cred.ID, "enabled": false}})
	require.Error(t, err)
	unchanged, err := e.creds.Get(ctx, cred.ID)
	require.NoError(t, err)
	assert.True(t, unchanged.Enabled)

	// Every call left a trace naming the token, the address and the tool.
	calls := e.auditByAction("api.call")
	refused := slices.IndexFunc(calls, func(ev *domainaudit.Event) bool { return strings.HasPrefix(ev.Detail, "MCP set_login_enabled") })
	require.GreaterOrEqual(t, refused, 0)
	assert.Equal(t, domainaudit.ResultError, calls[refused].Result)
	assert.Equal(t, "reader", calls[refused].Actor)
	assert.Equal(t, domainaudit.ActorToken, calls[refused].ActorType)
	assert.NotEmpty(t, calls[refused].IP)
	assert.True(t, slices.ContainsFunc(calls, func(ev *domainaudit.Event) bool {
		return strings.HasPrefix(ev.Detail, "MCP list_messages") && strings.Contains(ev.Detail, "failed") && ev.Result == domainaudit.ResultOK
	}))
}

func TestMCPWriteToken(t *testing.T) {
	e := mcpEnv(t)
	cred, _, err := e.creds.Create(context.Background(), appcred.CreateCommand{Username: "leaked", Enabled: true})
	require.NoError(t, err)

	s := e.mcpClient(e.token("operator", "write"))
	assert.Equal(t, []string{"get_message", "get_overview", "list_audit_events", "list_logins", "list_messages", "set_login_enabled", "test_upstream"}, toolNames(t, s))

	var after struct {
		Enabled bool `json:"enabled"`
	}
	callTool(t, s, "set_login_enabled", map[string]any{"id": cred.ID, "enabled": false}, &after)
	assert.False(t, after.Enabled)
	disabled := e.auditByAction("credential.disable")
	require.Len(t, disabled, 1)
	assert.Equal(t, "operator", disabled[0].Actor)
	assert.Empty(t, e.auditByAction("api.call"), "the specific event is enough")

	assert.True(t, callTool(t, s, "set_login_enabled", map[string]any{"id": 999, "enabled": false}, nil).IsError)

	var probe struct {
		OK bool `json:"ok"`
	}
	callTool(t, s, "test_upstream", nil, &probe)
	assert.False(t, probe.OK)
	assert.Len(t, e.auditByAction("upstream.test"), 1)
}

func TestMCPHidesInternalErrors(t *testing.T) {
	e := mcpEnv(t)
	s := e.mcpClient(e.token("reader", "read"))
	require.NoError(t, e.db.Write.Exec("DROP TABLE messages").Error)
	res := callTool(t, s, "list_messages", nil, nil)
	require.True(t, res.IsError)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	assert.Equal(t, "An internal error occurred.", text.Text)
}

func TestMCPAccess(t *testing.T) {
	e := mcpEnv(t) // the client's cookie jar now holds a signed-in session
	const ping = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	accept := map[string]string{"Accept": "application/json, text/event-stream"}

	resp, _ := e.doRaw(nethttp.MethodPost, "/mcp", ping, accept)
	assert.Equal(t, 401, resp.StatusCode, "a browser session must not reach the endpoint")
	assert.Equal(t, "Bearer", resp.Header.Get("WWW-Authenticate"))

	resp, _ = e.doRaw(nethttp.MethodPost, "/mcp", ping, map[string]string{"Accept": accept["Accept"], "Authorization": "Bearer "})
	assert.Equal(t, 401, resp.StatusCode, "an empty bearer must not fall back to the cookie")

	token := e.token("reader", "read")
	with := func(extra map[string]string) map[string]string {
		h := map[string]string{"Accept": accept["Accept"], "Authorization": "Bearer " + token}
		for k, v := range extra {
			h[k] = v
		}
		return h
	}
	resp, body := e.doRaw(nethttp.MethodPost, "/mcp", ping, with(nil))
	require.Equal(t, 200, resp.StatusCode, string(body))
	assert.Contains(t, resp.Header.Get("Content-Type"), "application/json")
	assert.Empty(t, resp.Header.Get("Mcp-Session-Id"))

	resp, _ = e.doRaw(nethttp.MethodPost, "/mcp", ping, with(map[string]string{"Origin": "https://evil.test"}))
	assert.Equal(t, 403, resp.StatusCode)

	// A reverse proxy on the same host connects over loopback but forwards
	// the public name.
	req, err := nethttp.NewRequest(nethttp.MethodPost, e.panel.URL+"/mcp", strings.NewReader(ping))
	require.NoError(t, err)
	req.Host = "smtp.example.com"
	req.Header.Set("Content-Type", "application/json")
	for k, v := range with(nil) {
		req.Header.Set(k, v)
	}
	resp, err = nethttp.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, 200, resp.StatusCode)

	resp, _ = e.doRaw(nethttp.MethodPost, "/mcp", `{"x":"`+strings.Repeat("a", maxBodyBytes)+`"}`, with(nil))
	assert.Equal(t, 413, resp.StatusCode)
	resp, _ = e.doRaw(nethttp.MethodGet, "/mcp", "", with(nil))
	assert.Equal(t, 405, resp.StatusCode)
}
