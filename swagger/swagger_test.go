package swagger_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/katbyte/pandorest/openapi"
	"github.com/katbyte/pandorest/swagger"
)

// document is a few calls as Forgejo writes them: shared answers and parameters, a parameter of the path for every call there, lists
// sent both ways, a JSON body, form fields with a file among them, a file answered, and definitions with 2.0's own words.
const document = `{"swagger": "2.0", "info": {"title": "Forge", "version": "15.0.14+gitea-1.22.0"}, "basePath": "/api/v1/",
  "consumes": ["application/json", "text/plain"], "produces": ["application/json", "text/html"],
  "paths": {
    "/repos/{owner}/issues": {
      "parameters": [{"name": "owner", "in": "path", "required": true, "type": "string"}, {"name": "page", "in": "query", "type": "integer"}],
      "get": {"operationId": "issueList", "tags": ["issue"], "summary": "List issues.", "parameters": [
          {"name": "page", "in": "query", "type": "string", "description": "the call's own"},
          {"name": "labels", "in": "query", "type": "array", "items": {"type": "integer"}, "collectionFormat": "multi"},
          {"name": "states", "in": "query", "type": "array", "items": {"type": "string"}},
          {"$ref": "#/parameters/limit"}],
        "responses": {"200": {"$ref": "#/responses/IssueList"}, "404": {"$ref": "#/responses/notFound"}}},
      "post": {"operationId": "issueCreate", "tags": ["issue"], "parameters": [{"name": "body", "in": "body", "required": true, "schema": {"$ref": "#/definitions/CreateIssueOption"}}],
        "responses": {"201": {"description": "made", "schema": {"$ref": "#/definitions/Issue"}}}}},
    "/repos/{owner}/assets": {"post": {"operationId": "assetCreate", "consumes": ["multipart/form-data"], "parameters": [
        {"name": "owner", "in": "path", "required": true, "type": "string"},
        {"name": "attachment", "in": "formData", "required": true, "type": "file"},
        {"name": "label", "in": "formData", "type": "string", "x-send-empty": true, "description": "Its label."}],
      "responses": {"201": {"description": "made"}}}},
    "/repos/{owner}/topics": {"put": {"operationId": "topicAdd", "consumes": ["multipart/form-data", "application/x-www-form-urlencoded"], "parameters": [
        {"name": "owner", "in": "path", "required": true, "type": "string"},
        {"name": "topics", "in": "formData", "type": "array", "items": {"type": "string"}}],
      "responses": {"200": {"description": "the page", "schema": {"type": "string"}}}}},
    "/repos/{owner}/archive": {"get": {"operationId": "repoArchive", "produces": ["application/octet-stream", "application/json"], "parameters": [
        {"name": "owner", "in": "path", "required": true, "type": "string"}],
      "responses": {"200": {"description": "the archive", "schema": {"type": "file"}}}}}},
  "parameters": {"limit": {"name": "limit", "in": "query", "type": "integer", "format": "int32"}},
  "responses": {
    "IssueList": {"description": "IssueList", "schema": {"type": "array", "items": {"$ref": "#/definitions/Issue"}}},
    "notFound": {"description": "not found"}},
  "definitions": {
    "Issue": {"type": "object", "discriminator": "kind", "required": ["kind"], "properties": {
      "kind": {"type": "string"},
      "closed_at": {"type": "string", "format": "date-time", "x-nullable": true, "x-go-name": "Closed"},
      "example": {"$ref": "#/definitions/CreateIssueOption"}}},
    "CreateIssueOption": {"type": "object", "properties": {"title": {"type": "string"}}}}}`

