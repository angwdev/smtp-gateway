//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	nethttp "net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	gosmtp "github.com/emersion/go-smtp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/angwdev/smtp-gateway/internal/config"
	"github.com/angwdev/smtp-gateway/internal/domain/message"
)

// mailServer is an upstream server that keeps what it receives and does not
// know nobody@example.com.
type mailServer struct {
	mu   sync.Mutex
	mail []string
}

func (m *mailServer) NewSession(*gosmtp.Conn) (gosmtp.Session, error) { return m, nil }
func (m *mailServer) AuthMechanisms() []string                        { return nil }
func (m *mailServer) Auth(string) (sasl.Server, error)                { return nil, gosmtp.ErrAuthUnsupported }
func (m *mailServer) Mail(string, *gosmtp.MailOptions) error          { return nil }
func (m *mailServer) Rcpt(to string, _ *gosmtp.RcptOptions) error {
	if to == "nobody@example.com" {
		return &gosmtp.SMTPError{Code: 550, EnhancedCode: gosmtp.EnhancedCode{5, 1, 1}, Message: "No such user here"}
	}
	return nil
}
func (m *mailServer) Data(r io.Reader) error {
	b, err := io.ReadAll(r)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mail = append(m.mail, string(b))
	return err
}
func (m *mailServer) Reset()        {}
func (m *mailServer) Logout() error { return nil }

func agentEnv(t *testing.T) (*env, *mailServer) {
	t.Helper()
	server := &mailServer{}
	srv := gosmtp.NewServer(server)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go srv.Serve(ln) //nolint:errcheck // ends with Close below
	t.Cleanup(func() { _ = srv.Close() })
	e := newEnv(t, func(c *config.Config) {
		c.Upstream = config.Upstream{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, TLSMode: "none", HeloName: "gw.test", Timeout: 5 * time.Second}
	})
	require.Equal(t, 302, e.login(map[string]any{"email": "admin@example.com", "email_verified": true, "name": "Ana"}).StatusCode)
	return e, server
}

func agentBody(name string) map[string]any {
	return map[string]any{"name": name, "scope": "read", "can_create_tokens": true,
		"email": map[string]any{"address": "agent@example.com", "recipients": []string{"@example.com"}, "rate_per_hour": 2}}
}

type createdToken struct {
	Token struct {
		ID           int64  `json:"id"`
		CredentialID *int64 `json:"credential_id"`
	} `json:"token"`
	Secret string `json:"secret"`
}

func (e *env) agent() createdToken {
	e.t.Helper()
	resp, body := e.do(nethttp.MethodPost, "/api/v1/tokens", agentBody("report-agent"), nil)
	require.Equal(e.t, 201, resp.StatusCode, string(body))
	var out createdToken
	e.jsonInto(body, &out)
	require.NotNil(e.t, out.Token.CredentialID)
	return out
}

func toolError(t *testing.T, s *mcp.ClientSession, name string, args any) string {
	t.Helper()
	res := callTool(t, s, name, args, nil)
	require.True(t, res.IsError)
	return res.Content[0].(*mcp.TextContent).Text
}

func TestAgentSendsEmail(t *testing.T) {
	e, server := agentEnv(t)
	agent := e.agent()
	s := e.mcpClient(agent.Secret)
	assert.Equal(t, []string{"create_token", "get_message", "get_my_email", "get_overview", "list_audit_events", "list_logins", "list_messages", "send_email"}, toolNames(t, s))

	mailArgs := func(to string) map[string]any {
		return map[string]any{"to": []string{to}, "subject": "Weekly report", "text": "private words"}
	}
	var sent struct {
		From string `json:"from"`
	}
	callTool(t, s, "send_email", mailArgs("ana@example.com"), &sent)
	assert.Equal(t, "agent@example.com", sent.From)
	require.Len(t, server.mail, 1)
	assert.Contains(t, server.mail[0], "private words")

	assert.Contains(t, toolError(t, s, "send_email", mailArgs("x@evil.test")), "x@evil.test is not on the list")
	assert.Contains(t, toolError(t, s, "send_email", mailArgs("nobody@example.com")), "No such user here")
	assert.Contains(t, toolError(t, s, "send_email", mailArgs("ana@example.com")), "2 emails per hour")
	assert.Len(t, server.mail, 1)

	var me struct {
		Address string `json:"address"`
		Used    int    `json:"used_last_hour"`
	}
	callTool(t, s, "get_my_email", nil, &me)
	assert.Equal(t, "agent@example.com", me.Address)
	assert.Equal(t, 2, me.Used)

	log, _, err := e.msgs.List(context.Background(), message.Filter{})
	require.NoError(t, err)
	require.Len(t, log, 4)
	assert.Equal(t, "Weekly report", log[3].Subject)
	assert.Equal(t, "agent@example.com", log[3].Username)
	for _, call := range e.auditByAction("api.call") {
		assert.NotContains(t, call.Detail, "private words")
	}

	// Its own limits are out of reach through the API too.
	resp, _ := e.bearer(nethttp.MethodPatch, "/api/v1/credentials/1", agent.Secret, map[string]any{"allowed_recipients": []string{"*"}})
	assert.Equal(t, 403, resp.StatusCode)

	require.NoError(t, e.creds.Delete(context.Background(), *agent.Token.CredentialID))
	assert.NotContains(t, toolNames(t, e.mcpClient(agent.Secret)), "send_email")
}

