package audit_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The generated-Swagger contract of the Audit history routes. It reads
// ../../api/openapi/swagger.json — the file `task server:swagger` writes — and
// pins the route, its BearerAuth security, every filter parameter, the exact
// success DTOs, and the error statuses the handlers can return. It also pins
// the two shape rules the spec fixes: the staff access session is exposed as
// staff_session_id, and area=other is not offered (ParseArea rejects it).
//
// The test runs without the integration tag: it reads a file, not a database.

type auditSwaggerSchema struct {
	Ref        string                        `json:"$ref"`
	AllOf      []auditSwaggerSchema          `json:"allOf"`
	Properties map[string]auditSwaggerSchema `json:"properties"`
	Items      *auditSwaggerSchema           `json:"items"`
	Type       string                        `json:"type"`
	Enum       []string                      `json:"enum"`
	Format     string                        `json:"format"`
}

type auditSwaggerParam struct {
	Name             string              `json:"name"`
	In               string              `json:"in"`
	Required         bool                `json:"required"`
	Type             string              `json:"type"`
	CollectionFormat string              `json:"collectionFormat"`
	Items            *auditSwaggerSchema `json:"items"`
}

type auditSwaggerOperation struct {
	Security   []map[string][]string `json:"security"`
	Parameters []auditSwaggerParam   `json:"parameters"`
	Responses  map[string]struct {
		Schema *auditSwaggerSchema `json:"schema"`
	} `json:"responses"`
}

type auditSwaggerDoc struct {
	Paths       map[string]map[string]*auditSwaggerOperation `json:"paths"`
	Definitions map[string]json.RawMessage                   `json:"definitions"`
}

func auditSwaggerOperationAt(t *testing.T, doc *auditSwaggerDoc, path string) *auditSwaggerOperation {
	t.Helper()
	operations, ok := doc.Paths[path]
	require.True(t, ok, "path %q must be documented", path)
	operation, ok := operations["get"]
	require.True(t, ok, "path %q must expose a get operation", path)
	return operation
}

func auditSwaggerParamNamed(t *testing.T, operation *auditSwaggerOperation, name string) auditSwaggerParam {
	t.Helper()
	for _, parameter := range operation.Parameters {
		if parameter.Name == name {
			return parameter
		}
	}
	t.Fatalf("parameter %q is not documented", name)
	return auditSwaggerParam{}
}

func auditSwaggerDataRef(t *testing.T, operation *auditSwaggerOperation) *auditSwaggerSchema {
	t.Helper()
	success, ok := operation.Responses["200"]
	require.True(t, ok, "the 200 response must be documented")
	require.NotNil(t, success.Schema, "the success response must carry a schema")
	require.Len(t, success.Schema.AllOf, 2,
		"the success schema must be response.APIResponse{data=...}")
	assert.Equal(t, "#/definitions/response.APIResponse", success.Schema.AllOf[0].Ref)
	data := success.Schema.AllOf[1].Properties["data"]
	return &data
}

func TestSwaggerAuditRouteContracts(t *testing.T) {
	raw, err := os.ReadFile("../../api/openapi/swagger.json")
	require.NoError(t, err, "api/openapi/swagger.json must exist; regenerate with `task server:swagger`")

	var doc auditSwaggerDoc
	require.NoError(t, json.Unmarshal(raw, &doc))
	require.NotEmpty(t, doc.Paths)

	t.Run("GET /audit-events", func(t *testing.T) {
		operation := auditSwaggerOperationAt(t, &doc, "/audit-events")

		require.NotEmpty(t, operation.Security, "the list must declare security")
		secured := false
		for _, requirement := range operation.Security {
			if _, ok := requirement["BearerAuth"]; ok {
				secured = true
			}
		}
		assert.True(t, secured, "the list must be secured by BearerAuth")

		for _, name := range []string{
			"occurred_from", "occurred_to", "actor_id", "area", "event_type",
			"service_session_id", "limit", "cursor",
		} {
			parameter := auditSwaggerParamNamed(t, operation, name)
			assert.NotEmpty(t, parameter.Type, "parameter %q must declare its type", name)
			assert.False(t, parameter.Required,
				"parameter %q is optional: the window is only required without a Session", name)
		}

		assert.Equal(t, "string", auditSwaggerParamNamed(t, operation, "occurred_from").Type)
		assert.Equal(t, "string", auditSwaggerParamNamed(t, operation, "occurred_to").Type)
		assert.Equal(t, "string", auditSwaggerParamNamed(t, operation, "service_session_id").Type)
		assert.Equal(t, "integer", auditSwaggerParamNamed(t, operation, "limit").Type)

		area := auditSwaggerParamNamed(t, operation, "area")
		assert.Equal(t, "array", area.Type, "area is repeatable, not scalar")
		assert.Equal(t, "multi", area.CollectionFormat)
		require.NotNil(t, area.Items, "a repeated query parameter declares its item schema")
		assert.Contains(t, area.Items.Enum, "sales")
		assert.Contains(t, area.Items.Enum, "store")
		assert.NotContains(t, area.Items.Enum, "other",
			"ParseArea rejects area=other, so the document must not offer it")

		data := auditSwaggerDataRef(t, operation)
		assert.Equal(t, "#/definitions/audit.AuditEventPageResponse", data.Ref)

		for _, status := range []string{"400", "401", "403"} {
			_, ok := operation.Responses[status]
			assert.True(t, ok, "the list must document a %s response", status)
		}
	})

	t.Run("GET /audit-events/actors", func(t *testing.T) {
		operation := auditSwaggerOperationAt(t, &doc, "/audit-events/actors")

		require.NotEmpty(t, operation.Security, "the actors facet must declare security")
		secured := false
		for _, requirement := range operation.Security {
			if _, ok := requirement["BearerAuth"]; ok {
				secured = true
			}
		}
		assert.True(t, secured, "the actors facet must be secured by BearerAuth")

		data := auditSwaggerDataRef(t, operation)
		require.NotNil(t, data.Items, "the actors data is an array")
		assert.Equal(t, "#/definitions/audit.ActorRef", data.Items.Ref)

		for _, status := range []string{"401", "403"} {
			_, ok := operation.Responses[status]
			assert.True(t, ok, "the actors facet must document a %s response", status)
		}
	})

	t.Run("row shape", func(t *testing.T) {
		var definition auditSwaggerSchema
		require.NoError(t, json.Unmarshal(doc.Definitions["audit.AuditEventResponse"], &definition))

		for _, property := range []string{
			"id", "event_type", "area", "occurred_at", "actor",
			"staff_session_id", "service_session_id", "service_number", "details",
		} {
			assert.Contains(t, definition.Properties, property,
				"AuditEventResponse must expose %q", property)
		}
		assert.NotContains(t, definition.Properties, "session_id",
			"the staff access session is exposed as staff_session_id")
		assert.Equal(t, "#/definitions/audit.ActorRef", definition.Properties["actor"].Ref)

		var actor auditSwaggerSchema
		require.NoError(t, json.Unmarshal(doc.Definitions["audit.ActorRef"], &actor))
		assert.Contains(t, actor.Properties, "id")
		assert.Contains(t, actor.Properties, "display_name")
	})
}