// A 2.0 document becomes the OpenAPI 3 one the importer takes: every call under basePath, its body and form fields as the request body,
// a list sent as 2.0 says, a shared answer copied in under the media types produced, and definitions as schemas.
func TestParse(t *testing.T) {
	t.Parallel()

	spec, err := swagger.Parse([]byte(document))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Info.Version != "15.0.14+gitea-1.22.0" || len(spec.Paths) != 4 {
		t.Fatalf("spec = %+v", spec)
	}

	list := spec.Operation("GET", "/api/v1/repos/{owner}/issues")
	if list == nil || list.OperationID != "issueList" || list.Summary != "List issues." {
		t.Fatalf("GET issues = %+v", list)
	}
	params := make([]string, 0, len(list.Parameters))
	for _, p := range list.Parameters {
		params = append(params, p.In+" "+p.Name+" "+p.Schema.Type)
	}
	if want := []string{"path owner string", "query page string", "query labels array", "query states array", "query limit integer"}; !slices.Equal(params, want) {
		t.Errorf("GET issues takes %q", params)
	}
	if labels, states := list.Parameter(openapi.InQuery, "labels"), list.Parameter(openapi.InQuery, "states"); !labels.Exploded() || states.Exploded() {
		t.Errorf("labels go one key per value %t, states joined by commas %t", labels.Exploded(), !states.Exploded())
	}
	// a list of records is JSON alone, whatever else the document says its calls may answer
	answer := list.Responses["200"]
	if len(answer.Content) != 1 || answer.Content["application/json"].Schema.Items.Ref != "#/components/schemas/Issue" {
		t.Errorf("GET issues answers %+v", answer.Content)
	}
	if missing := list.Responses["404"]; missing.Description != "not found" || missing.Content != nil {
		t.Errorf("GET issues' 404 = %+v", missing)
	}

	create := spec.Operation("POST", "/api/v1/repos/{owner}/issues")
	if body := create.RequestBody; !body.Required || len(body.Content) != 2 || body.Content["application/json"].Schema.Ref != "#/components/schemas/CreateIssueOption" || len(create.Parameters) != 2 {
		t.Errorf("POST issues takes %+v and %d parameters", create.RequestBody, len(create.Parameters))
	}

	upload := spec.Operation("POST", "/api/v1/repos/{owner}/assets").RequestBody.Content["multipart/form-data"]
	if upload == nil || upload.Schema.Properties["attachment"].Format != "binary" || !upload.Schema.Properties["label"].SendEmpty || upload.Schema.Properties["label"].Description != "Its label." || !slices.Equal(upload.Schema.Required, []string{"attachment"}) {
		t.Errorf("an upload = %+v", upload)
	}
	// a form that may go either way goes as plain fields, and text is left under every type the call may answer
	topics := spec.Operation("PUT", "/api/v1/repos/{owner}/topics")
	if form := topics.RequestBody.Content[formMedia]; len(topics.RequestBody.Content) != 1 || form == nil || form.Schema.Properties["topics"].Type != openapi.TypeArray {
		t.Errorf("a form = %+v", topics.RequestBody.Content)
	}
	if page := topics.Responses["200"].Content; len(page) != 2 || page["text/html"] == nil {
		t.Errorf("text answered = %+v", page)
	}

	archive := spec.Operation("GET", "/api/v1/repos/{owner}/archive").Responses["200"].Content
	if len(archive) != 1 || archive["application/octet-stream"].Schema.Format != "binary" {
		t.Errorf("a file answered = %+v", archive)
	}

	issue := spec.Components.Schemas["Issue"]
	if issue.Discriminator.PropertyName != "kind" || !issue.Properties["closed_at"].Nullable || issue.Properties["example"].Ref != "#/components/schemas/CreateIssueOption" {
		t.Errorf("Issue = %+v", issue)
	}
}

const formMedia = "application/x-www-form-urlencoded"

// What pandorest cannot send, or a document that is not 2.0, is refused, every problem named.
func TestParseRefuses(t *testing.T) {
	t.Parallel()

	call := func(op string) string {
		return `{"swagger": "2.0", "paths": {"/x": {"get": {` + op + `, "responses": {"200": {"description": "ok"}}}}}}`
	}
	for doc, want := range map[string]string{
		`{"openapi": "3.0.1"}`:            `unsupported swagger version "" (want 2.0)`,
		`{"swagger": "2.0", "paths": {}}`: "the document has no paths",
		call(`"parameters": [{"name": "ids", "in": "query", "type": "array", "items": {"type": "string"}, "collectionFormat": "pipes"}]`):    `GET /x: parameter "ids": a list sent pipes, which pandorest cannot send`,
		call(`"parameters": [{"name": "ids", "in": "header", "type": "array", "items": {"type": "string"}, "collectionFormat": "multi"}]`):   `GET /x: parameter "ids": a list sent one key per value in the header, which only a query can do`,
		call(`"parameters": [{"name": "ids", "in": "formData", "type": "array", "items": {"type": "string"}, "collectionFormat": "multi"}]`): `GET /x: form field "ids" is a list sent multi`,
		call(`"parameters": [{"name": "b", "in": "body", "schema": {}}, {"name": "f", "in": "formData", "type": "string"}]`):                 "GET /x: it takes both a body and form fields",
		call(`"parameters": [{"$ref": "#/parameters/gone"}]`):                                                                                "GET /x: a parameter refers to #/parameters/gone, which the document does not have",
		call(`"parameters": [{"name": "b", "in": "body"}]`):                                                                                  `GET /x: parameter "b" is the body and has no schema`,
		call(`"parameters": [null]`):                                                                                                   "GET /x: a parameter is null",
		`{"swagger": "2.0", "paths": {"/x": null}}`:                                                                                    "/x: the path is null",
		`{"swagger": "2.0", "paths": {"/x": {"get": {"responses": {"200": null}}}}}`:                                                   "GET /x: answer 200: it is null",
		`{"swagger": "2.0", "paths": {"/x": {"get": {"responses": {"200": {"$ref": "#/responses/gone"}}}}}}`:                           "GET /x: answer 200: it refers to #/responses/gone, which the document does not have",
		call(`"parameters": [{"name": "m", "in": "query", "type": "array", "items": {"type": "array", "items": {"type": "string"}}}]`): `GET /x: parameter "m": a list of lists`,
	} {
		if _, err := swagger.Parse([]byte(doc)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %v, want %q", doc, err, want)
		}
	}
}
