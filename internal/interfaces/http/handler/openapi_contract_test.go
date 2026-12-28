package handler

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/angwdev/smtp-gateway/api"
	"github.com/angwdev/smtp-gateway/pkg/response"
)

type specSchema struct {
	Ref                  string                 `json:"$ref"`
	Type                 any                    `json:"type"`
	Properties           map[string]*specSchema `json:"properties"`
	Required             []string               `json:"required"`
	Items                *specSchema            `json:"items"`
	AllOf                []*specSchema          `json:"allOf"`
	AnyOf                []*specSchema          `json:"anyOf"`
	AdditionalProperties any                    `json:"additionalProperties"`
}

type specDoc struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas map[string]*specSchema `json:"schemas"`
	} `json:"components"`
}

func loadSpec(t *testing.T) *specDoc {
	t.Helper()
	raw, err := api.JSON()
	require.NoError(t, err)
	var doc specDoc
	require.NoError(t, json.Unmarshal(raw, &doc))
	return &doc
}

// flatten resolves $ref, merges allOf and unwraps "anyOf: [X, null]".
func (d *specDoc) flatten(t *testing.T, s *specSchema) (out *specSchema, nullable bool) {
	t.Helper()
	if s.Ref != "" {
		target := d.Components.Schemas[strings.TrimPrefix(s.Ref, "#/components/schemas/")]
		require.NotNil(t, target, "unresolved %s", s.Ref)
		return d.flatten(t, target)
	}
	if len(s.AnyOf) == 2 && s.AnyOf[1].Type == "null" {
		inner, _ := d.flatten(t, s.AnyOf[0])
		return inner, true
	}
	if types, ok := s.Type.([]any); ok {
		nullable = slices.Contains(types, any("null"))
	}
	if len(s.AllOf) == 0 {
		return s, nullable
	}
	merged := &specSchema{Type: "object", Properties: map[string]*specSchema{}}
	for _, part := range s.AllOf {
		p, _ := d.flatten(t, part)
		for name, prop := range p.Properties {
			merged.Properties[name] = prop
		}
		merged.Required = append(merged.Required, p.Required...)
	}
	return merged, false
}

type goField struct {
	typ      reflect.Type
	optional bool
}

func jsonFields(typ reflect.Type) map[string]goField {
	out := map[string]goField{}
	for i := range typ.NumField() {
		f := typ.Field(i)
		if f.Anonymous {
			for name, inner := range jsonFields(f.Type) {
				out[name] = inner
			}
			continue
		}
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		out[name] = goField{typ: f.Type, optional: strings.Contains(opts, "omitempty")}
	}
	return out
}

// compare checks one documented schema against the Go type that is encoded.
// Requests differ from responses: a pointer means "may be left out" there,
// not "may be null".
func (d *specDoc) compare(t *testing.T, path string, s *specSchema, typ reflect.Type, request bool) {
	t.Helper()
	s, nullable := d.flatten(t, s)
	if typ.Kind() == reflect.Pointer {
		if !request {
			assert.True(t, nullable, "%s can be null, the document says it cannot", path)
		}
		typ = typ.Elem()
	} else {
		assert.False(t, nullable, "%s is never null, the document says it can be", path)
	}
	switch {
	case typ == reflect.TypeFor[time.Time]() || typ.Kind() == reflect.Interface:
	case typ.Kind() == reflect.Slice:
		require.NotNil(t, s.Items, "%s is a list, the document says it is not", path)
		d.compare(t, path+"[]", s.Items, typ.Elem(), request)
	case typ.Kind() == reflect.Struct:
		fields := jsonFields(typ)
		for name, f := range fields {
			prop, ok := s.Properties[name]
			if !assert.True(t, ok, "%s.%s is not in the document", path, name) {
				continue
			}
			if !request {
				assert.Equal(t, !f.optional, slices.Contains(s.Required, name), "%s.%s required", path, name)
			}
			d.compare(t, path+"."+name, prop, f.typ, request)
		}
		for name := range s.Properties {
			assert.Contains(t, fields, name, "%s.%s is documented but does not exist", path, name)
		}
	}
}

func TestDocumentMatchesTheEncodedTypes(t *testing.T) {
	doc := loadSpec(t)
	for name, typ := range map[string]reflect.Type{
		"Error": reflect.TypeFor[response.ErrorResponse](), "Message": reflect.TypeFor[MessageResponse](),
		"MessageDetail": reflect.TypeFor[MessageDetailResponse](), "Credential": reflect.TypeFor[CredentialResponse](),
		"CredentialSecret": reflect.TypeFor[SecretResponse](), "AuditEvent": reflect.TypeFor[AuditEventResponse](),
		"AuditChange": reflect.TypeFor[AuditChangeResponse](), "Token": reflect.TypeFor[TokenResponse](),
		"TokenSecret": reflect.TypeFor[TokenSecretResponse](), "Overview": reflect.TypeFor[OverviewResponse](),
		"UpstreamTest": reflect.TypeFor[upstreamTestResponse](), "Session": reflect.TypeFor[SessionResponse](),
		"McpTool": reflect.TypeFor[McpToolResponse](),
	} {
		require.Contains(t, doc.Components.Schemas, name)
		doc.compare(t, name, doc.Components.Schemas[name], typ, false)
	}
	for name, typ := range map[string]reflect.Type{
		"CredentialCreate": reflect.TypeFor[CredentialCreateRequest](), "CredentialPatch": reflect.TypeFor[CredentialPatchRequest](),
		"TokenCreate": reflect.TypeFor[TokenCreateRequest](),
	} {
		doc.compare(t, name, doc.Components.Schemas[name], typ, true)
	}
}

func TestEveryOperationIsDescribed(t *testing.T) {
	raw, err := api.JSON()
	require.NoError(t, err)
	assert.NotContains(t, string(raw), `"nullable"`, "OpenAPI 3.1 has no nullable keyword; use a type list")

	ids := map[string]bool{}
	for path, item := range loadSpec(t).Paths {
		for method, rawOp := range item {
			if method == "parameters" {
				continue
			}
			var op struct {
				OperationID string   `json:"operationId"`
				Summary     string   `json:"summary"`
				Tags        []string `json:"tags"`
			}
			require.NoError(t, json.Unmarshal(rawOp, &op))
			where := method + " " + path
			assert.NotEmpty(t, op.Summary, where)
			assert.Len(t, op.Tags, 1, where)
			assert.NotEmpty(t, op.OperationID, where)
			assert.False(t, ids[op.OperationID], "operationId %s is used twice", op.OperationID)
			ids[op.OperationID] = true
		}
	}
}
