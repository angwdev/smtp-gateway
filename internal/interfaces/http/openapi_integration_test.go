//go:build integration

package http

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/angwdev/smtp-gateway/api"
)

// TestEveryRouteIsDocumented keeps api/openapi.yaml honest: every /api/v1
// route the router actually registers must appear in the document, and the
// document must not grow stale entries for routes that no longer exist.
func TestEveryRouteIsDocumented(t *testing.T) {
	e := newEnv(t, nil)
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	require.NoError(t, yaml.Unmarshal(api.Spec, &doc))
	re := regexp.MustCompile(`:(\w+)`)
	for _, route := range e.engine.Routes() {
		if !strings.HasPrefix(route.Path, "/api/v1/") || route.Path == "/api/v1/openapi.yaml" {
			continue
		}
		p := re.ReplaceAllString(strings.TrimPrefix(route.Path, "/api/v1"), "{$1}")
		ops, ok := doc.Paths[p]
		require.True(t, ok, "path %s is not in api/openapi.yaml", p)
		_, ok = ops[strings.ToLower(route.Method)]
		assert.True(t, ok, "%s %s is not in api/openapi.yaml", route.Method, p)
	}
	assert.Len(t, doc.Paths, 14, "remove paths from the document when routes go away")
}

// TestDocumentedScopesAreEnforced calls every documented operation with a
// read token and a write token: 403 exactly when x-scope asks for more.
func TestDocumentedScopesAreEnforced(t *testing.T) {
	e := mcpEnv(t)
	tokens := map[string]string{"read": e.token("reader", "read"), "write": e.token("operator", "write")}
	refused := map[string][]string{"read": {"write", "session"}, "write": {"session"}}

	var doc struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	require.NoError(t, yaml.Unmarshal(api.Spec, &doc))
	for path, item := range doc.Paths {
		for method, node := range item {
			var op struct {
				Scope    string `yaml:"x-scope"`
				Security []any  `yaml:"security"`
			}
			if method == "parameters" {
				continue
			}
			require.NoError(t, node.Decode(&op))
			if op.Scope == "" {
				assert.NotNil(t, op.Security, "%s %s needs x-scope, or security: [] when it is public", method, path)
				continue
			}
			for kind, token := range tokens {
				url := "/api/v1" + strings.ReplaceAll(path, "{id}", "999999")
				resp, _ := e.bearer(strings.ToUpper(method), url, token, nil)
				assert.Equal(t, slices.Contains(refused[kind], op.Scope), resp.StatusCode == 403,
					"%s %s with a %s token answered %d, x-scope is %s", method, path, kind, resp.StatusCode, op.Scope)
			}
		}
	}
}

func TestOpenAPIAsJSON(t *testing.T) {
	e := newEnv(t, nil)
	resp, body := e.do("GET", "/api/v1/openapi.json", nil, nil)
	require.Equal(t, 200, resp.StatusCode)
	var doc struct {
		OpenAPI string `json:"openapi"`
	}
	e.jsonInto(body, &doc)
	assert.Equal(t, "3.1.0", doc.OpenAPI)
}