func TestAgentCreatesTokens(t *testing.T) {
	e, _ := agentEnv(t)
	agent := e.agent()
	s := e.mcpClient(agent.Secret)
	var child struct {
		Token struct {
			ExpiresAt time.Time `json:"expires_at"`
			CreatedBy string    `json:"created_by"`
		} `json:"token"`
		Secret string `json:"secret"`
	}
	callTool(t, s, "create_token", map[string]any{"name": "script"}, &child)
	assert.WithinDuration(t, time.Now().Add(24*time.Hour), child.Token.ExpiresAt, time.Minute)
	assert.Equal(t, "report-agent", child.Token.CreatedBy)
	assert.Contains(t, toolError(t, s, "create_token", map[string]any{"name": "other", "hours": 25}), "1 to 24")
	assert.Contains(t, toolError(t, s, "create_token", map[string]any{"name": "script"}), "already taken")
	created := e.auditByAction("token.create")
	require.Len(t, created, 2)
	assert.NotContains(t, created[0].Detail+created[1].Detail, child.Secret)

	names := toolNames(t, e.mcpClient(child.Secret))
	assert.NotContains(t, names, "create_token")
	assert.NotContains(t, names, "send_email")

	resp, _ := e.do(nethttp.MethodDelete, "/api/v1/tokens/1", nil, nil)
	require.Equal(t, 204, resp.StatusCode)
	resp, _ = e.bearer(nethttp.MethodGet, "/api/v1/overview", child.Secret, nil)
	assert.Equal(t, 401, resp.StatusCode, "revoking the agent stops what it created")
}

func TestCreateAgentIsAllOrNothing(t *testing.T) {
	e, _ := agentEnv(t)
	e.agent()
	fail := func(status int, field string, change func(body, email map[string]any)) {
		t.Helper()
		body := agentBody("second")
		mail := body["email"].(map[string]any)
		mail["address"] = "second@example.com"
		change(body, mail)
		resp, raw := e.do(nethttp.MethodPost, "/api/v1/tokens", body, nil)
		assert.Equal(t, status, resp.StatusCode, string(raw))
		if field != "" {
			assert.Contains(t, string(raw), `"field":"`+field+`"`)
		}
		logins, err := e.creds.List(context.Background())
		require.NoError(t, err)
		assert.Len(t, logins, 1, "no login may be left behind")
	}
	fail(400, "address", func(_, m map[string]any) { m["address"] = "agent@example.com" })
	fail(400, "recipients", func(_, m map[string]any) { m["recipients"] = []string{} })
	fail(400, "rate_per_hour", func(_, m map[string]any) { m["rate_per_hour"] = 0 })
	fail(400, "scope", func(b, _ map[string]any) { b["scope"] = "write" })
	fail(409, "", func(b, _ map[string]any) { b["name"] = "report-agent" })
}

func TestMCPToolList(t *testing.T) {
	e, _ := agentEnv(t)
	resp, body := e.do(nethttp.MethodGet, "/api/v1/mcp/tools", nil, nil)
	require.Equal(t, 200, resp.StatusCode)
	var list struct {
		Items []struct {
			Name        string `json:"name"`
			Access      string `json:"access"`
			Description string `json:"description"`
			InputSchema struct {
				Properties map[string]struct {
					Description string `json:"description"`
				} `json:"properties"`
			} `json:"input_schema"`
		} `json:"items"`
	}
	e.jsonInto(body, &list)
	access := map[string]string{}
	for _, tool := range list.Items {
		access[tool.Name] = tool.Access
		assert.NotEmpty(t, tool.Description, tool.Name)
		for name, p := range tool.InputSchema.Properties {
			assert.NotEmpty(t, p.Description, tool.Name+"."+name)
		}
	}
	assert.Len(t, access, 10)

	// The UI's tests and screenshots use a copy of this list.
	const golden = "../../../ui/src/test/mcp-tools.json"
	var pretty bytes.Buffer
	require.NoError(t, json.Indent(&pretty, body, "", "  "))
	pretty.WriteByte('\n')
	if os.Getenv("UPDATE_GOLDEN") != "" {
		require.NoError(t, os.WriteFile(golden, pretty.Bytes(), 0o600))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.JSONEq(t, string(want), string(body), "run this test with UPDATE_GOLDEN=1")
	assert.Equal(t, "read", access["list_messages"])
	assert.Equal(t, "write", access["set_login_enabled"])
	assert.Equal(t, "send_email", access["send_email"])
	assert.Equal(t, "create_tokens", access["create_token"])
}
