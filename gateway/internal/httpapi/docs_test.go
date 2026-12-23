package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.gateway/docs"
)

func document(t *testing.T) map[string]any {
	t.Helper()

	var doc map[string]any

	if err := json.Unmarshal([]byte(docs.Specification()), &doc); err != nil {
		t.Fatal(err)
	}

	return doc
}

func object(t *testing.T, value any) map[string]any {
	t.Helper()
	result, ok := value.(map[string]any)

	if !ok {
		t.Fatalf("expected object, got %T", value)
	}

	return result
}

func resolve(t *testing.T, doc map[string]any, value any) map[string]any {
	t.Helper()
	result := object(t, value)
	ref, ok := result["$ref"].(string)

	if !ok {
		return result
	}

	if !strings.HasPrefix(ref, "#/") {
		t.Fatalf("spec must be standalone: %s", ref)
	}

	var current any = doc

	for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		current = object(t, current)[part]

		if current == nil {
			t.Fatalf("broken reference: %s", ref)
		}
	}

	return object(t, current)
}

func TestOpenAPIReferencesAndRouteCoverage(t *testing.T) {
	doc := document(t)

	if doc["openapi"] != "3.0.3" {
		t.Fatal("unexpected OpenAPI version")
	}

	var visit func(any)

	visit = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if _, ok := v["$ref"]; ok {
				resolve(t, doc, v)
			}
			for _, child := range v {
				visit(child)
			}

		case []any:
			for _, child := range v {
				visit(child)
			}
		}
	}

	visit(doc)
	paths := object(t, doc["paths"])
	expected := map[string]bool{"GET /healthz": true}

	for _, route := range routes {
		expected[route.pattern] = true
		parts := strings.SplitN(route.pattern, " ", 2)
		item := object(t, paths[parts[1]])
		op := object(t, item[strings.ToLower(parts[0])])
		responseCode := route.success

		if responseCode == 0 {
			responseCode = http.StatusOK
		}

		response := resolve(t, doc, object(t, op["responses"])[strconv.Itoa(responseCode)])

		if route.locationField != "" {
			object(t, object(t, response["headers"])["Location"])
		}

		if (parts[0] == "GET" || parts[0] == "DELETE") && op["requestBody"] != nil {
			t.Fatalf("unexpected body for %s", route.pattern)
		}

		parameters := map[string]bool{}

		for _, list := range []any{item["parameters"], op["parameters"]} {
			if list == nil {
				continue
			}

			for _, raw := range list.([]any) {
				parameter := resolve(t, doc, raw)
				parameters[parameter["in"].(string)+":"+parameter["name"].(string)] = true
			}
		}

		for _, field := range route.pathFields {
			if !parameters["path:"+field] {
				t.Fatalf("missing path field %s: %s", field, route.pattern)
			}
		}

		for _, field := range route.queryFields {
			if !parameters["query:"+field] {
				t.Fatalf("missing query field %s: %s", field, route.pattern)
			}
		}

		if len(route.requiredBody) > 0 {
			body := object(t, op["requestBody"])
			media := object(t, object(t, body["content"])["application/json"])
			schema := resolve(t, doc, media["schema"])
			required := map[string]bool{}

			for _, field := range schema["required"].([]any) {
				required[field.(string)] = true
			}

			for _, field := range route.requiredBody {
				if !required[field] {
					t.Fatalf("missing required body field %s: %s", field, route.pattern)
				}
			}
		}
	}

	ids := map[string]bool{}

	for path, value := range paths {
		for method, value := range object(t, value) {
			if method == "parameters" {
				continue
			}

			if !expected[strings.ToUpper(method)+" "+path] {
				t.Fatalf("documented route is not implemented: %s %s", method, path)
			}

			id, _ := object(t, value)["operationId"].(string)

			if id == "" || ids[id] {
				t.Fatalf("missing or duplicate operationId: %s", id)
			}

			ids[id] = true
		}
	}

	if len(ids) != len(expected) {
		t.Fatalf("route count mismatch: %d vs %d", len(ids), len(expected))
	}
}

func TestDocumentationWorksWithoutStudentBackend(t *testing.T) {
	handler := routingHandler(backendFunc(func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
		t.Fatal("documentation must not invoke a service")

		return nil, nil
	}))

	for _, path := range []string{"/docs", "/openapi.json"} {
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))

		if response.Code != http.StatusOK {
			t.Fatal(path, response.Code)
		}

		if path == "/openapi.json" && !json.Valid(response.Body.Bytes()) {
			t.Fatal("invalid spec response")
		}

		if path == "/docs" && !strings.Contains(response.Body.String(), "SwaggerUIBundle") {
			t.Fatal("missing Swagger UI")
		}
	}
}
