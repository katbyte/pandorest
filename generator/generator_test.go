package generator_test

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/katbyte/pandorest/config"
	"github.com/katbyte/pandorest/definitions"
	"github.com/katbyte/pandorest/generator"
	"github.com/katbyte/pandorest/importer"
	"github.com/katbyte/pandorest/importer/workarounds"
	"github.com/katbyte/pandorest/jsonrpc"
	"github.com/katbyte/pandorest/openapi"
	"github.com/katbyte/pandorest/shapes"
)

// miniSpec has one of every method shape the generator writes.
const miniSpec = `{
  "openapi": "3.0.1",
  "info": {"title": "Mini", "version": "1"},
  "paths": {
    "/Items": {"get": {"operationId": "GetItems", "tags": ["Items"], "summary": "Gets items. More words.", "parameters": [
        {"name": "userId", "in": "query", "schema": {"type": "string"}},
        {"name": "startIndex", "in": "query", "schema": {"type": "integer"}},
        {"name": "limit", "in": "query", "schema": {"type": "integer"}},
        {"name": "ticks", "in": "query", "schema": {"type": "integer", "format": "int64"}},
        {"name": "rating", "in": "query", "schema": {"type": "number"}},
        {"name": "isFavorite", "in": "query", "schema": {"type": "boolean"}},
        {"name": "kind", "in": "query", "schema": {"$ref": "#/components/schemas/Kind"}},
        {"name": "kinds", "in": "query", "schema": {"type": "array", "items": {"$ref": "#/components/schemas/Kind"}}},
        {"name": "years", "in": "query", "schema": {"type": "array", "items": {"type": "integer"}}},
        {"name": "ids", "in": "query", "explode": false, "schema": {"type": "array", "items": {"type": "string"}}},
        {"name": "old", "in": "query", "deprecated": true, "schema": {"type": "string"}},
        {"name": "X-Client", "in": "header", "schema": {"type": "string"}},
        {"name": "streamOptions", "in": "query", "schema": {"type": "object", "additionalProperties": {"type": "string"}}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/QueryResult"}}}}}}},
    "/Items/{itemId}": {
      "get": {"operationId": "GetItem", "tags": ["Items"], "parameters": [{"name": "itemId", "in": "path", "schema": {"type": "string"}}],
        "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Item"}}}}}},
      "post": {"operationId": "UpdateItem", "tags": ["Items"], "parameters": [{"name": "itemId", "in": "path", "schema": {"type": "string"}}],
        "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Item"}}}},
        "responses": {"204": {"description": "ok"}}},
      "delete": {"operationId": "DeleteItem", "tags": ["Items"], "deprecated": true, "parameters": [{"name": "itemId", "in": "path", "schema": {"type": "string"}}],
        "responses": {"204": {"description": "ok"}}}},
    "/Items/{itemId}/Images/{imageType}/{index}": {
      "get": {"operationId": "GetItemImage", "tags": ["Image"], "parameters": [
          {"name": "itemId", "in": "path", "schema": {"type": "string"}},
          {"name": "imageType", "in": "path", "schema": {"$ref": "#/components/schemas/Kind"}},
          {"name": "index", "in": "path", "schema": {"type": "integer"}}],
        "responses": {"200": {"content": {"image/*": {"schema": {"type": "string", "format": "binary"}}}}}},
      "post": {"operationId": "SetItemImage", "tags": ["Image"], "parameters": [
          {"name": "itemId", "in": "path", "schema": {"type": "string"}},
          {"name": "imageType", "in": "path", "schema": {"$ref": "#/components/schemas/Kind"}},
          {"name": "index", "in": "path", "schema": {"type": "integer"}}],
        "requestBody": {"content": {"image/*": {"schema": {"type": "string", "format": "binary"}}}},
        "responses": {"204": {"description": "ok"}}}},
    "/Items/{itemId}/Tracks/{trackId}": {"get": {"operationId": "GetItemTrack", "tags": ["Items"], "parameters": [
          {"name": "itemId", "in": "path", "schema": {"type": "string"}},
          {"name": "trackId", "in": "path", "schema": {"type": "string"}}],
        "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Item"}}}}}}},
    "/Sync/{jobId}/{ratio}": {"put": {"operationId": "PutSync", "tags": ["Sync"], "parameters": [
          {"name": "jobId", "in": "path", "schema": {"type": "integer", "format": "int64"}},
          {"name": "ratio", "in": "path", "schema": {"type": "number"}}],
        "requestBody": {"content": {"application/json": {"schema": {"type": "array", "items": {"$ref": "#/components/schemas/Item"}}}}},
        "responses": {"200": {"content": {"application/json": {"schema": {"type": "array", "items": {"type": "string"}}}}}}}},
    "/Keys": {"get": {"operationId": "GetKeys", "tags": ["Sync"], "responses": {"200": {"content": {"application/json": {}}}}}},
    "/Name": {"get": {"operationId": "GetName", "tags": ["Sync"], "responses": {"200": {"content": {"application/json": {"schema": {"type": "string"}}}}}}},
    "/Kinds": {"get": {"operationId": "GetKind", "tags": ["Sync"], "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Kind"}}}}}}},
    "/Union": {"post": {"operationId": "PostUnion", "tags": ["Sync"],
        "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Union"}}}},
        "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Union"}}}}}}},
    "/Linux": {"get": {"operationId": "GetLinux", "tags": ["Sync"], "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Linux"}}}}}}},
    "/Search": {"get": {"operationId": "Search", "tags": ["Items"], "parameters": [{"name": "term", "in": "query", "schema": {"type": "string"}}],
        "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/QueryResult"}}}}}}}
  },
  "components": {"schemas": {
    "Kind": {"type": "string", "enum": ["Movie", "Series"]},
    "Union": {"type": "object", "oneOf": [{"$ref": "#/components/schemas/Item"}]},
    "Linux": {"type": "object"},
    "Item": {"type": "object", "properties": {
      "Id": {"type": "string"}, "IsFolder": {"type": "boolean", "nullable": true}, "Parent": {"$ref": "#/components/schemas/Item"},
      "Kind": {"$ref": "#/components/schemas/Kind"}, "Children": {"type": "array", "items": {"$ref": "#/components/schemas/Item"}},
      "Blur": {"type": "object", "properties": {"Primary": {"type": "object", "additionalProperties": {"type": "string"}}}},
      "Rating": {"type": "number", "format": "float"}, "Season": {"type": "integer", "nullable": true}, "Episode": {"type": "integer", "nullable": true},
      "Bitrate": {"type": "integer", "description": "Deprecated, please use Rating instead"}}},
    "QueryResult": {"type": "object", "properties": {"Items": {"type": "array", "items": {"$ref": "#/components/schemas/Item"}}, "TotalRecordCount": {"type": "integer"}}}
  }}
}`

func miniDefinitions(t *testing.T) *definitions.Service {
	t.Helper()

	spec, err := openapi.Parse([]byte(miniSpec))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(miniConfig, spec, []string{"mini-fix"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	return svc
}

var miniConfig = config.Service{
	Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "Bearer", KeepNull: []string{"Item.Season"},
	Paging: &config.Paging{Start: "startIndex", Limit: "limit", Items: "Items", Total: "TotalRecordCount"},
}

// testClient is the base client the generated package is built on:
// pandorest's own.
const testClient = config.DefaultClient

// generateInModule writes the package under testdata in this directory, so
// it builds against the module's base client, and removes it afterwards.
func generateInModule(t *testing.T, svc *definitions.Service, opts generator.Options) string {
	t.Helper()

	// kept when asked, each flat package under the test's own name, for the lint of what the generator writes (make lint-generated);
	// a grouped package stays at testdata/mini, which its import path names
	keep := os.Getenv("PANDOREST_KEEP_TESTDATA") != ""
	if opts.Dir == "" {
		opts.Dir = filepath.Join("testdata", "mini")
		if keep && !opts.Grouped {
			opts.Dir = filepath.Join("testdata", strings.ToLower(t.Name()))
		}
	}
	opts.Definitions = "api-defs/mini"
	opts.ClientImport = testClient
	if err := os.RemoveAll(opts.Dir); err != nil {
		t.Fatal(err)
	}
	if !keep {
		t.Cleanup(func() { _ = os.RemoveAll("testdata") })
	}
	if _, err := generator.Generate(svc, opts); err != nil {
		t.Fatal(err)
	}

	return opts.Dir
}

// goTool runs the go command on the generated package.
func goTool(t *testing.T, dir string, args ...string) {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "go", append(args, "./"+filepath.ToSlash(dir))...).CombinedOutput() //nolint:gosec // a fixed command on the test's own package
	if err != nil {
		t.Fatalf("go %s on the generated package: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()

	b, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // a generated test file
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

// An operation a workaround gave an Accept option leaves what it asks for to
// its caller, the way any header option is the caller's: the option's value
// is the whole header, in place of JSON or of a file's own type, and the
// generated test holds the method to that.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestAcceptOption(t *testing.T) {
	spec, err := openapi.Parse([]byte(miniSpec))
	if err != nil {
		t.Fatal(err)
	}
	if err := workarounds.AddParameters(spec, []string{"GET /Items/{itemId}", "GET /Items/{itemId}/Images/{imageType}/{index}"}, workarounds.Param{Name: "Accept", In: openapi.InHeader, Type: openapi.TypeString, Description: "What to ask for."}); err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(miniConfig, spec, []string{"mini-fix"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	method := read(t, dir, "items_method_getitem.go")
	for _, want := range []string{"\t// What to ask for.\n\tAccept string\n", `out.Append("Accept", o.Accept)`, "func (c Client) GetItem(ctx context.Context, itemId string, options ...GetItemOptions) ("} {
		if !strings.Contains(method, want) {
			t.Errorf("GetItem has no %q:\n%s", want, method)
		}
	}

	// the file's own type is still what the method asks for when the option is left empty, and its test sets the option
	image, imageTest := read(t, dir, "image_method_getitemimage.go"), read(t, dir, "image_method_getitemimage_test.go")
	if !strings.Contains(image, `Accept: "image/*",`) || !strings.Contains(imageTest, `got != "v-Accept"`) || strings.Contains(imageTest, "asked for first") {
		t.Errorf("GetItemImage with an Accept option:\n%s\n%s", image, imageTest)
	}
}

// An operation that takes a form has its fields as options sent in the body, a list joined by commas, none of them in the web address;
// its generated test proves it on the wire.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestFormBody(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/api/users/create": {"post": {"operationId": "CreateUser", "tags": ["Users"], "parameters": [{"name": "token", "in": "query", "schema": {"type": "string"}}],
      "requestBody": {"content": {"application/x-www-form-urlencoded": {"schema": {"type": "object", "required": ["user"], "properties": {
        "user": {"type": "string"}, "pass": {"type": "string", "description": "The new user's password."}, "groups": {"type": "array", "items": {"type": "string"}}, "sessions": {"type": "integer"}}}}}},
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"status": {"type": "string"}}}}}}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}
	if svc, err := importer.FromSpec(cfg, spec, nil, nil); err != nil || svc.Operations()[0].Request == nil {
		t.Fatalf("without FormFields the form is raw bytes: %v", err)
	}
	cfg.FormFields = true
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if o := svc.Operations()[0]; o.Request != nil || len(o.Options) != 5 {
		t.Fatalf("CreateUser = %+v, want its form fields as options beside token, and no body", o)
	}

	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	method := read(t, dir, "users_method_createuser.go")
	for _, want := range []string{"func (o CreateUserOptions) ToForm() *client.QueryParams {", `out.Append("groups", client.CSV(o.Groups))`, `out.Append("pass", o.Pass)`} {
		if !strings.Contains(method, want) {
			t.Errorf("CreateUser lacks %q:\n%s", want, method)
		}
	}
	if test := read(t, dir, "users_method_createuser_test.go"); !strings.Contains(test, `sent["pass"]`) {
		t.Errorf("CreateUser's test does not check the form:\n%s", test)
	}
}

// A service whose server wraps every answer makes its client read through the wrapper, and its tests answer inside it, and pass.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestAnswerIn(t *testing.T) {
	spec, err := openapi.Parse([]byte(miniSpec))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(miniConfig, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	dir := generateInModule(t, svc, generator.Options{AnswerIn: "data"})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	if made := read(t, dir, "client.go"); !strings.Contains(made, `client.Service{}.AnswersIn("data").New(baseURL,`) {
		t.Errorf("client.go does not read through the wrapper:\n%s", made)
	}
	if helpers := read(t, dir, "client_test.go"); !strings.Contains(helpers, "body = `{\"data\": ` + body + `}`") {
		t.Errorf("the canned server does not wrap its answers:\n%s", helpers)
	}
}

// An operation the config makes its options from another's gets a copy of every option the two share, which builds; a pair that cannot be
// copied fails the generation naming it.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestOptionsFrom(t *testing.T) {
	load := func(params ...workarounds.Param) *definitions.Service {
		t.Helper()

		spec, err := openapi.Parse([]byte(miniSpec))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range params {
			if err := workarounds.AddParameters(spec, []string{"GET /Search"}, p); err != nil {
				t.Fatal(err)
			}
		}
		svc, err := importer.FromSpec(miniConfig, spec, []string{"mini-search"}, nil)
		if err != nil {
			t.Fatal(err)
		}

		return svc
	}
	userID := workarounds.Param{Name: "userId", In: openapi.InQuery, Type: openapi.TypeString}
	limit := workarounds.Param{Name: "limit", In: openapi.InQuery, Type: openapi.TypeInteger}

	dir := generateInModule(t, load(userID, limit), generator.Options{OptionsFrom: map[string]string{"Search": "GetItems"}})
	goTool(t, dir, "vet")

	if search := read(t, dir, "items_method_search.go"); !strings.Contains(search, "func (o GetItemsOptions) ForSearch() SearchOptions {\n\treturn SearchOptions{\n\t\tUserId: o.UserId,\n\t\tLimit:  o.Limit,\n\t}\n}") {
		t.Errorf("Search has no copy from GetItems' options:\n%s", search)
	}

	kind := workarounds.Param{Name: "kind", In: openapi.InQuery, Type: openapi.TypeString}
	for _, c := range []struct {
		params   []workarounds.Param
		op, from string
		want     string
	}{
		{nil, "Ghost", "GetItems", "OptionsFrom names Ghost, an operation the document does not have"},
		{nil, "Search", "Ghost", "OptionsFrom makes Search's options from Ghost, an operation the document does not have"},
		{nil, "Search", "GetKeys", "OptionsFrom names Search from GetKeys, and one of them takes no options"},
		{nil, "Search", "GetItems", "OptionsFrom names Search from GetItems, which share no options"},
		{[]workarounds.Param{kind}, "Search", "GetItems", "OptionsFrom makes Search's options from GetItems's, but Kind is string in one and Kind in the other"},
	} {
		if _, err := generator.Render(load(c.params...), generator.Options{ClientImport: testClient, OptionsFrom: map[string]string{c.op: c.from}}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s from %s: err = %v, want containing %q", c.op, c.from, err, c.want)
		}
	}
}

// An operation whose answer is text read whole holds it in its model as it
// was sent, asks for its type, and has a test that sends text labelled JSON.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestTextAnswer(t *testing.T) {
	spec, err := openapi.Parse([]byte(miniSpec))
	if err != nil {
		t.Fatal(err)
	}
	text := workarounds.WrongAnswers(workarounds.About{Name: "mini-name-text", Service: "mini", Bug: "the name is sent bare"}, map[string]workarounds.Correction{
		"GET /Name": {Declared: workarounds.JSONString(), Answers: workarounds.Text("text/plain")},
	})
	if err := text.Apply(spec); err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(miniConfig, spec, []string{"mini-fix"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	method := read(t, dir, "sync_method_getname.go")
	for _, want := range []string{"// The operation answers text (text/plain), which Answer holds as it was sent.", "\tAnswer       *string\n", `Accept: "text/plain",`, "if err := resp.Text(result.Answer); err != nil {"} {
		if !strings.Contains(method, want) {
			t.Errorf("GetName has no %q:\n%s", want, method)
		}
	}
	if strings.Contains(method, "Unmarshal") || strings.Contains(method, "StreamResponse") {
		t.Errorf("GetName decodes or streams its text:\n%s", method)
	}

	test := read(t, dir, "sync_method_getname_test.go")
	if !strings.Contains(test, `newOperationServer(t, 200, "application/json", "some text, as sent\n")`) || !strings.Contains(test, `*result.Answer != "some text, as sent\n"`) || strings.Contains(test, "does not decode") {
		t.Errorf("GetName's test:\n%s", test)
	}
}

// The grouped layout: every type in the package at the root, a package per
// tag holding only its client and methods, client holding New and a Client
// with a field per tag, and the map a caller rewrites by. The packages build
// and their tests pass.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestGrouped(t *testing.T) {
	svc := miniDefinitions(t)
	dir := generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini", ClientService: "service", Packages: map[string]string{"Image": "images", "Sync": "syncs"}})
	writeServiceFile(t, dir)
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")

	for _, want := range []string{
		"doc.go", "client.go", "helpers.go", "model_item.go", "model_queryresult.go", "constants_common.go", "operation_getitems.go", "operation_getitemimage.go",
		"items/doc.go", "items/client.go", "items/method_getitems.go", "items/method_getitems_test.go", "items/client_test.go", "images/method_setitemimage.go", "syncs/method_putsync.go",
		"client/doc.go", "client/client.go", "client/client_test.go", "groups.json",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(want))); err != nil {
			t.Errorf("no %s", want)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "common")); len(entries) > 0 {
		t.Error("the common group, which has no operations, got a package")
	}
	// a tag whose name the standard library uses is refused until Packages names it
	if _, err := generator.Render(svc, generator.Options{Grouped: true, ImportPath: "x/mini", ClientImport: testClient}); err == nil || !strings.Contains(err.Error(), `the tag Image would be package "image", which the standard library or this layout already uses: name it in Packages`) {
		t.Errorf("a tag named like a standard library package = %v", err)
	}
	// so is one named like a package generated files import from below its top: http beside net/http would not compile
	if _, err := generator.Render(svc, generator.Options{Grouped: true, ImportPath: "x/mini", ClientImport: testClient, Packages: map[string]string{"Image": "http", "Sync": "syncs"}}); err == nil || !strings.Contains(err.Error(), `the tag Image would be package "http", which the standard library or this layout already uses`) {
		t.Errorf("a tag named http = %v", err)
	}
	if _, err := generator.Render(svc, generator.Options{Grouped: true, ImportPath: "x/mini", ClientImport: testClient, Packages: map[string]string{"Image": "images", "Sync": "syncs", "Ghost": "g"}}); err == nil || !strings.Contains(err.Error(), "Packages names the tag Ghost, which the document has no operations under") {
		t.Errorf("a stale Packages entry = %v", err)
	}

	// the types package names everything a caller spells, with the base client's helpers under its own name
	root := read(t, dir, "operation_getitems.go") + read(t, dir, "helpers.go") + read(t, dir, "client.go")
	for _, want := range []string{"type GetItemsOptions struct {", "type GetItemsResponse struct {", "type GetItemsCompleteResult struct {", "type Option = client.Option", "func IsNotFound(err error) bool { return client.IsNotFound(err) }", "func New(baseURL, token string, opts ...client.Option) (*client.Client, error) {", "return service.New(baseURL, client.Bearer(token), append(slices.Clip(opts), client.WithSecrets(token))...)"} {
		if !strings.Contains(root, want) {
			t.Errorf("the types package lacks %q", want)
		}
	}

	// a tag's package has the method, naming the types as the root's, and nothing a caller names
	method := read(t, dir, "items/method_getitems.go")
	for _, want := range []string{"package items", `"github.com/katbyte/pandorest/generator/testdata/mini"`, "func (c Client) GetItems(ctx context.Context, options ...mini.GetItemsOptions) (result mini.GetItemsResponse, err error) {", "func (c Client) GetItemsComplete(", "var answer mini.QueryResult"} {
		if !strings.Contains(method, want) {
			t.Errorf("items' method file lacks %q:\n%s", want, method)
		}
	}
	if strings.Contains(method, "type GetItems") {
		t.Errorf("items declares a type a caller would name:\n%s", method)
	}
	if doc := read(t, dir, "items/doc.go"); !generator.Generated([]byte(doc)) || strings.HasPrefix(doc, generator.Header) {
		t.Errorf("items' doc.go is not the one file without the header:\n%s", doc)
	}

	// the client of every tag
	aggregate := read(t, dir, "client/client.go")
	for _, want := range []string{"package client", `base "github.com/katbyte/pandorest/client"`, "\tClient *base.Client\n", " items.Client\n", " images.Client\n", "func New(baseURL, token string, opts ...base.Option) (*Client, error) {", "c, err := mini.New(baseURL, token, opts...)", "items.NewClient(c),"} {
		if !strings.Contains(aggregate, want) {
			t.Errorf("client lacks %q:\n%s", want, aggregate)
		}
	}
	if groups := read(t, dir, "groups.json"); !strings.Contains(groups, `"GetItems": "Items"`) || !strings.Contains(groups, `"GetItemsComplete": "Items"`) || !strings.Contains(groups, `"Package": "items"`) {
		t.Errorf("groups.json:\n%s", groups)
	}
	// the group's test sets the types package's deprecated option, which staticcheck reports across packages
	if test := read(t, dir, "items/method_getitems_test.go"); !strings.Contains(test, `"v-Old", //nolint:staticcheck // the test sets every option, deprecated ones too`) {
		t.Errorf("items' test does not excuse the deprecated option it sets:\n%s", test)
	}

	// under a directory not named for the package (a version's), the types package is a directory of its own
	versioned := generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini", ClientService: "service", Packages: map[string]string{"Image": "images", "Sync": "syncs"}, Dir: filepath.Join("testdata", "1.0"), ClientPackage: "miniclient"})
	for _, want := range []string{"mini/doc.go", "mini/model_item.go", "mini/client.go", "items/method_getitems.go", "miniclient/client.go"} {
		if _, err := os.Stat(filepath.Join(versioned, filepath.FromSlash(want))); err != nil {
			t.Errorf("versioned: no %s", want)
		}
	}
	if method := read(t, versioned, "items/method_getitems.go"); !strings.Contains(method, `"github.com/katbyte/pandorest/generator/testdata/mini/mini"`) {
		t.Errorf("versioned: items does not import the types package under the version:\n%s", method)
	}
	// it imports testdata/mini as the last test to write there left it, so it is not kept for the lint
	if err := os.RemoveAll(versioned); err != nil {
		t.Fatal(err)
	}

	// regenerating flat on top removes the packages, and grouped on top of flat the prefixed files
	flat := generateInModule(t, svc, generator.Options{Dir: filepath.Join("testdata", "mini")})
	if _, err := os.Stat(filepath.Join(flat, "items")); err == nil {
		t.Error("the items package survived a flat regeneration")
	}
	if _, err := generator.Generate(svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini", ClientService: "service", Packages: map[string]string{"Image": "images", "Sync": "syncs"}, Dir: flat, Definitions: "api-defs/mini", ClientImport: testClient}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(flat, "items_method_getitems.go")); err == nil {
		t.Error("the flat method file survived a grouped regeneration")
	}
	writeServiceFile(t, flat)
}

// writeServiceFile writes the hand-written file a generated package needs
// beside it: the client.Service the constructor makes its client from.
func writeServiceFile(t *testing.T, dir string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, "service.go"), []byte("package mini\n\nimport \"github.com/katbyte/pandorest/client\"\n\nvar service = client.Service{Name: \"Mini\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

//nolint:paralleltest // writes the testdata package the other test would remove
func TestGenerate(t *testing.T) {
	dir := generateInModule(t, miniDefinitions(t), generator.Options{Notes: "Dates are strings.\n\nIds are too."})

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := make([]string, 0, len(entries))
	for _, e := range entries {
		files = append(files, e.Name())
	}
	for _, want := range []string{
		"client.go", "doc.go", "common_constants.go", "common_model_item.go", "items_model_queryresult.go",
		"common_model_itemblur.go", "sync_model_union.go", "items_method_getitems.go", "image_method_setitemimage.go",
		// every operation has a generated test, and the tests share client_test.go
		"items_method_getitems_test.go", "image_method_setitemimage_test.go", "client_test.go",
		// a file named for a GOOS would only build on it
		"sync_model_linuxtype.go",
	} {
		if !slices.Contains(files, want) {
			t.Errorf("no %s among %v", want, files)
		}
	}

	t.Run("signatures", func(t *testing.T) {
		all := strings.Join(func() []string {
			out := make([]string, 0, len(files))
			for _, f := range files {
				out = append(out, read(t, dir, f))
			}
			return out
		}(), "\n")
		for _, want := range []string{
			"func (c Client) GetItems(ctx context.Context, options ...GetItemsOptions) (result GetItemsResponse, err error) {",
			"func (c Client) GetItemsComplete(ctx context.Context, options ...GetItemsOptions) (result GetItemsCompleteResult, err error) {",
			"func (c Client) GetItem(ctx context.Context, itemId string) (result GetItemResponse, err error) {",
			"func (c Client) UpdateItem(ctx context.Context, itemId string, input Item) (result UpdateItemResponse, err error) {",
			// neighbours of one type are written together, as gocritic's paramTypeCombine wants
			"func (c Client) GetItemTrack(ctx context.Context, itemId, trackId string) (result GetItemTrackResponse, err error) {",
			// an error does not open with the operation's name, which staticcheck reads as a capitalised message when the name is one word
			`return result, fmt.Errorf("at most one options struct for Search, not %d", len(options))`,
			// the document's own deprecation wording becomes Go's
			"\t// Deprecated: please use Rating instead\n\tBitrate",
			"func (c Client) GetItemImage(ctx context.Context, itemId string, imageType Kind, index int) (result GetItemImageResponse, err error) {",
			"func (c Client) SetItemImage(ctx context.Context, itemId string, imageType Kind, index int, input io.Reader, contentType string) (result SetItemImageResponse, err error) {",
			"func (c Client) PutSync(ctx context.Context, jobId int64, ratio float64, input []Item) (result PutSyncResponse, err error) {",
			`"/Items/" + url.PathEscape(itemId) + "/Images/" + url.PathEscape(string(imageType)) + "/" + strconv.Itoa(index),`,
			`"/Sync/" + strconv.FormatInt(jobId, 10) + "/" + strconv.FormatFloat(ratio, 'f', -1, 64)`,
			"StreamResponse: true,",
			`Accept: "image/*",`,
			"http.StatusNoContent,",
			"// Deprecated: the document marks this operation deprecated.",
			"// Deprecated: the document marks this parameter deprecated.",
			// response models: pointer for a struct, primitive or constant; value for the rest
			"Answer       *QueryResult\n", "*QueryResult\n", "Answer       []string\n", "Answer       json.RawMessage\n",
			"Answer       *string\n", "Answer       *Kind\n", "Answer       Union\n",
			// options on the wire
			`out.Append("isFavorite", strconv.FormatBool(*o.IsFavorite))`,
			`out.Append("ticks", strconv.FormatInt(*o.Ticks, 10))`,
			`out.Append("kind", string(o.Kind))`,
			"for _, v := range o.Kinds {\n\t\tout.Append(\"kinds\", string(v))",
			"for _, v := range o.Years {\n\t\tout.Append(\"years\", strconv.Itoa(v))",
			`out.Append("ids", client.CSV(o.Ids))`,
			`out.Append("streamOptions", client.JSONObject(o.StreamOptions))`,
			`out.Append("X-Client", o.XClient)`,
			// model fields
			"IsFolder *bool", "Children []Item",
			"func PossibleValuesForKind() []string {",
			"type Union = json.RawMessage",
			"type Linux struct{}",
			// the default client.go: the base client's authorizer the service's Auth names
			"func New(baseURL, token string, opts ...client.Option) (*Client, error) {", "c, err := client.New(baseURL, client.Bearer(token), append(slices.Clip(opts), client.WithSecrets(token))...)", "// Client is a client for Mini; each of its operations is a method.",
			`const APIVersion = "1"`,
			// the package documentation: the base client, how the lists page, the service's notes, the workarounds
			"// under common_. The requests go through the hand-written base client,\n// " + testClient + ".\n",
			"// A list operation, one whose options page with StartIndex and Limit, also has a\n// <Name>Complete method",
			"//\n// Dates are strings.\n//\n// Ids are too.\n//\n// # Workarounds\n",
			"//   - mini-fix",
			// the paged server answers in the shape the service's lists have
			`fmt.Fprintf(w, "{%q:[%s],%q:%d}", items, item, total, count)`,
		} {
			if !strings.Contains(all, want) {
				t.Errorf("the package lacks %q", want)
			}
		}
		for _, re := range []string{"`json:\"IsFolder,omitempty\"`", "`json:\"Children,omitzero\"`", "`json:\"Parent,omitempty\"`", `Parent +\*Item`, `Blur +\*ItemBlur`, `Rating +float32`, `Ticks +\*int64`, `Season +\*int `, `Episode +int `} {
			if !regexp.MustCompile(re).MatchString(all) {
				t.Errorf("the package lacks %s", re)
			}
		}
		if !strings.HasPrefix(read(t, dir, "items_method_getitems.go"), generator.Header) {
			t.Error("a generated file lacks the header")
		}
	})

	// the generated package builds on a base client, and its own tests, one
	// for every operation, pass against one
	t.Run("builds and passes its tests", func(t *testing.T) {
		goTool(t, dir, "vet")
		goTool(t, dir, "test", "-count=1")
	})

	t.Run("check", func(t *testing.T) {
		svc := miniDefinitions(t)
		n, err := generator.Check(svc, dir)
		if err != nil || n != len(svc.Operations()) {
			t.Fatalf("Check = %d, %v", n, err)
		}
		path := filepath.Join(dir, "items_method_getitems.go")
		src := strings.Replace(read(t, dir, "items_method_getitems.go"), "func (c Client) GetItemsComplete(", "func (c Client) getItemsComplete(", 1)
		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := generator.Check(svc, dir); err == nil || !strings.Contains(err.Error(), "GetItemsComplete (GET /Items)") {
			t.Errorf("Check with a method gone = %v", err)
		}
	})

	t.Run("stale files removed, hand-written kept", func(t *testing.T) {
		svc := miniDefinitions(t)
		stale := filepath.Join(dir, "sync_method_gone.go")
		kept := filepath.Join(dir, "extra_test.go")
		manual := filepath.Join(dir, "manual.go")
		for path, src := range map[string]string{stale: generator.Header + "\npackage mini\n", kept: "package mini\n", manual: "package mini\n"} {
			if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := generator.Generate(svc, generator.Options{Dir: dir, ClientImport: testClient}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(stale); !os.IsNotExist(err) {
			t.Error("a stale generated file survived")
		}
		for _, path := range []string{kept, manual} {
			if _, err := os.Stat(path); err != nil {
				t.Errorf("%s was removed: %v", path, err)
			}
		}
	})

	t.Run("hand-written file where a generated one goes refused", func(t *testing.T) {
		svc := miniDefinitions(t)
		doc := filepath.Join(dir, "doc.go")
		manual := "// Package mini is written by hand.\npackage mini\n"
		if err := os.WriteFile(doc, []byte(manual), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := generator.Generate(svc, generator.Options{Dir: dir, ClientImport: testClient}); err == nil || !strings.Contains(err.Error(), "doc.go is written by hand, and generation would overwrite it") {
			t.Errorf("Generate over a hand-written doc.go = %v", err)
		}
		if got, err := os.ReadFile(doc); err != nil || string(got) != manual { //nolint:gosec // the test's own file
			t.Errorf("the hand-written doc.go was changed: %q, %v", got, err)
		}
		if err := os.Remove(doc); err != nil {
			t.Fatal(err)
		}
		// and with it gone, generation writes its own again
		if _, err := generator.Generate(svc, generator.Options{Dir: dir, ClientImport: testClient}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRenderRejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		patch func(*definitions.Service, *generator.Options)
		want  string
	}{
		{"no base client", func(_ *definitions.Service, o *generator.Options) { o.ClientImport = "" }, "no base client to build the package on"},
		{"an auth that names no authorizer", func(s *definitions.Service, _ *generator.Options) { s.Auth = "an API key" }, `Auth "an API key" is not the name of an authorizer of ` + testClient},
		{"no auth", func(s *definitions.Service, _ *generator.Options) { s.Auth = "" }, `Auth "" is not the name of an authorizer`},
		{"bad package", func(s *definitions.Service, _ *generator.Options) { s.Package = "my-pkg" }, "is not a package name"},
		{"dangling reference", func(s *definitions.Service, _ *generator.Options) {
			s.Groups[0].Models = slices.DeleteFunc(s.Groups[0].Models, func(m definitions.Model) bool { return m.Name == "Item" })
		}, `reference to undefined type "Item"`},
		{"identifier clash", func(s *definitions.Service, _ *generator.Options) {
			for gi := range s.Groups {
				for oi := range s.Groups[gi].Operations {
					if s.Groups[gi].Operations[oi].Name == "GetKind" {
						s.Groups[gi].Operations[oi].Name = "GetItems" + "Complete"
					}
				}
			}
		}, "Client.GetItemsComplete is declared by both operation GetItems and operation GetItemsComplete"},
		{"a service value that is no name", func(_ *definitions.Service, o *generator.Options) { o.ClientService = "the service" }, `ClientService "the service" is not the name of a value in the package`},
		{"a service value named like a model", func(_ *definitions.Service, o *generator.Options) { o.ClientService = "Item" }, "Item is declared by both the service's own file and model Item"},
		{"a client that is not Go", func(_ *definitions.Service, o *generator.Options) { o.Client = "type Client struct {" }, "the config's Client is not Go source"},
		{"a client with no New", func(_ *definitions.Service, o *generator.Options) { o.Client = "type Client struct{}" }, "the config's Client does not declare New"},
		{"a client with no Client", func(_ *definitions.Service, o *generator.Options) { o.Client = "func New() {}" }, "the config's Client does not declare Client"},
		{"a client with imports", func(_ *definitions.Service, o *generator.Options) { o.Client = `import "time"` }, `it imports "time"; the generator writes the imports`},
		{"a client that declares a model's name", func(_ *definitions.Service, o *generator.Options) { o.Client = ownClient + "\nconst Item = 1\n" }, "Item is declared by both client.go and model Item"},
		{"a client that declares an operation's method", func(_ *definitions.Service, o *generator.Options) {
			o.Client = ownClient + "\nfunc (c *Client) GetItem() {}\n"
		}, "Client.GetItem is declared by both client.go and operation GetItem"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc := miniDefinitions(t)
			opts := generator.Options{ClientImport: testClient}
			tt.patch(svc, &opts)
			if _, err := generator.Render(svc, opts); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Render = %v, want containing %q", err, tt.want)
			}
		})
	}
}

// ownClient is a client.go a service's config gives in place of the default:
// a hosted API's, which knows where it lives and words its own errors.
const ownClient = `
// DefaultBaseURL is where the API lives.
const DefaultBaseURL = "https://api.example.org"

// Client is a client for the hosted API.
type Client struct {
	Client *client.Client
}

// New returns a client for the API at baseURL that authenticates with a read
// access token.
func New(baseURL, token string) (*Client, error) {
	if token == "" {
		return nil, errors.New("a read access token is required")
	}
	c, err := client.New(baseURL, client.Bearer(strings.TrimSpace(token)))
	if err != nil {
		return nil, err
	}

	return &Client{Client: c}, nil
}
`

// A service that gives its own client.go gets it, under the generated header
// and the document's version, with the imports it uses; and one with no
// lists gets no paged server in its tests and no word of paging in its docs.
//
//nolint:paralleltest // writes the testdata package the other test would remove
func TestGenerateOwnClient(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.1.0", "info": {"title": "hosted-api", "version": "3"}, "paths": {
    "/3/configuration": {"get": {"operationId": "configuration-details", "tags": ["Configuration"],
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"change_keys": {"type": "array", "items": {"type": "string"}}}}}}}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "a read access token"}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{Client: ownClient})

	client := read(t, dir, "client.go")
	for _, want := range []string{
		generator.Header + "\npackage mini\n\nimport (\n\t\"errors\"\n\t\"strings\"\n\n\t\"" + testClient + "\"\n)\n",
		`const APIVersion = "3"`, `const DefaultBaseURL = "https://api.example.org"`, "client.New(baseURL, client.Bearer(strings.TrimSpace(token)))",
	} {
		if !strings.Contains(client, want) {
			t.Errorf("client.go has no %s:\n%s", want, client)
		}
	}
	if strings.Contains(client, "Client is a client for hosted-api") {
		t.Errorf("client.go has the default client as well as the service's own:\n%s", client)
	}
	if helpers := read(t, dir, "client_test.go"); strings.Contains(helpers, "pagedServer") || strings.Contains(helpers, `"fmt"`) {
		t.Errorf("a service with no lists has a paged server in its tests:\n%s", helpers)
	}
	if doc := read(t, dir, "doc.go"); strings.Contains(doc, "Complete") {
		t.Errorf("a service with no lists documents paging:\n%s", doc)
	} else if !strings.Contains(doc, "// whose context is client.KeepAnswers(ctx) keeps it.") {
		t.Errorf("doc.go does not say a decoded answer's body is let go, nor how to keep it:\n%s", doc)
	}

	goTool(t, dir, "vet")
	goTool(t, dir, "test", "-count=1")
}

// A file is generated when it starts with the header, whichever copy of
// pandorest wrote it: the repositories that carried their own named it by its
// path, and their stale files must still be recognised once they regenerate
// with this one. A package's doc.go has no header, so that a linter sees the
// package comment in it, and is known by how it starts.
func TestGenerated(t *testing.T) {
	t.Parallel()

	for src, want := range map[string]bool{
		generator.Header + "\npackage x\n":                                     true,
		"// Package emby is a hand-written client.\npackage emby\n":            false,
		"// Code generated by sdk/pandorest; DO NOT EDIT.\n\npackage x\n":      true,
		"// Code generated by internal/pandorest; DO NOT EDIT.\n\npackage x\n": true,
		"// Code generated by mockgen; DO NOT EDIT.\n\npackage x\n":            false,
		"// Code generated by notpandorest; DO NOT EDIT.\n\npackage x\n":       false,
		"package x\n\n// Code generated by pandorest; DO NOT EDIT.\n":          false,
		// a doc.go names pandorest in its package comment and carries no header, so a linter sees the comment
		"// Package emby is a typed client for Emby Server REST API 4.10.0.40, generated by pandorest\n// from the definitions.\npackage emby\n": true,
		"package x\n": false,
		"":            false,
	} {
		if got := generator.Generated([]byte(src)); got != want {
			t.Errorf("Generated(%q) = %t, want %t", src, got, want)
		}
	}
}

// arrSpec is a document in the shape Sonarr, Radarr and Prowlarr publish: a
// list that pages by page number, a failure that answers the success shape, a
// required property, and a settings object saved whole.
const arrSpec = `{"openapi": "3.0.1", "info": {"title": "Arr", "version": "3.0.0"}, "paths": {
  "/api/v3/series/{seriesId}/history": {"get": {"tags": ["History"], "parameters": [
      {"name": "seriesId", "in": "path", "schema": {"type": "integer"}},
      {"name": "page", "in": "query", "schema": {"type": "integer", "format": "int32"}},
      {"name": "pageSize", "in": "query", "schema": {"type": "integer", "format": "int32"}}],
    "responses": {"200": {"content": {"text/plain": {"schema": {"$ref": "#/components/schemas/HistoryPage"}}, "application/json": {"schema": {"$ref": "#/components/schemas/HistoryPage"}}}}}}},
  "/api/v3/indexer/testall": {"post": {"tags": ["Indexer"], "responses": {
    "200": {"content": {"application/json": {"schema": {"type": "array", "items": {"$ref": "#/components/schemas/Record"}}}}},
    "400": {"content": {"application/json": {"schema": {"type": "array", "items": {"$ref": "#/components/schemas/Record"}}}}}}}},
  "/api/v3/config/host": {"put": {"tags": ["HostConfig"],
    "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/HostConfig"}}}},
    "responses": {"202": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/HostConfig"}}}}}}},
  "/login": {"post": {"tags": ["Authentication"], "responses": {"302": {"description": "on to where the caller was going"}}}},
  "/logout": {"get": {"tags": ["Authentication"], "responses": {"302": {"description": "to the front page"}}}}},
  "components": {"schemas": {
    "Record": {"type": "object", "required": ["title", "monitored"], "properties": {"id": {"type": "integer"}, "title": {"type": "string"}, "monitored": {"type": "boolean"}}},
    "HistoryPage": {"type": "object", "properties": {"page": {"type": "integer"}, "pageSize": {"type": "integer"}, "totalRecords": {"type": "integer"},
      "records": {"type": "array", "items": {"$ref": "#/components/schemas/Record"}}}},
    "HostConfig": {"type": "object", "properties": {"bindAddress": {"type": "string"}, "port": {"type": "integer"}, "sslPort": {"type": "integer", "nullable": true},
      "enableSsl": {"type": "boolean"}, "tags": {"type": "array", "items": {"type": "integer"}}}}}}}`

// A service words the New the generator writes without writing it: what its
// credential is called names the parameter and the refusal of an empty one,
// and its documentation is the service's own, as it is broken.
func TestNewInTheServicesWords(t *testing.T) {
	t.Parallel()

	opts := generator.Options{ClientImport: testClient, Credential: "API key", NewDoc: "New returns a client for the Arr server at baseURL (scheme and host, plus\nthe URL base when it is set up with one) that authenticates with the API\nkey from Settings > General."}
	files, err := generator.Render(miniDefinitions(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	src := string(files["client.go"])
	for _, want := range []string{
		"// New returns a client for the Arr server at baseURL (scheme and host, plus\n// the URL base when it is set up with one) that authenticates with the API\n// key from Settings > General.\nfunc New(baseURL, apiKey string, opts ...client.Option) (*Client, error) {\n",
		"\tif apiKey == \"\" {\n\t\treturn nil, errors.New(\"API key is required\")\n\t}\n",
		"c, err := client.New(baseURL, client.Bearer(apiKey), append(slices.Clip(opts), client.WithSecrets(apiKey))...)",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("client.go lacks %q:\n%s", want, src)
		}
	}
	if strings.Contains(src, "token") {
		t.Errorf("client.go still speaks of a token:\n%s", src)
	}

	// what it is called alone words the default documentation too
	opts.NewDoc = ""
	files, err = generator.Render(miniDefinitions(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	if src := string(files["client.go"]); !strings.Contains(src, "// path prefix) that authenticates with apiKey. The options are the base\n") {
		t.Errorf("the default documentation does not name the parameter:\n%s", src)
	}

	for name, tc := range map[string]struct {
		patch func(*generator.Options)
		want  string
	}{
		"a credential that makes no name":  {func(o *generator.Options) { o.Credential = "--" }, `Credential "--" makes no name for New's parameter`},
		"one that makes a name New uses":   {func(o *generator.Options) { o.Credential = "base URL" }, `Credential "base URL" makes no name for New's parameter ("baseURL")`},
		"one that makes a keyword":         {func(o *generator.Options) { o.Credential = "type" }, `Credential "type" makes no name for New's parameter`},
		"documentation of something else":  {func(o *generator.Options) { o.NewDoc = "Returns a client." }, "NewDoc must document New, and start with its name"},
		"words beside a client of its own": {func(o *generator.Options) { o.Client = ownClient }, "words the default client.go's New (Credential, NewDoc) and gives a Client of its own as well"},
	} {
		opts := generator.Options{ClientImport: testClient, Credential: "API key"}
		tc.patch(&opts)
		if _, err := generator.Render(miniDefinitions(t), opts); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Render = %v, want containing %q", name, err, tc.want)
		}
	}
}

// With InlineSingleOptions an operation with one option takes it as an
// argument: variadic when optional, plain when required, a list as its
// elements, the name kept clear of the body's own; a list that pages and an
// operation with two keep their struct. The generated tests prove the wire.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestInlineSingleOptions(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/lookup": {"get": {"operationId": "GetLookup", "tags": ["Items"], "parameters": [{"name": "term", "in": "query", "schema": {"type": "string"}}], "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"name": {"type": "string"}}}}}}}}},
    "/force": {"post": {"operationId": "PostForce", "tags": ["Items"], "parameters": [{"name": "forceSave", "in": "query", "schema": {"type": "boolean"}}], "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"name": {"type": "string"}}}}}}}}},
    "/season": {"get": {"operationId": "GetSeason", "tags": ["Items"], "parameters": [{"name": "seasonNumber", "in": "query", "required": true, "schema": {"type": "integer"}}], "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"name": {"type": "string"}}}}}}}}},
    "/byids": {"get": {"operationId": "GetByIds", "tags": ["Items"], "parameters": [{"name": "ids", "in": "query", "schema": {"type": "array", "items": {"type": "string"}}}], "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"name": {"type": "string"}}}}}}}}},
    "/typed": {"get": {"operationId": "GetTyped", "tags": ["Items"], "parameters": [{"name": "type", "in": "query", "schema": {"type": "string"}}], "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"name": {"type": "string"}}}}}}}}},
    "/reqids": {"get": {"operationId": "GetReqIds", "tags": ["Items"], "parameters": [{"name": "ids", "in": "query", "required": true, "schema": {"type": "array", "items": {"type": "string"}}}], "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"name": {"type": "string"}}}}}}}}},
    "/url": {"get": {"operationId": "GetUrl", "tags": ["Items"], "parameters": [{"name": "url", "in": "query", "schema": {"type": "string"}}], "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"name": {"type": "string"}}}}}}}}},
    "/pair": {"get": {"operationId": "GetPair", "tags": ["Items"], "parameters": [{"name": "a", "in": "query", "schema": {"type": "string"}}, {"name": "b", "in": "query", "schema": {"type": "string"}}], "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"name": {"type": "string"}}}}}}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{InlineSingleOptions: true})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"items_method_getlookup.go": {"func (c Client) GetLookup(ctx context.Context, term ...string) (result GetLookupResponse, err error) {", `return result, fmt.Errorf("at most one term for GetLookup, not %d", len(term))`, "option.Term = term[0]", "OptionsObject: option,"},
		"items_method_postforce.go": {"func (c Client) PostForce(ctx context.Context, forceSave ...bool) (", "option.ForceSave = &forceSave[0]"},
		"items_method_getseason.go": {"func (c Client) GetSeason(ctx context.Context, seasonNumber int) (", "option.SeasonNumber = &seasonNumber\n"},
		"items_method_getbyids.go":  {"func (c Client) GetByIds(ctx context.Context, ids ...string) (", "if len(ids) > 0 {\n\t\toption.Ids = ids\n\t}"},
		"items_method_gettyped.go":  {"func (c Client) GetTyped(ctx context.Context, typeOption ...string) ("},
		"items_method_getreqids.go": {"func (c Client) GetReqIds(ctx context.Context, ids []string) (", "option.Ids = ids\n"},
		"items_method_geturl.go":    {"func (c Client) GetUrl(ctx context.Context, urlOption ...string) ("},
		"items_method_getpair.go":   {"func (c Client) GetPair(ctx context.Context, options ...GetPairOptions) ("},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}
}

// A list that pages by page number alone, the page size being the server's
// (TMDB), gets a pager that learns the size from the first page; its
// generated test proves the walk.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestPagerWithoutLimit(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/popular": {"get": {"operationId": "GetPopular", "tags": ["Movies"], "parameters": [{"name": "page", "in": "query", "schema": {"type": "integer"}}, {"name": "language", "in": "query", "schema": {"type": "string"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"page": {"type": "integer"}, "results": {"type": "array", "items": {"type": "object", "properties": {"id": {"type": "integer"}}}}, "total_pages": {"type": "integer"}, "total_results": {"type": "integer"}}}}}}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", Paging: &config.Paging{Start: "page", Items: "results", Total: "total_results", ByPage: true}}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	src := read(t, dir, "movies_method_getpopular.go")
	for _, want := range []string{"func (c Client) GetPopularComplete(ctx context.Context, options ...GetPopularOptions) (result GetPopularCompleteResult, err error) {", "limit := 0\n", "if limit == 0 {\n\t\t\tlimit = len(page.Answer.Results)\n\t\t}", "len(result.Items) >= page.Answer.TotalResults"} {
		if !strings.Contains(src, want) {
			t.Errorf("the pager lacks %q:\n%s", want, src)
		}
	}
}

// With OptionsByName an options struct is set by the names its options are sent by, from text: Names lists them, and With sets one,
// whatever its type, where a query, a header and a form field are all options alike. What text cannot set, a dictionary, is left out.
// The generated tests prove each struct set by name is the one set field by field.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestOptionsByName(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/records/add": {"post": {"operationId": "AddRecord", "tags": ["Records"], "parameters": [
        {"name": "zone", "in": "query", "required": true, "schema": {"type": "string"}},
        {"name": "ttl", "in": "query", "schema": {"type": "integer"}},
        {"name": "size", "in": "query", "schema": {"type": "integer", "format": "int64"}},
        {"name": "weight", "in": "query", "schema": {"type": "number"}},
        {"name": "overwrite", "in": "query", "schema": {"type": "boolean"}},
        {"name": "type", "in": "query", "schema": {"$ref": "#/components/schemas/RecordType"}},
        {"name": "tags", "in": "query", "schema": {"type": "array", "items": {"type": "string"}}},
        {"name": "ports", "in": "query", "explode": false, "schema": {"type": "array", "items": {"type": "integer"}}},
        {"name": "types", "in": "query", "schema": {"type": "array", "items": {"$ref": "#/components/schemas/RecordType"}}},
        {"name": "labels", "in": "query", "schema": {"type": "object", "additionalProperties": {"type": "string"}}},
        {"name": "comments", "in": "query", "x-send-empty": true, "schema": {"type": "string"}},
        {"name": "X-Trace", "in": "header", "schema": {"type": "string"}}],
      "requestBody": {"content": {"application/x-www-form-urlencoded": {"schema": {"type": "object", "properties": {"password": {"type": "string"}}}}}},
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "string"}}}}}}},
    "/records/tagged": {"get": {"operationId": "GetTagged", "tags": ["Records"], "parameters": [{"name": "labels", "in": "query", "schema": {"type": "object", "additionalProperties": {"type": "string"}}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "string"}}}}}}}},
  "components": {"schemas": {"RecordType": {"type": "string", "enum": ["A", "AAAA"]}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", FormFields: true}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	// without the setting, no options struct has them
	dir := generateInModule(t, svc, generator.Options{})
	if src := read(t, dir, "records_method_addrecord.go"); strings.Contains(src, "With(") || strings.Contains(src, "Names()") {
		t.Errorf("options by name without OptionsByName:\n%s", src)
	}

	dir = generateInModule(t, svc, generator.Options{OptionsByName: true})
	if err := os.WriteFile(filepath.Join(dir, "byname_test.go"), []byte(byNameTest), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"records_method_addrecord.go": {
			`return []string{"X-Trace", "comments", "overwrite", "password", "ports", "size", "tags", "ttl", "type", "types", "weight", "zone"}`,
			"func (o AddRecordOptions) With(name, text string) (AddRecordOptions, error) {",
			"\tcase \"ttl\":\n\t\treturn o, client.SetNumber(&o.Ttl, name, text)\n",
			"\tcase \"overwrite\":\n\t\treturn o, client.SetBool(&o.Overwrite, name, text)\n",
			"\tcase \"comments\":\n\t\to.Comments = &text\n\n\t\treturn o, nil\n",
			"\tcase \"type\":\n\t\tif text != \"\" {\n\t\t\to.Type = RecordType(text)\n\t\t}\n",
			"\tcase \"tags\":\n\t\tclient.SetTexts(&o.Tags, text)\n",
			"\tcase \"ports\":\n\t\treturn o, client.SetWholes(&o.Ports, name, text)\n",
			`return o, fmt.Errorf("AddRecord takes no option %s that text can set", name)`,
		},
		"records_method_addrecord_test.go": {"func TestOperationAddRecordOptionsByName(t *testing.T) {", `{"ttl", "7"}`, "!reflect.DeepEqual(options, want)"},
		"records_method_gettagged.go":      {"func (o GetTaggedOptions) Names() []string {\n\treturn nil\n}", "func (o GetTaggedOptions) With(name, _ string) (GetTaggedOptions, error) {"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}

	dir = generateInModule(t, svc, generator.Options{OptionsByName: true, Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")

	// and on a service with ids, dates, joined lists and pagers
	dir = generateInModule(t, miniDefinitions(t), generator.Options{OptionsByName: true, Windows: true})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")
}

// byNameTest is a test written into the generated package: options filled from names and text send what the same options set field by
// field send, empty text sets nothing but for text the server reads empty, and text that does not fit is refused by the option's name.
const byNameTest = `package mini

import (
	"reflect"
	"testing"
)

func TestByName(t *testing.T) {
	t.Parallel()

	var options AddRecordOptions
	var err error
	for name, text := range map[string]string{"zone": "example.com", "ttl": "3600", "overwrite": "true", "type": "AAAA", "ports": "80, 443", "password": "hunter2", "X-Trace": "abc", "weight": "", "tags": ""} {
		if options, err = options.With(name, text); err != nil {
			t.Fatal(err)
		}
	}
	want := AddRecordOptions{Zone: "example.com", Ttl: new(3600), Overwrite: new(true), Type: RecordType("AAAA"), Ports: []int{80, 443}, Password: "hunter2", XTrace: "abc"}
	if !reflect.DeepEqual(options, want) {
		t.Errorf("options = %+v, want %+v", options, want)
	}
	if got, sent := options.ToQuery().Values(), want.ToQuery().Values(); !reflect.DeepEqual(got, sent) || options.ToForm().Values().Get("password") != "hunter2" || options.ToHeaders().Values().Get("X-Trace") != "abc" {
		t.Errorf("sent %v, want %v", got, sent)
	}

	// empty text clears what the server reads empty, and sets nothing else
	cleared, err := options.With("comments", "")
	if err != nil || cleared.Comments == nil || *cleared.Comments != "" || cleared.ToQuery().Values().Has("comments") == false {
		t.Errorf("comments set empty = %v, %v", cleared.Comments, err)
	}
	if kept, err := options.With("ttl", ""); err != nil || *kept.Ttl != 3600 {
		t.Errorf("ttl after empty text = %v, %v", kept.Ttl, err)
	}

	for name, text := range map[string]string{"ttl": "soon", "overwrite": "maybe", "ports": "80,http", "labels": "a=b", "nothing": "x"} {
		if _, err := options.With(name, text); err == nil {
			t.Errorf("%s set from %q", name, text)
		}
	}
	if options.Ttl == nil || *options.Ttl != 3600 {
		t.Error("With changed the options it was called on")
	}
}
`

// With Windows a list gets a Window method that reads rows offset to offset+limit and the list's total through the base client, in each
// way a list pages: by number with a total in a header or in the answer, by index, and by number where the server fixes the page size.
// The generated tests prove each asks for one page; a test written into the package proves the rows against servers that cap a page.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestWindows(t *testing.T) {
	list := func(id, start, limit, answer string) string {
		params := `{"name": "` + start + `", "in": "query", "schema": {"type": "integer"}}`
		if limit != "" {
			params += `, {"name": "` + limit + `", "in": "query", "schema": {"type": "integer"}}`
		}

		return `{"get": {"operationId": "` + id + `", "tags": ["Lists"], "parameters": [` + params + `], "responses": {"200": {"content": {"application/json": {"schema": ` + answer + `}}}}}}`
	}
	rows, wide := `{"type": "array", "items": {"$ref": "#/components/schemas/Row"}}`, `{"type": "integer", "format": "int64"}`
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/repos": ` + list("ListRepos", "page", "limit", rows) + `,
    "/runs": ` + list("ListRuns", "page", "limit", `{"type": "object", "properties": {"workflow_runs": `+rows+`, "total_count": {"type": "integer", "format": "int64"}}}`) + `,
    "/items": ` + list("GetItems", "startIndex", "count", `{"type": "object", "properties": {"Items": `+rows+`, "TotalRecordCount": {"type": "integer"}}}`) + `,
    "/popular": ` + list("GetPopular", "pageNumber", "", `{"type": "object", "properties": {"results": `+rows+`, "total_results": {"type": "integer"}}}`) + `,
    "/wide": ` + list("ListWide", "offset", "limit", `{"type": "object", "properties": {"offset": `+wide+`, "limit": {"type": "integer"}, "totalCount": `+wide+`, "data": `+rows+`}}`) + `,
    "/widepages": ` + list("ListWidePages", "pageIndex", "pageSize", `{"type": "object", "properties": {"rows": `+rows+`, "total": `+wide+`}}`) + `,
    "/widefixed": ` + list("ListWideFixed", "pageNo", "", `{"type": "object", "properties": {"rows": `+rows+`, "total": `+wide+`}}`) + `},
  "components": {"schemas": {"Row": {"type": "object", "properties": {"id": {"type": "integer"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", Paging: &config.Paging{Start: "page", Limit: "limit", ByPage: true, TotalHeader: "X-Total-Count", Total: "total_count"}, Pagings: []config.Paging{
		{Start: "startIndex", Limit: "count", Items: "Items", Total: "TotalRecordCount"},
		{Start: "pageNumber", Items: "results", Total: "total_results", ByPage: true},
		// a total that is a wide count with no header beside it (UniFi's totalCount), in each way a walk ends on one
		{Start: "offset", Limit: "limit", Items: "data", Total: "totalCount"},
		{Start: "pageIndex", Limit: "pageSize", Items: "rows", Total: "total", ByPage: true},
		{Start: "pageNo", Items: "rows", Total: "total", ByPage: true},
	}}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range svc.Operations() {
		if o.Pageable == nil || (o.Pageable.TotalField == "") != (o.Name == "ListRepos") {
			t.Fatalf("%s pages as %+v", o.Name, o.Pageable)
		}
	}

	// without the setting, no list has one
	dir := generateInModule(t, svc, generator.Options{})
	if src := read(t, dir, "lists_method_listrepos.go") + read(t, dir, "lists_method_listrepos_test.go") + read(t, dir, "doc.go"); strings.Contains(src, "Window") {
		t.Errorf("a window without Windows:\n%s", src)
	}

	dir = generateInModule(t, svc, generator.Options{Windows: true})
	if err := os.WriteFile(filepath.Join(dir, "windows_test.go"), []byte(windowsTest), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"lists_method_listrepos.go":      {"type ListReposWindowResult struct {", "func (c Client) ListReposWindow(ctx context.Context, offset, limit int, options ...ListReposOptions) (result ListReposWindowResult, err error) {", "client.WindowByNumber(offset, limit, 1, limit, func(number, size int) (client.Page[Row], error) {", "option.Page = &number\n\t\toption.Limit = &size\n", `total, known := client.HeaderCount(page.HttpResponse, "X-Total-Count")`},
		"lists_method_listruns.go":       {"if !known {", "total, known = int(page.Answer.TotalCount), int(page.Answer.TotalCount) >= len(page.Answer.WorkflowRuns)"},
		"lists_method_getitems.go":       {"client.WindowByIndex(offset, limit, func(start, size int) (client.Page[Row], error) {", "option.StartIndex = &start\n\t\toption.Count = &size\n", "Known: page.Answer.TotalRecordCount >= len(page.Answer.Items)}"},
		"lists_method_getpopular.go":     {"client.WindowByNumber(offset, limit, 1, 0, func(number, _ int) (client.Page[Row], error) {"},
		"lists_method_listwide.go":       {"if len(page.Answer.Data) < size || int(page.Answer.TotalCount) > 0 && start >= int(page.Answer.TotalCount) || int(page.Answer.TotalCount) <= 0 && len(page.Answer.Data) < limit {", "Total: int(page.Answer.TotalCount), Known: int(page.Answer.TotalCount) >= len(page.Answer.Data)}"},
		"lists_method_listwidepages.go":  {"int(page.Answer.Total) > 0 && number*limit >= int(page.Answer.Total) {"},
		"lists_method_listwidefixed.go":  {"int(page.Answer.Total) > 0 && len(result.Items) >= int(page.Answer.Total) {"},
		"lists_method_getitems_test.go":  {`c.GetItemsWindow(t.Context(), 0, 1, GetItemsOptions{})`, `!slices.Equal(*starts, []string{"0"})`},
		"lists_method_listrepos_test.go": {`!slices.Equal(*starts, []string{"1"})`},
		"doc.go":                         {"A <Name>Window loads results offset to offset+limit"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}

	dir = generateInModule(t, svc, generator.Options{Windows: true, Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
}

// A document that writes a choice of records as a record naming its members by a field's value, each member built from it with allOf
// (UniFi), generates the choice as a union and each member whole: a test written into the package reads a list of them, each as its
// own member, and sends one back.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestRecordsMadeOfParts(t *testing.T) {
	ref := func(name string) string { return `{"$ref": "#/components/schemas/` + name + `"}` }
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/rules": {"get": {"operationId": "ListRules", "tags": ["Rules"], "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"data": {"type": "array", "items": ` + ref("Rule") + `}}}}}}}},
      "post": {"operationId": "CreateRule", "tags": ["Rules"], "requestBody": {"content": {"application/json": {"schema": ` + ref("Rule") + `}}}, "responses": {"200": {"content": {"application/json": {"schema": ` + ref("Rule") + `}}}}}}},
  "components": {"schemas": {
    "Rule": {"type": "object", "required": ["type"], "properties": {"type": {"type": "string"}, "name": {"type": "string"}, "filter": {}},
      "discriminator": {"propertyName": "type", "mapping": {"IPV4": "#/components/schemas/IPRule", "MAC": "#/components/schemas/MACRule", "ANY": "#/components/schemas/AnyRule"}}},
    "IPRule": {"allOf": [` + ref("Rule") + `, {"type": "object", "properties": {"filter": ` + ref("Endpoint") + `, "ports": {"type": "array", "items": {"type": "integer"}}}}]},
    "MACRule": {"allOf": [` + ref("Rule") + `, {"type": "object", "properties": {"mac": {"type": "string"}}}]},
    "AnyRule": {"allOf": [` + ref("Rule") + `]},
    "Endpoint": {"type": "object", "properties": {"address": {"type": "string"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", TypedUnions: true}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	dir := generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "rules_test.go"), []byte(rulesTest), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"rules_model_rule.go":     {"type Rule struct {\n\tclient.Union\n}", `func (u Rule) Kind() string { return u.Union.Kind("type") }`, `return client.UnionAs[IPRule](u.Union, "type", "IPV4")`, "AsAnyRule() (AnyRule, error)"},
		"common_model_iprule.go":  {"Filter *Endpoint", "Name   string", "Ports  []int", "Type   string"},
		"common_model_anyrule.go": {"Filter any", "Name   string", "Type   string"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}

	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
}

// rulesTest is a test written into the generated package: a server lists one rule of each kind, read as its own member with the
// fields only that member has, and takes one sent as a member.
const rulesTest = `package mini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/katbyte/pandorest/client"
)

func TestRules(t *testing.T) {
	t.Parallel()

	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			sent = string(body)
			_, _ = w.Write(body)

			return
		}
		_, _ = w.Write([]byte("{\"data\": [{\"type\": \"IPV4\", \"name\": \"web\", \"filter\": {\"address\": \"10.0.0.1\"}, \"ports\": [80, 443]}, {\"type\": \"MAC\", \"name\": \"printer\", \"mac\": \"aa:bb\"}, {\"type\": \"ANY\", \"name\": \"rest\"}, {\"type\": \"NEW\"}]}"))
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}

	listed, err := c.ListRules(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	rules := listed.Answer.Data
	if len(rules) != 4 || rules[0].Kind() != "IPV4" || rules[1].Kind() != "MAC" || rules[2].Kind() != "ANY" || rules[3].Kind() != "NEW" {
		t.Fatalf("the rules = %+v", rules)
	}
	if ip, err := rules[0].AsIPRule(); err != nil || ip.Name != "web" || ip.Filter.Address != "10.0.0.1" || len(ip.Ports) != 2 || ip.Ports[1] != 443 {
		t.Errorf("the IP rule = %+v, %v", ip, err)
	}
	if mac, err := rules[1].AsMACRule(); err != nil || mac.Name != "printer" || mac.Mac != "aa:bb" {
		t.Errorf("the MAC rule = %+v, %v", mac, err)
	}
	if anyRule, err := rules[2].AsAnyRule(); err != nil || anyRule.Name != "rest" {
		t.Errorf("the plain rule = %+v, %v", anyRule, err)
	}
	// a rule of one kind is not handed over as another, nor is one of a kind the document does not name
	if _, err := rules[1].AsIPRule(); err == nil {
		t.Error("a MAC rule was handed over as an IP rule")
	}
	if _, err := rules[3].AsAnyRule(); err == nil {
		t.Error("a rule of a kind the document does not name was handed over")
	}

	union, err := client.UnionOf(MACRule{Type: "MAC", Name: "phone", Mac: "cc:dd"})
	if err != nil {
		t.Fatal(err)
	}
	made, err := c.CreateRule(t.Context(), Rule{Union: union})
	if err != nil {
		t.Fatal(err)
	}
	if mac, err := made.Answer.AsMACRule(); err != nil || mac.Mac != "cc:dd" || sent != "{\"mac\":\"cc:dd\",\"name\":\"phone\",\"type\":\"MAC\"}" {
		t.Errorf("the rule made = %+v, %v; the server read %s", mac, err, sent)
	}
}
`

// With Flags every yes or no in a record or an answer is a client.Flag, which reads the 1 and 0 Proxmox VE writes: by value in a
// record only answered, by pointer in one sent, in a list, and as a whole answer. An option stays a plain bool and goes out as 1 or
// 0, since Proxmox VE refuses true there. A generated test answers a whole one as 1, and a test written into the package reads a
// record of both spellings and sends one.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestFlags(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/guests": {"get": {"operationId": "ListGuests", "tags": ["Guests"], "parameters": [{"name": "full", "in": "query", "schema": {"type": "boolean"}}],
        "responses": {"200": {"content": {"application/json": {"schema": {"type": "array", "items": {"$ref": "#/components/schemas/Guest"}}}}}}},
      "post": {"operationId": "CreateGuest", "tags": ["Guests"], "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/NewGuest"}}}},
        "responses": {"200": {"content": {"application/json": {"schema": {"type": "boolean"}}}}}}}},
  "components": {"schemas": {
    "Guest": {"type": "object", "properties": {"name": {"type": "string"}, "template": {"type": "boolean"}, "shared": {"type": "boolean"}, "locks": {"type": "array", "items": {"type": "boolean"}}}},
    "NewGuest": {"type": "object", "properties": {"name": {"type": "string"}, "start": {"type": "boolean"}, "protect": {"type": "boolean"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}

	// without the setting they are plain
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	if src := read(t, dir, "guests_model_guest.go") + read(t, dir, "guests_model_newguest.go"); strings.Contains(src, "Flag") || !strings.Contains(src, "Template bool") {
		t.Errorf("a flag without Flags:\n%s", src)
	}

	cfg.Flags = true
	if svc, err = importer.FromSpec(cfg, spec, nil, nil); err != nil {
		t.Fatal(err)
	}
	dir = generateInModule(t, svc, generator.Options{OptionsByName: true})
	if err := os.WriteFile(filepath.Join(dir, "flags_test.go"), []byte(flagsTest), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"guests_model_guest.go":             {"Locks    []client.Flag `json:\"locks,omitzero\"`", "Shared   client.Flag   `json:\"shared\"`", "Template client.Flag   `json:\"template\"`"},
		"guests_model_newguest.go":          {"Protect *client.Flag `json:\"protect,omitempty\"`", "Start   *client.Flag `json:\"start,omitempty\"`"},
		"guests_method_listguests.go":       {"Full *bool", `out.Append("full", client.OneOrZero(*o.Full))`, "client.SetBool(&o.Full, name, text)"},
		"guests_method_createguest.go":      {"Answer       *client.Flag"},
		"guests_method_createguest_test.go": {`newOperationServer(t, 200, "application/json", "1")`},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}

	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
}

// flagsTest is a test written into the generated package: a server that answers its flags as Proxmox VE does, 1 and 0 beside a true,
// read into a record whose flags work as bools, and a record sent with a flag switched off, which goes as false.
const flagsTest = `package mini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/katbyte/pandorest/client"
)

func TestFlags(t *testing.T) {
	t.Parallel()

	var sent, asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			sent = string(body)
			_, _ = w.Write([]byte("1"))

			return
		}
		asked += r.URL.RawQuery + " "
		_, _ = w.Write([]byte("[{\"name\": \"web\", \"template\": 1, \"shared\": 0, \"locks\": [1, 0, true]}, {\"name\": \"db\", \"template\": false, \"shared\": \"1\"}]"))
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}

	listed, err := c.ListGuests(t.Context(), ListGuestsOptions{Full: new(true)})
	if err != nil {
		t.Fatal(err)
	}
	// an option is a plain yes or no to the caller and 1 or 0 to the server, and none when it is left out
	if _, err := c.ListGuests(t.Context(), ListGuestsOptions{Full: new(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListGuests(t.Context()); err != nil {
		t.Fatal(err)
	}
	if asked != "full=1 full=0  " {
		t.Errorf("the server was asked %q", asked)
	}
	guests := listed.Answer
	if len(guests) != 2 || !guests[0].Template || guests[0].Shared || len(guests[0].Locks) != 3 || !guests[0].Locks[0] || guests[0].Locks[1] || !guests[0].Locks[2] || guests[1].Template || !guests[1].Shared {
		t.Fatalf("the guests = %+v", guests)
	}
	if plain := bool(guests[0].Template); !plain {
		t.Error("a flag as a bool is not what it was")
	}

	made, err := c.CreateGuest(t.Context(), NewGuest{Name: "new", Start: new(client.Flag(false)), Protect: new(client.Flag(true))})
	if err != nil {
		t.Fatal(err)
	}
	if made.Answer == nil || !*made.Answer || sent != "{\"name\":\"new\",\"protect\":true,\"start\":false}" {
		t.Errorf("made = %v; the server read %s", made.Answer, sent)
	}
}
`

// A property the document marks as a run of numbered keys (Proxmox VE's net[n], sent as net0, net1) is a map by number, read from and
// written as those keys, beside a plain field whose name begins the same way. A test written into the package reads a guest with a
// gap in its numbers and sends one; with ExtraKeys too, a key that is neither a field nor numbered is kept beside them.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestNumberedKeys(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/guest": {"get": {"operationId": "GetGuest", "tags": ["Guests"], "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Guest"}}}}}},
      "put": {"operationId": "SetGuest", "tags": ["Guests"], "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Guest"}}}}, "responses": {"200": {"content": {"application/json": {"schema": {"type": "string"}}}}}}}},
  "components": {"schemas": {
    "Guest": {"type": "object", "required": ["net[n]"], "additionalProperties": true, "properties": {"name": {"type": "string"}, "numa": {"type": "boolean"},
      "net[n]": {"type": "string", "x-numbered": true, "description": "A network card."}, "numa[n]": {"type": "string", "x-numbered": true}, "cores[n]": {"type": "integer", "x-numbered": true},
      "plain[n]": {"type": "string"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", SendRequired: true}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range svc.Models()["Guest"].Fields {
		if marked := f.Name == "NetN" || f.Name == "NumaN" || f.Name == "CoresN"; f.Numbered != marked || f.Numbered && f.Required {
			t.Errorf("%s numbered %t required %t", f.Name, f.Numbered, f.Required)
		}
	}

	dir := generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "numbered_test.go"), []byte(numberedTest), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	src := read(t, dir, "guests_model_guest.go")
	for _, want := range []string{"\t// A network card.\n\tNetN   map[int]string `json:\"-\"`", "CoresN map[int]int `json:\"-\"`", "PlainN string         `json:\"plain[n],omitempty\"`", `return client.MarshalNumbered(plain(m), client.Numbered("cores", &m.CoresN), client.Numbered("net", &m.NetN), client.Numbered("numa", &m.NumaN))`, `return client.UnmarshalNumbered(data, (*plain)(m), client.Numbered("cores", &m.CoresN), client.Numbered("net", &m.NetN), client.Numbered("numa", &m.NumaN))`} {
		if !strings.Contains(src, want) {
			t.Errorf("the record lacks %q:\n%s", want, src)
		}
	}

	// with the keys beyond its fields kept too, one pair of methods reads and writes both
	cfg.ExtraKeys = true
	if svc, err = importer.FromSpec(cfg, spec, nil, nil); err != nil {
		t.Fatal(err)
	}
	dir = generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "numbered_test.go"), []byte(numberedTest+numberedExtraTest), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")
	if src := read(t, dir, "guests_model_guest.go"); !strings.Contains(src, `client.MarshalExtra(plain(m), m.Extra, client.Numbered("cores", &m.CoresN), `) || !strings.Contains(src, `m.Extra, err = client.UnmarshalExtra(data, (*plain)(m), client.Numbered("cores", &m.CoresN), `) || strings.Contains(src, "MarshalNumbered") {
		t.Errorf("a record with both:\n%s", src)
	}

	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
}

// numberedTest is a test written into the generated package: a guest read with a gap in its cards' numbers and a plain numa beside
// its numbered ones, and one sent with two cards.
const numberedTest = `package mini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func numberedServer(t *testing.T, sent *string) *Client {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut {
			body, _ := io.ReadAll(r.Body)
			*sent = string(body)
			_, _ = w.Write([]byte("\"ok\""))

			return
		}
		_, _ = w.Write([]byte("{\"name\": \"web\", \"numa\": true, \"numa0\": \"cpus=0\", \"net0\": \"virtio\", \"net2\": \"e1000\", \"cores1\": 4, \"other\": \"kept\"}"))
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestNumbered(t *testing.T) {
	t.Parallel()

	var sent string
	c := numberedServer(t, &sent)
	read, err := c.GetGuest(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	guest := read.Answer
	if guest.Name != "web" || guest.Numa == nil || !*guest.Numa || len(guest.NetN) != 2 || guest.NetN[0] != "virtio" || guest.NetN[2] != "e1000" || guest.NumaN[0] != "cpus=0" || guest.CoresN[1] != 4 {
		t.Fatalf("the guest = %+v", guest)
	}

	if _, err := c.SetGuest(t.Context(), Guest{Name: "new", NetN: map[int]string{0: "virtio", 1: "e1000"}}); err != nil {
		t.Fatal(err)
	}
	if sent != "{\"name\":\"new\",\"net0\":\"virtio\",\"net1\":\"e1000\"}" {
		t.Errorf("the server read %s", sent)
	}
}
`

// numberedExtraTest is added for a record that keeps its other keys too: the one key that is neither a field nor numbered is kept.
const numberedExtraTest = `
func TestNumberedBesideExtra(t *testing.T) {
	t.Parallel()

	var sent string
	c := numberedServer(t, &sent)
	read, err := c.GetGuest(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if guest := read.Answer; len(guest.Extra) != 1 || guest.Extra["other"] != "kept" || guest.NetN[2] != "e1000" {
		t.Fatalf("the guest = %+v", guest)
	}

	if _, err := c.SetGuest(t.Context(), *read.Answer); err != nil {
		t.Fatal(err)
	}
	if sent != "{\"cores1\":4,\"name\":\"web\",\"net0\":\"virtio\",\"net2\":\"e1000\",\"numa\":true,\"numa0\":\"cpus=0\",\"other\":\"kept\"}" {
		t.Errorf("the server read %s", sent)
	}
}
`

// A number the document marks as one the server may write as text is a client.Integer or a client.Decimal, which read "3" as well as
// 3: by value, in a list, and by pointer where its null is kept. The generated tests answer each as text, and a test written into the
// package reads a job of both spellings and sends one back as numbers.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestNumbersAsText(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/jobs": {"get": {"operationId": "ListJobs", "tags": ["Jobs"], "parameters": [{"name": "limit", "in": "query", "schema": {"type": "integer", "format": "number-as-text"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "array", "items": {"$ref": "#/components/schemas/Job"}}}}}}},
      "post": {"operationId": "CreateJob", "tags": ["Jobs"], "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Job"}}}}, "responses": {"200": {"content": {"application/json": {"schema": {"type": "integer", "format": "number-as-text"}}}}}}}},
  "components": {"schemas": {
    "Job": {"type": "object", "properties": {"name": {"type": "string"}, "keep-last": {"type": "integer", "format": "number-as-text"}, "load": {"type": "number", "format": "number-as-text"},
      "sizes": {"type": "array", "items": {"type": "integer", "format": "number-as-text"}}, "plain": {"type": "integer"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "numbers_test.go"), []byte(numbersTest), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"jobs_model_job.go":             {"KeepLast client.Integer   `json:\"keep-last,omitempty\"`", "Load     client.Decimal   `json:\"load,omitempty\"`", "Sizes    []client.Integer `json:\"sizes,omitzero\"`", "Plain    int              `json:\"plain,omitempty\"`"},
		"jobs_method_listjobs.go":       {"Limit *int"},
		"jobs_method_createjob.go":      {"Answer       *client.Integer"},
		"jobs_method_createjob_test.go": {`newOperationServer(t, 200, "application/json", "\"7\"")`},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}

	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
}

// numbersTest is a test written into the generated package: jobs answered with their numbers as text and as numbers, and one sent,
// which goes as numbers.
const numbersTest = `package mini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/katbyte/pandorest/client"
)

func TestNumbers(t *testing.T) {
	t.Parallel()

	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			sent = string(body)
			_, _ = w.Write([]byte("\"12\""))

			return
		}
		_, _ = w.Write([]byte("[{\"name\": \"nightly\", \"keep-last\": \"3\", \"load\": \"0.41\", \"sizes\": [\"1\", 2], \"plain\": 5}, {\"name\": \"weekly\", \"keep-last\": 7, \"load\": 2}]"))
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}

	listed, err := c.ListJobs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	jobs := listed.Answer
	if len(jobs) != 2 || jobs[0].KeepLast != 3 || jobs[0].Load != 0.41 || len(jobs[0].Sizes) != 2 || jobs[0].Sizes[0] != 1 || jobs[0].Sizes[1] != 2 || jobs[0].Plain != 5 || jobs[1].KeepLast != 7 || jobs[1].Load != 2 {
		t.Fatalf("the jobs = %+v", jobs)
	}
	if days := int(jobs[0].KeepLast) + jobs[0].Plain; days != 8 {
		t.Errorf("a number read from text as an int = %d", days)
	}

	made, err := c.CreateJob(t.Context(), Job{Name: "new", KeepLast: 4, Load: 1.5, Sizes: []client.Integer{9}})
	if err != nil {
		t.Fatal(err)
	}
	if made.Answer == nil || *made.Answer != 12 || sent != "{\"keep-last\":4,\"load\":1.5,\"name\":\"new\",\"sizes\":[9]}" {
		t.Errorf("made = %+v; the server read %s", made, sent)
	}
}
`

// windowsTest is a test written into the generated package: nine rows behind servers that page as real ones do, each read a window at
// a time through the generated method, which must give the rows asked for and the true total.
const windowsTest = `package mini

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestWindows(t *testing.T) {
	t.Parallel()

	const rows = 9
	slice := func(start, size int) []Row {
		out := []Row{}
		for i := start; i < min(start+size, rows); i++ {
			out = append(out, Row{Id: i})
		}

		return out
	}
	number := func(r *http.Request, name string) int {
		n, _ := strconv.Atoi(r.URL.Query().Get(name))

		return n
	}
	mux := http.NewServeMux()
	// a total in a header, and never more than 2 a page whatever is asked for
	mux.HandleFunc("/repos", func(w http.ResponseWriter, r *http.Request) {
		size := min(number(r, "limit"), 2)
		w.Header().Set("X-Total-Count", strconv.Itoa(rows))
		_ = json.NewEncoder(w).Encode(slice((number(r, "page")-1)*size, size))
	})
	// no header, the total in the answer, and never more than 2 a page
	mux.HandleFunc("/runs", func(w http.ResponseWriter, r *http.Request) {
		size := min(number(r, "limit"), 2)
		_ = json.NewEncoder(w).Encode(map[string]any{"workflow_runs": slice((number(r, "page")-1)*size, size), "total_count": rows})
	})
	// by index, never more than 3 at once, and a total that is always 0
	mux.HandleFunc("/items", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"Items": slice(number(r, "startIndex"), min(number(r, "count"), 3)), "TotalRecordCount": 0})
	})
	// pages of 4, the server's own length
	mux.HandleFunc("/popular", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"results": slice((number(r, "pageNumber")-1)*4, 4), "total_results": rows})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}

	for _, w := range []struct{ offset, limit int }{{0, 3}, {3, 4}, {5, 1}, {7, 5}, {8, 1}, {9, 2}, {20, 3}} {
		want := slice(w.offset, w.limit)
		check := func(name string, items []Row, total int, err error) {
			t.Helper()

			same := len(items) == len(want)
			for i := range want {
				same = same && items[i].Id == want[i].Id
			}
			if err != nil || !same || total != rows {
				t.Errorf("%s rows %d to %d = %v of %d, %v; want %v of %d", name, w.offset, w.offset+w.limit, items, total, err, want, rows)
			}
		}

		repos, err := c.ListReposWindow(t.Context(), w.offset, w.limit)
		check("repos", repos.Items, repos.Total, err)
		runs, err := c.ListRunsWindow(t.Context(), w.offset, w.limit)
		check("runs", runs.Items, runs.Total, err)
		items, err := c.GetItemsWindow(t.Context(), w.offset, w.limit)
		check("items", items.Items, items.Total, err)
		popular, err := c.GetPopularWindow(t.Context(), w.offset, w.limit)
		check("popular", popular.Items, popular.Total, err)
	}

	if _, err := c.ListReposWindow(t.Context(), 0, 0); err == nil {
		t.Error("a window with no limit loaded")
	}
}
`

// A service that gives the layouts its dates are written in has them as Time
// and Day: fields left out when zero, options sent in the first layout, and
// A service whose pages count from 0 says so with FirstPage, and its pager
// asks for page 0 first and counts the pages it has loaded from there; the
// generated tests expect the same. A list of the service's second paging
// shape is tested against an answer in its own names, not the first shape's.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestFirstPage(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/items": {"get": {"operationId": "GetItems", "tags": ["Items"], "parameters": [{"name": "page", "in": "query", "schema": {"type": "integer"}}, {"name": "limit", "in": "query", "schema": {"type": "integer"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"results": {"type": "array", "items": {"type": "object", "properties": {"id": {"type": "integer"}}}}, "total": {"type": "integer"}}}}}}}}},
    "/sessions": {"get": {"operationId": "GetSessions", "tags": ["Items"], "parameters": [{"name": "page", "in": "query", "schema": {"type": "integer"}}, {"name": "itemsPerPage", "in": "query", "schema": {"type": "integer"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"sessions": {"type": "array", "items": {"type": "object", "properties": {"id": {"type": "integer"}}}}, "total": {"type": "integer"}}}}}}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", Paging: &config.Paging{Start: "page", Limit: "limit", Items: "results", Total: "total", ByPage: true, FirstPage: new(0)}, Pagings: []config.Paging{{Start: "page", Limit: "itemsPerPage", Items: "sessions", Total: "total", ByPage: true, FirstPage: new(0)}}}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"items_method_getitems.go":         {"\tnumber := 0\n\tif option.Page != nil && *option.Page > 0 {\n\t\tnumber = *option.Page\n\t}\n\toption.Page = &number\n", "page.Answer.Total > 0 && (number+1)*limit >= page.Answer.Total {"},
		"items_method_getitems_test.go":    {`{"total reached", 2, 9, GetItemsOptions{Limit: new(1)}, 2, []string{"0", "1"}},`, `{"short page", 0, 9, GetItemsOptions{Limit: new(2)}, 1, []string{"0"}},`, `pagedServer(t, "page", "results", "total", "{}", tc.total, tc.pages)`},
		"items_method_getsessions_test.go": {`pagedServer(t, "page", "sessions", "total", "{}", tc.total, tc.pages)`},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}
}

// A record with a Name and an Id gets GetName and GetId, so one piece of code
// can take records of several types; a record lacking either, or one with a
// field already so named, gets neither.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestAccessors(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/items": {"get": {"operationId": "GetItems", "tags": ["Items"], "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Item"}}}}}}},
    "/tags": {"get": {"operationId": "GetTags", "tags": ["Items"], "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Tag"}}}}}}},
    "/odd": {"get": {"operationId": "GetOdd", "tags": ["Items"], "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Odd"}}}}}}}},
  "components": {"schemas": {
    "Item": {"type": "object", "properties": {"name": {"type": "string", "nullable": true}, "id": {"type": "integer"}}},
    "Tag": {"type": "object", "properties": {"name": {"type": "string"}, "id": {"type": "string"}}},
    "Odd": {"type": "object", "properties": {"name": {"type": "string"}, "id": {"type": "integer"}, "getName": {"type": "string"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", KeepNull: []string{"Item.name"}}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "accessors_test.go"), []byte(`package mini

import "testing"

type named interface{ GetName() string }

func TestAccessors(t *testing.T) {
	t.Parallel()

	for _, r := range []named{Item{}, Item{Name: new("a")}, Tag{Name: "b", Id: "t1"}} {
		_ = r.GetName()
	}
	if (Item{Id: 3}).GetId() != 3 || (Tag{Id: "t1"}).GetId() != "t1" || (Item{}).GetName() != "" || (Item{Name: new("a")}).GetName() != "a" {
		t.Error("an accessor does not answer its field")
	}
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")
	if src := read(t, dir, "items_model_odd.go"); strings.Contains(src, "GetName()") {
		t.Errorf("a record with a GetName field got an accessor:\n%s", src)
	}
}

// A record named as the service's Settings gets the functions that read one of a list of them by name and set them by name, each value
// made what its setting holds; a record without what they read fails the import.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestSettings(t *testing.T) {
	spec := func(field string) *openapi.Spec {
		spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/indexer": {"get": {"operationId": "GetIndexer", "tags": ["Indexer"], "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/IndexerResource"}}}}}}}},
  "components": {"schemas": {
    "IndexerResource": {"type": "object", "properties": {"id": {"type": "integer"}, "fields": {"type": "array", "items": {"$ref": "#/components/schemas/Field"}}}},
    "Field": {"type": "object", "properties": {"name": {"type": "string"}, "type": {"type": "string"}, ` + field + `, "selectOptions": {"type": "array", "items": {"$ref": "#/components/schemas/SelectOption"}}}},
    "SelectOption": {"type": "object", "properties": {"name": {"type": "string"}, "value": {"type": "integer"}}}}}}`))
		if err != nil {
			t.Fatal(err)
		}

		return spec
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", Settings: "Field"}

	if _, err := importer.FromSpec(cfg, spec(`"value": {"type": "string"}`), nil, nil); err == nil || !strings.Contains(err.Error(), "the config's Settings names Field, which needs a text name and type and a value of any kind") {
		t.Errorf("a Settings record whose value is text = %v", err)
	}
	if _, err := importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Settings: "Setting"}, spec(`"value": {}`), nil, nil); err == nil || !strings.Contains(err.Error(), "the config's Settings names Setting, and the document has no object schema by that name") {
		t.Errorf("a Settings record the document lacks = %v", err)
	}

	svc, err := importer.FromSpec(cfg, spec(`"value": {}`), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "settings_test.go"), []byte(`package mini

import (
	"strings"
	"testing"
)

func TestSettings(t *testing.T) {
	t.Parallel()

	fields := []Field{
		{Name: "baseUrl", Type: "textbox", Value: "http://a"},
		{Name: "seedRatio", Type: "number", Value: 1.5},
		{Name: "categories", Type: "select", Value: []any{2000.0, 5000.0}, SelectOptions: []SelectOption{{Name: "Movies", Value: 2000}, {Name: "TV", Value: 5000}}},
		{Name: "priority", Type: "select", SelectOptions: []SelectOption{{Name: "Low", Value: 0}, {Name: "High", Value: 1}}},
		{Name: "enabled", Type: "checkbox", Value: false},
		{Name: "notes", Type: "info"},
	}
	if FieldText(fields, " BASEURL ") != "http://a" || FieldText(fields, "base_url") != "http://a" || FieldText(fields, "missing") != "" || FieldText(fields, "seedRatio") != "1.5" {
		t.Error("FieldText does not read the value as text")
	}
	if n, ok := FieldNumber(fields, "seedRatio"); !ok || n != 1.5 {
		t.Errorf("FieldNumber = %v, %v", n, ok)
	}
	if got := FieldNumbers(fields, "categories"); len(got) != 2 || got[1] != 5000 {
		t.Errorf("FieldNumbers = %v", got)
	}

	if err := SetFields(fields, map[string]any{"seedRatio": "2.5", "priority": "high", "enabled": "true", "baseUrl": "http://b"}); err != nil {
		t.Fatal(err)
	}
	if FieldNamed(fields, "seedRatio").Value != 2.5 || FieldNamed(fields, "priority").Value != 1 || FieldNamed(fields, "baseUrl").Value != "http://b" {
		t.Errorf("SetFields left %+v", fields)
	}
	if enabled, ok := FieldNamed(fields, "enabled").Value.(bool); !ok || !enabled {
		t.Errorf("SetFields left the checkbox %#v", FieldNamed(fields, "enabled").Value)
	}
	if err := SetFields(fields, map[string]any{"seedRatoi": 1}); err == nil || err.Error() != "no setting \"seedRatoi\" (have: baseUrl, seedRatio, categories, priority, enabled)" {
		t.Errorf("a name no setting has = %v", err)
	}
	if err := SetFields(fields, map[string]any{"priority": "urgent"}); err == nil || !strings.Contains(err.Error(), "setting priority: \"urgent\" is not one of: Low, High") {
		t.Errorf("a choice not offered = %v", err)
	}
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")
}

// the generated tests prove both on the wire.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestDates(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/items": {"get": {"operationId": "GetItems", "tags": ["Items"], "parameters": [{"name": "since", "in": "query", "schema": {"type": "string", "format": "date-time"}}, {"name": "born", "in": "query", "schema": {"type": "string", "format": "date"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Item"}}}}}}},
    "/items/{when}": {"get": {"operationId": "GetItemAt", "tags": ["Items"], "parameters": [{"name": "when", "in": "path", "required": true, "schema": {"type": "string", "format": "date-time"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Item"}}}}}}}},
  "components": {"schemas": {"Item": {"type": "object", "properties": {"name": {"type": "string"}, "created": {"type": "string", "format": "date-time"}, "born": {"type": "string", "format": "date"}, "plain": {"type": "string"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", Dates: config.Dates{Send: "2006-01-02T15:04:05.0000000Z07:00", Read: []string{time.RFC3339Nano}}, Days: config.Dates{Send: time.DateOnly}}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{ClientService: "service"})
	writeServiceFile(t, dir)
	// the service's own file may pick a layout per parameter; proven here before the parallel tests run
	if err := os.WriteFile(filepath.Join(dir, "override_test.go"), []byte(`package mini

import (
	"testing"
	"time"
)

//nolint:paralleltest // sets the service's hook, which the parallel tests must not see
func TestSendDateAs(t *testing.T) {
	service.SendDateAs = func(operation, parameter string) string {
		if operation == "GetItems" && parameter == "since" {
			return "2006-01-02"
		}
		return ""
	}
	defer func() { service.SendDateAs = nil }()

	c, s := newOperationServer(t, 200, "application/json", "{}")
	if _, err := c.GetItems(t.Context(), GetItemsOptions{Since: Time{Time: time.Date(2024, time.March, 4, 5, 6, 7, 0, time.UTC)}, Born: Day{Time: time.Date(2024, time.March, 4, 0, 0, 0, 0, time.UTC)}}); err != nil {
		t.Fatal(err)
	}
	r, _ := s.only(t)
	if got := r.URL.Query(); got.Get("since") != "2024-03-04" || got.Get("born") != "2024-03-04" {
		t.Errorf("query = %q", r.URL.RawQuery)
	}
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"time.go":                   {"type Time struct{ time.Time }", "func sendDateAs(operation, parameter string) string {", "if service.SendDateAs == nil {", "func (t Time) As(layout string) string {", "type Day struct{ time.Time }", `var timeLayouts = []string{"2006-01-02T15:04:05.0000000Z07:00", "2006-01-02T15:04:05.999999999Z07:00"}`, `var dayLayouts = []string{"2006-01-02"}`, "client.ParseTime(data, timeLayouts)"},
		"items_model_item.go":       {"Created Time   `json:\"created,omitzero\"`", "Born    Day    `json:\"born,omitzero\"`", "Plain   string `json:\"plain,omitempty\"`"},
		"items_method_getitems.go":  {"Since Time", "Born  Day", "if !o.Since.IsZero() {\n\t\tout.Append(\"since\", o.Since.As(sendDateAs(\"GetItems\", \"since\")))", "if !o.Born.IsZero() {\n\t\tout.Append(\"born\", o.Born.As(sendDateAs(\"GetItems\", \"born\")))"},
		"items_method_getitemat.go": {"func (c Client) GetItemAt(ctx context.Context, when Time) (", "url.PathEscape(when.As(sendDateAs(\"GetItemAt\", \"when\")))"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}

	// set to keep a date no layout reads, the type holds its text and the decode goes on
	cfg.Dates.KeepUnread = true
	svc, err = importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir = generateInModule(t, svc, generator.Options{})
	// without a service file of its own, the usual layout and no hook
	if src := read(t, dir, "items_method_getitems.go"); !strings.Contains(src, `out.Append("since", o.Since.String())`) {
		t.Errorf("without ClientService the query does not use the plain layout:\n%s", src)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")
	if src := read(t, dir, "time.go"); !strings.Contains(src, "\tUnread string\n") || !strings.Contains(src, "func (t Time) UnreadDate() string { return t.Unread }") || !strings.Contains(src, "if unread, ok := errors.AsType[*client.UnreadDateError](err); ok {") || strings.Contains(src, "func (t Day) UnreadDate()") {
		t.Errorf("time.go with KeepUnread on dates alone:\n%s", src)
	}

	// without the layouts, dates are the strings the document declares
	svc, err = importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := generator.Render(svc, generator.Options{ClientImport: testClient})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files["time.go"]; ok || !strings.Contains(string(files["items_model_item.go"]), "Created string `json:\"created,omitempty\"`") {
		t.Errorf("without layouts: time.go %v, model:\n%s", ok, files["items_model_item.go"])
	}
}

// An integer a workaround declares an epoch is Unix or UnixMilli: a field
// left out when zero, an option and a path parameter sent as the number, and
// the generated tests prove both on the wire.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestUnixDates(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/events": {"get": {"operationId": "GetEvents", "tags": ["Events"], "parameters": [{"name": "since", "in": "query", "schema": {"type": "integer"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Event"}}}}}}},
    "/events/{at}": {"get": {"operationId": "GetEventAt", "tags": ["Events"], "parameters": [{"name": "at", "in": "path", "required": true, "schema": {"type": "integer"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Event"}}}}}}},
    "/events/stream": {"get": {"operationId": "GetEventStream", "tags": ["Events"],
      "responses": {"200": {"content": {"text/event-stream": {"schema": {"type": "string", "format": "binary"}}}}}}}},
  "components": {"schemas": {"Event": {"type": "object", "properties": {"name": {"type": "string"}, "timestamp": {"type": "integer"}, "at": {"type": "integer"}, "since": {"type": "integer"}, "count": {"type": "integer"}, "modified_at": {"type": "number"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := workarounds.UndeclaredUnixDates(workarounds.About{Name: "mini-epochs", Service: "mini", Bug: "epochs are declared integers"}, "seconds", "timestamp", "since").Apply(spec); err != nil {
		t.Fatal(err)
	}
	if err := workarounds.UndeclaredUnixDates(workarounds.About{Name: "mini-millis", Service: "mini", Bug: "at is milliseconds"}, "milliseconds", "at").Apply(spec); err != nil {
		t.Fatal(err)
	}
	if err := workarounds.UndeclaredUnixDates(workarounds.About{Name: "mini-fractions", Service: "mini", Bug: "modified_at is seconds with a fraction"}, "fractional seconds", "modified_at").Apply(spec); err != nil {
		t.Fatal(err)
	}
	if err := workarounds.UndeclaredUnixDates(workarounds.About{Name: "mini-ghost", Service: "mini", Bug: "count is whole"}, "fractional seconds", "count").Apply(spec); err == nil || !strings.Contains(err.Error(), "no number property or parameter is called count") {
		t.Errorf("fractional seconds on an integer = %v", err)
	}
	svc, err := importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"time.go":                         {"type UnixFloat struct{ time.Time }", "return []byte(client.FormatUnixFloat(t.Time)), nil", "t.Time, err = client.ParseUnixFloat(data)", "type Unix struct{ time.Time }", "type UnixMilli struct{ time.Time }", "return json.Marshal(t.Unix())", "t.Time = time.UnixMilli(n).UTC()", "func (t Unix) String() string { return strconv.FormatInt(t.Unix(), 10) }"},
		"events_model_event.go":           {"Timestamp  Unix      `json:\"timestamp,omitzero\"`", "At         UnixMilli `json:\"at,omitzero\"`", "Count      int       `json:\"count,omitempty\"`", "ModifiedAt UnixFloat `json:\"modified_at,omitzero\"`"},
		"events_method_getevents.go":      {"Since Unix", "if !o.Since.IsZero() {\n\t\tout.Append(\"since\", o.Since.String())"},
		"events_method_geteventat.go":     {"func (c Client) GetEventAt(ctx context.Context, at UnixMilli) (", "+ at.String(),"},
		"events_method_geteventstream.go": {"func (r GetEventStreamResponse) Reader() (body io.ReadCloser, contentType string) {", "func (r GetEventStreamResponse) ContentLength() int64 {"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}
}

// A path parameter the document marks as the rest of the path is sent with its slashes kept and each part between escaped, beside one that
// is a single part, and the generated test proves both on the wire, in either layout.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestRestOfPath(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/files/{root}/{path}": {"get": {"operationId": "GetFile", "tags": ["Files"], "parameters": [
        {"name": "root", "in": "path", "required": true, "schema": {"type": "string"}},
        {"name": "path", "in": "path", "required": true, "x-rest-of-path": true, "schema": {"type": "string"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "string"}}}}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"files_method_getfile.go":      {`"/files/" + url.PathEscape(root) + "/" + client.EscapePath(path),`},
		"files_method_getfile_test.go": {`c.GetFile(t.Context(), "p/root", "p/path 1")`, `"/files/p%2Froot/p/path%201"`},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}

	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
}

// cappedPages is a test written into the generated package: a server that answers at most two a page, whatever is asked for, is walked
// to its last row, with its total in the header and without, and a list of one page costs one empty page more when no total came.
const cappedPages = `package mini

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestCappedPages(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name            string
		rows            int
		header          bool
		items, requests int
	}{
		{"with a total", 5, true, 5, 3},
		{"with no total", 5, false, 5, 3},
		{"full pages and no total", 4, false, 4, 3},
		{"one page with a total", 1, true, 1, 1},
		{"one page and no total", 1, false, 1, 2},
		{"nothing", 0, false, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			requests := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				number, _ := strconv.Atoi(r.URL.Query().Get("page"))
				page := []Repo{}
				for i := (number - 1) * 2; i < min(number*2, tc.rows); i++ {
					page = append(page, Repo{})
				}
				w.Header().Set("Content-Type", "application/json")
				if tc.header {
					w.Header().Set("X-Total-Count", strconv.Itoa(tc.rows))
				}
				_ = json.NewEncoder(w).Encode(page)
			}))
			t.Cleanup(srv.Close)
			c, err := New(srv.URL, "test-token")
			if err != nil {
				t.Fatal(err)
			}

			result, err := c.ListReposComplete(t.Context())
			if err != nil || len(result.Items) != tc.items || requests != tc.requests {
				t.Errorf("Complete = %d rows over %d requests, %v; want %d over %d", len(result.Items), requests, err, tc.items, tc.requests)
			}

			n := 0
			for _, err := range c.ListReposEach(t.Context()) {
				if err != nil {
					t.Fatal(err)
				}
				n++
			}
			if n != tc.items {
				t.Errorf("Each handed out %d rows, want %d", n, tc.items)
			}
		})
	}
}
`

// A list whose total comes in a response header pages, whether the list is the whole answer or sits in an object, by page number or by
// index; its pager goes on to the total when the server answers fewer a page than asked for, which the generated tests prove, in either
// layout.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestTotalHeader(t *testing.T) {
	list := func(id, answer string) string {
		return `{"get": {"operationId": "` + id + `", "tags": ["Repos"], "parameters": [
        {"name": "page", "in": "query", "schema": {"type": "integer"}}, {"name": "limit", "in": "query", "schema": {"type": "integer"}}],
      "responses": {"200": {"content": {"application/json": {"schema": ` + answer + `}}}}}}`
	}
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/repos": ` + list("ListRepos", `{"type": "array", "items": {"$ref": "#/components/schemas/Repo"}}`) + `,
    "/repos/search": ` + list("SearchRepos", `{"type": "object", "properties": {"ok": {"type": "boolean"}, "data": {"type": "array", "items": {"$ref": "#/components/schemas/Repo"}}}}`) + `},
  "components": {"schemas": {"Repo": {"type": "object", "properties": {"name": {"type": "string"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", Paging: &config.Paging{Start: "page", Limit: "limit", ByPage: true, TotalHeader: "X-Total-Count"}}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range svc.Operations() {
		if p := o.Pageable; p == nil || p.TotalHeader != "X-Total-Count" || p.TotalField != "" || (p.ItemsField == "") != (o.Name == "ListRepos") {
			t.Fatalf("%s pages as %+v", o.Name, p)
		}
	}

	dir := generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "cappedpages_test.go"), []byte(cappedPages), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"repos_method_listrepos.go":        {"result.Items = append(result.Items, page.Answer...)", `total := client.HeaderTotal(page.HttpResponse, "X-Total-Count")`, "if len(page.Answer) < size || total > 0 && len(result.Items) >= total {", "if len(page.Answer) < size || total > 0 && loaded >= total {"},
		"repos_method_searchrepos.go":      {"result.Items = append(result.Items, page.Answer.Data...)"},
		"repos_method_listrepos_test.go":   {`{"capped page", 3, 9, ListReposOptions{Limit: new(2)}, 3, []string{"1", "2", "3"}},`, `pagedHeaderServer(t, "page", "", "X-Total-Count",`},
		"repos_method_searchrepos_test.go": {`pagedHeaderServer(t, "page", "data", "X-Total-Count",`},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}

	// by index, as a server that takes where to start does
	cfg.Paging = &config.Paging{Start: "page", Limit: "limit", TotalHeader: "X-Total-Count"}
	if svc, err = importer.FromSpec(cfg, spec, nil, nil); err != nil {
		t.Fatal(err)
	}
	dir = generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
}

// A read whose only success is 204 answers nothing, a yes or no told by its status: it is imported as it is, its method has no answer,
// and its generated test passes.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestReadAnswersNothing(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/orgs/{org}/members/{username}": {"get": {"operationId": "OrgIsMember", "tags": ["Orgs"], "parameters": [
        {"name": "org", "in": "path", "required": true, "schema": {"type": "string"}},
        {"name": "username", "in": "path", "required": true, "schema": {"type": "string"}}],
      "responses": {"204": {"description": "user is a member"}, "404": {"description": "user is not a member"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if o := svc.Operations()[0]; o.Response != nil || !slices.Equal(o.ExpectedStatusCodes, []int{204}) {
		t.Fatalf("OrgIsMember = %+v, want no answer and a 204", o)
	}

	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	if method := read(t, dir, "orgs_method_orgismember.go"); strings.Contains(method, "Answer") {
		t.Errorf("OrgIsMember has an answer:\n%s", method)
	}
}

// Text the document marks x-send-empty is held by pointer, in the address and in a form alike, so an empty value can be sent; the generated
// test sends one and proves it arrives. A lone such option taken as an argument is sent empty when passed empty.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestSendEmpty(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/zones/options/set": {"post": {"operationId": "SetZoneOptions", "tags": ["Zones"], "parameters": [
        {"name": "zone", "in": "query", "required": true, "schema": {"type": "string"}},
        {"name": "tsigKeyName", "in": "query", "x-send-empty": true, "schema": {"type": "string"}}],
      "requestBody": {"content": {"application/x-www-form-urlencoded": {"schema": {"type": "object", "properties": {"notes": {"type": "string", "x-send-empty": true}}}}}},
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "string"}}}}}}},
    "/zones/key": {"get": {"operationId": "GetZoneKey", "tags": ["Zones"], "parameters": [{"name": "name", "in": "query", "x-send-empty": true, "schema": {"type": "string"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "string"}}}}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", FormFields: true}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	dir := generateInModule(t, svc, generator.Options{InlineSingleOptions: true})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"zones_method_setzoneoptions.go":      {"\tTsigKeyName *string\n", "if o.TsigKeyName != nil {\n\t\tout.Append(\"tsigKeyName\", *o.TsigKeyName)", "if o.Notes != nil {\n\t\tout.Append(\"notes\", *o.Notes)"},
		"zones_method_setzoneoptions_test.go": {`TsigKeyName: new(""),`, `sent["notes"]; !slices.Equal(got, []string{""})`},
		"zones_method_getzonekey.go":          {"name ...string", "option.Name = &name[0]"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}
}

// With UploadFields a multipart body's parts are options the client builds the body from: a file is a client.File, text and numbers and
// lists go as parts, and a login of text alone goes the same way. A body that names no file and takes parts it does not name, or that
// has a list of files, stays the caller's bytes; without the setting every one does.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestUploadFields(t *testing.T) {
	body := func(schema string) string {
		return `"requestBody": {"content": {"multipart/form-data": {"schema": ` + schema + `}}}, "responses": {"200": {"content": {"application/json": {"schema": {"type": "string"}}}}}`
	}
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/releases/{id}/assets": {"post": {"operationId": "AddAsset", "tags": ["Releases"], "parameters": [
        {"name": "id", "in": "path", "required": true, "schema": {"type": "integer"}}, {"name": "name", "in": "query", "schema": {"type": "string"}}],
      ` + body(`{"type": "object", "required": ["attachment"], "properties": {"attachment": {"type": "string", "format": "binary", "description": "the file"},
        "external_url": {"type": "string"}, "size": {"type": "integer"}, "labels": {"type": "array", "items": {"type": "string"}}, "note": {}}}`) + `}},
    "/cover": {"post": {"operationId": "SetCover", "tags": ["Releases"], ` + body(`{"type": "object", "properties": {"cover": {"type": "string", "format": "binary"}}, "additionalProperties": true}`) + `}},
    "/login": {"post": {"operationId": "Login", "tags": ["Releases"], ` + body(`{"type": "object", "properties": {"username": {"type": "string"}, "password": {"type": "string"}}}`) + `}},
    "/upload": {"post": {"operationId": "UploadMany", "tags": ["Releases"], ` + body(`{"type": "object", "properties": {"title": {"type": "string"}}, "additionalProperties": true}`) + `}},
    "/batch": {"post": {"operationId": "UploadBatch", "tags": ["Releases"], ` + body(`{"type": "object", "properties": {"files": {"type": "array", "items": {"type": "string", "format": "binary"}}}}`) + `}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}

	// without the setting, every multipart body is the caller's bytes
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range svc.Operations() {
		if o.Request == nil || o.Request.Type.Type != definitions.RawFile || len(o.Options) > 1 {
			t.Fatalf("%s without UploadFields takes %+v and %+v", o.Name, o.Request, o.Options)
		}
	}

	cfg.UploadFields = true
	var warnings []string
	if svc, err = importer.FromSpec(cfg, spec, nil, func(w string) { warnings = append(warnings, w) }); err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `upload part "files" is a list of files`) {
		t.Errorf("warnings = %q", warnings)
	}
	for _, o := range svc.Operations() {
		if raw := o.Name == "UploadMany" || o.Name == "UploadBatch"; (o.Request != nil) != raw {
			t.Fatalf("%s takes the body %+v", o.Name, o.Request)
		}
	}

	dir := generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "uploads_test.go"), []byte(uploadsTest), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"releases_method_addasset.go":      {"// AddAssetOptions holds the parameters and upload parts of AddAsset.", "\t// the file\n\tAttachment  client.File\n", "// ToMultipart returns the upload parts the options set.\nfunc (o AddAssetOptions) ToMultipart() *client.Parts {", "if o.Attachment.Content != nil {\n\t\tout.AppendFile(\"attachment\", o.Attachment)", "for _, v := range o.Labels {\n\t\tout.Append(\"labels\", v)", "func (c Client) AddAsset(ctx context.Context, id int, options AddAssetOptions)"},
		"releases_method_addasset_test.go": {"fields, files := sentParts(t, r, body)", `files["attachment"]; got != "v-Attachment.bin: raw bytes"`, `fields["labels"]; !slices.Equal(got, []string{`, `expectQuery(t, r, "name", "v-Name")`},
		"releases_method_login_test.go":    {"fields, _ := sentParts(t, r, body)"},
		"releases_method_setcover_test.go": {"_, files := sentParts(t, r, body)"},
		"releases_method_uploadmany.go":    {"input io.Reader, contentType string"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}

	// the one file as an argument, and in a package of its own beside the types
	dir = generateInModule(t, svc, generator.Options{InlineSingleOptions: true})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")
	if src := read(t, dir, "releases_method_setcover.go"); !strings.Contains(src, "cover ...client.File") {
		t.Errorf("an inlined file is not an argument:\n%s", src)
	}

	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
}

// uploadsTest is a test written into the generated package: an upload's file is read by the server under the name it was given, beside
// the text, and a call with no file set sends none.
const uploadsTest = `package mini

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/katbyte/pandorest/client"
)

func TestUploads(t *testing.T) {
	t.Parallel()

	var name, content, url string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, content, url = "", "", r.FormValue("external_url")
		if file, header, err := r.FormFile("attachment"); err == nil {
			b, _ := io.ReadAll(file)
			name, content = header.Filename, string(b)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("\"ok\""))
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := c.AddAsset(t.Context(), 7, AddAssetOptions{Attachment: client.File{Name: "notes.txt", Content: strings.NewReader("hello")}}); err != nil {
		t.Fatal(err)
	}
	if name != "notes.txt" || content != "hello" || url != "" {
		t.Errorf("the server read %q holding %q, and url %q", name, content, url)
	}

	if _, err := c.AddAsset(t.Context(), 7, AddAssetOptions{ExternalUrl: "https://example.com/a.zip"}); err != nil {
		t.Fatal(err)
	}
	if name != "" || url != "https://example.com/a.zip" {
		t.Errorf("the server read file %q and url %q", name, url)
	}
}
`

// nullItems is a test written into the generated package: a list whose nulls are kept sends a null among its items and reads one back.
const nullItems = `package mini

import (
	"encoding/json"
	"testing"
)

func TestNullItems(t *testing.T) {
	t.Parallel()

	sent, err := json.Marshal(Flow{Handler: []*string{new("homeassistant"), nil}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\"handler\":[\"homeassistant\",null]}"; string(sent) != want {
		t.Errorf("sent %s, want %s", sent, want)
	}

	var got Flow
	if err := json.Unmarshal([]byte("{\"handler\": [null, \"x\"], \"counts\": [0, null]}"), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Handler) != 2 || got.Handler[0] != nil || *got.Handler[1] != "x" || len(got.Counts) != 2 || *got.Counts[0] != 0 || got.Counts[1] != nil {
		t.Errorf("read %+v", got)
	}
}
`

// A list KeepNull names holds each item by pointer, so a null among them is sent and read as one, where a plain list would send "" and
// read a null as "". A list it does not name is left as it was.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestNullItems(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/flow": {"post": {"operationId": "PostFlow", "tags": ["Flows"],
      "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Flow"}}}},
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Flow"}}}}}}}},
  "components": {"schemas": {"Flow": {"type": "object", "properties": {
    "handler": {"type": "array", "items": {"type": "string", "nullable": true}},
    "counts": {"type": "array", "items": {"type": "integer", "nullable": true}},
    "tags": {"type": "array", "items": {"type": "string", "nullable": true}}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", KeepNull: []string{"Flow.handler", "Flow.counts"}}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "nullitems_test.go"), []byte(nullItems), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	model := read(t, dir, "flows_model_flow.go")
	for _, want := range []string{"Handler +\\[\\]\\*string +`json:\"handler,omitzero\"`", "Counts +\\[\\]\\*int +`json:\"counts,omitzero\"`", "Tags +\\[\\]string +`json:\"tags,omitzero\"`"} {
		if !regexp.MustCompile(want).MatchString(model) {
			t.Errorf("the record lacks %s:\n%s", want, model)
		}
	}
}

// triggerMethods is a service whose trigger record has named fields and takes others beside them, which each integration adds.
const triggerMethods = `{
  "trigger.capabilities": {"description": "What a trigger can do.", "roles": [], "accepts": [{"title": "Trigger", "type": "object", "_name_": "trigger", "_required_": true,
      "additionalProperties": true, "properties": {
        "device_id": {"title": "device_id", "type": "string", "_name_": "device_id", "_required_": true},
        "domain": {"title": "domain", "type": "string", "_name_": "domain", "_required_": true},
        "extra": {"title": "extra", "type": "string", "_name_": "extra", "_required_": false}}}],
    "returns": [{"title": "Capabilities", "type": "object", "_name_": "result", "_required_": true, "properties": {
        "trigger": {"title": "Trigger", "type": "object", "additionalProperties": true, "properties": {
          "device_id": {"title": "device_id", "type": "string", "_name_": "device_id", "_required_": true},
          "domain": {"title": "domain", "type": "string", "_name_": "domain", "_required_": true},
          "extra": {"title": "extra", "type": "string", "_name_": "extra", "_required_": false}}}}}]}
}`

// triggerKept is a test written into the generated package: a trigger read with keys of its own sends them back with the rest.
const triggerKept = `package devices

import (
	"encoding/json"
	"testing"
)

func TestTriggerKeepsItsKeys(t *testing.T) {
	t.Parallel()

	var got Trigger
	if err := json.Unmarshal([]byte("{\"device_id\": \"d1\", \"domain\": \"hue\", \"extra\": \"e\", \"type\": \"turned_on\", \"subtype\": 2}"), &got); err != nil {
		t.Fatal(err)
	}
	if got.DeviceId != "d1" || got.Extra != "e" || len(got.OtherKeys) != 2 || got.OtherKeys["type"] != "turned_on" {
		t.Errorf("read %+v", got)
	}

	sent, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\"device_id\":\"d1\",\"domain\":\"hue\",\"extra\":\"e\",\"subtype\":2,\"type\":\"turned_on\"}"; string(sent) != want {
		t.Errorf("sent %s, want %s", sent, want)
	}
}
`

// With ExtraKeys a record the document says takes keys beyond its named fields keeps them, in OtherKeys where it has a field called
// Extra, read and written with the rest; the package builds, vets and passes its tests in either layout. Without it the record moves not.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestExtraKeys(t *testing.T) {
	spec, _, err := jsonrpc.Parse([]byte(triggerMethods), "Devices", "1")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "devices", Package: "devices", Naming: config.OperationIDNaming, SendRequired: true}
	plain, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := generator.Render(plain, generator.Options{ClientImport: testClient})
	if err != nil {
		t.Fatal(err)
	}
	if src := string(files["trigger_model_trigger.go"]); strings.Contains(src, "OtherKeys") || strings.Contains(src, "MarshalJSON") {
		t.Errorf("without ExtraKeys the record moved:\n%s", src)
	}

	cfg.ExtraKeys = true
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "triggerkept_test.go"), []byte(triggerKept), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	model := read(t, dir, "trigger_model_trigger.go")
	for _, want := range []string{"OtherKeys map[string]any `json:\"-\" pandorest:\"extra\"`", "return client.MarshalExtra(plain(m), m.OtherKeys)", "m.OtherKeys, err = client.UnmarshalExtra(data, (*plain)(m))"} {
		if !strings.Contains(model, want) {
			t.Errorf("the record lacks %s:\n%s", want, model)
		}
	}
	if src := read(t, dir, "trigger_model_capabilities.go"); strings.Contains(src, "MarshalJSON") {
		t.Errorf("a record of named fields alone keeps extra keys:\n%s", src)
	}

	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
}

// manifestMethods is a service whose manifest holds choices between a plain value and a record, and a list of pairs.
const manifestMethods = `{
  "manifest.get": {"description": "An integration's manifest.", "roles": [], "accepts": [],
    "returns": [{"title": "Manifest", "type": "object", "_name_": "result", "_required_": true, "properties": {
        "zeroconf": {"type": "array", "_name_": "zeroconf", "items": {"anyOf": [{"type": "string"},
          {"title": "ZeroconfEntry", "type": "object", "properties": {"type": {"type": "string"}, "name": {"type": "string"}}}]}},
        "lorawan": {"type": "array", "_name_": "lorawan", "items": {"type": "array", "prefixItems": [{"title": "network", "type": "string"},
          {"title": "id", "anyOf": [{"type": "integer"}, {"type": "string"}]}]}},
        "step": {"_name_": "step", "anyOf": [{"type": "number"}, {"type": "string", "const": "any"}]},
        "domain": {"_name_": "domain", "anyOf": [{"type": "string"}, {"type": "array", "items": {"type": "string"}}]},
        "entity_id": {"_name_": "entity_id", "anyOf": [{"type": "string"}, {"type": "array", "items": {"type": "string"}}]}}}]},
  "manifest.pairs": {"description": "Every network an integration joins.", "roles": [], "accepts": [],
    "returns": [{"type": "array", "_name_": "result", "_required_": true, "items": {"type": "array", "prefixItems": [{"type": "string"}, {"type": "integer"}]}}]}
}`

// manifestTyped is a test written into the generated package: each choice hands over the kind it holds, and the manifest is sent
// back as it came.
const manifestTyped = `package manifests

import (
	"encoding/json"
	"testing"
)

func TestManifestTyped(t *testing.T) {
	t.Parallel()

	in := "{\"domain\":[\"light\",\"switch\"],\"entity_id\":[\"light.a\"],\"lorawan\":[[\"chirpstack\",744],[\"tts\",\"sensecap\"]],\"step\":\"any\",\"zeroconf\":[\"_hue._tcp.local.\",{\"type\":\"_x._tcp.local.\",\"name\":\"x*\"}]}"
	var got Manifest
	if err := json.Unmarshal([]byte(in), &got); err != nil {
		t.Fatal(err)
	}
	if s, err := got.Zeroconf[0].AsString(); err != nil || s != "_hue._tcp.local." {
		t.Errorf("AsString = %q, %v", s, err)
	}
	if e, err := got.Zeroconf[1].AsZeroconfEntry(); err != nil || e.Name != "x*" {
		t.Errorf("AsZeroconfEntry = %+v, %v", e, err)
	}
	if _, err := got.Zeroconf[0].AsZeroconfEntry(); err == nil {
		t.Error("text was handed over as a record")
	}
	if id, err := got.Lorawan[0].Id.AsInteger(); err != nil || id != 744 || got.Lorawan[0].Network != "chirpstack" {
		t.Errorf("Lorawan[0] = %+v, %d, %v", got.Lorawan[0], id, err)
	}
	if id, err := got.Lorawan[1].Id.AsString(); err != nil || id != "sensecap" {
		t.Errorf("Lorawan[1].Id.AsString = %q, %v", id, err)
	}
	if !got.Step.IsAny() {
		t.Errorf("Step = %s, not any", got.Step.Raw)
	}
	if ids, err := got.EntityId.AsList(); err != nil || len(ids) != 1 || ids[0] != EntityID("light.a") {
		t.Errorf("EntityId.AsList = %v, %v", ids, err)
	}
	if n, err := ManifestLorawanIdOfInteger(744).AsInteger(); err != nil || n != 744 || !ManifestStepAny().IsAny() {
		t.Errorf("built a choice holding %d, %v", n, err)
	}
	if id, err := ManifestEntityIdOfEntityID("light.b").AsEntityID(); err != nil || id != "light.b" {
		t.Errorf("built a choice holding %q, %v", id, err)
	}
	if d, err := got.Domain.AsList(); err != nil || len(d) != 2 {
		t.Errorf("Domain.AsList = %v, %v", d, err)
	}

	sent, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(sent) != in {
		t.Errorf("sent %s, want %s", sent, in)
	}
}
`

// With MixedUnions a choice between a plain value and a record is a type of its own, and with Tuples a list of set length is a
// record; the package builds, vets and passes its tests in either layout. Without them neither moves.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestMixedUnionsAndTuples(t *testing.T) {
	spec, _, err := jsonrpc.Parse([]byte(manifestMethods), "Manifests", "1")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "manifests", Package: "manifests", Naming: config.OperationIDNaming, SendRequired: true}
	plain, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := generator.Render(plain, generator.Options{ClientImport: testClient})
	if err != nil {
		t.Fatal(err)
	}
	if src := strings.Join(strings.Fields(string(files["manifest_model_manifest.go"])), " "); !strings.Contains(src, "Lorawan [][]any") || !strings.Contains(src, "Step any") || !strings.Contains(src, "Zeroconf []any") {
		t.Errorf("without MixedUnions and Tuples the record moved:\n%s", src)
	}

	opts := jsonrpc.Options{MixedUnions: true, Tuples: true}
	if spec, _, err = jsonrpc.ParseWith([]byte(manifestMethods), "Manifests", "1", opts); err != nil {
		t.Fatal(err)
	}
	cfg.MixedUnions, cfg.Tuples = true, true
	cfg.IDs = []config.ID{{Name: "EntityID", Base: "string", Names: []string{"entity_id"}}}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "manifesttyped_test.go"), []byte(manifestTyped), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, want := range map[string]string{
		"manifest_model_manifest.go":         "Lorawan []ManifestLorawan",
		"manifest_model_manifeststep.go":     "func (u ManifestStep) AsNumber() (float64, error)",
		"manifest_model_manifestlorawan.go":  "return client.UnmarshalTuple(data, &m.Network, &m.Id)",
		"manifest_model_manifestzeroconf.go": "func (u ManifestZeroconf) AsString() (string, error)",
	} {
		if src := strings.Join(strings.Fields(read(t, dir, file)), " "); !strings.Contains(src, want) {
			t.Errorf("%s lacks %s:\n%s", file, want, src)
		}
	}

	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
}

// A kind of id is a named type in ids.go, carried by path parameters, fields
// and options, formatted by the method on a path the document types as text,
// sent joined where the service takes several in one parameter; the
// generated tests prove the wire.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestIDs(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/series": {"get": {"operationId": "GetSeries", "tags": ["Series"], "parameters": [{"name": "ids", "in": "query", "schema": {"type": "string"}}, {"name": "tagIds", "in": "query", "schema": {"type": "array", "items": {"type": "integer"}}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "array", "items": {"$ref": "#/components/schemas/Series"}}}}}}}},
    "/series/{id}": {"put": {"operationId": "PutSeriesById", "tags": ["Series"], "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "string"}}],
      "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Series"}}}},
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Series"}}}}}}},
    "/items/{itemId}": {"get": {"operationId": "GetItem", "tags": ["Items"], "parameters": [{"name": "itemId", "in": "path", "required": true, "schema": {"type": "string"}}, {"name": "userId", "in": "query", "schema": {"type": "string"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Item"}}}}}}}},
  "components": {"schemas": {
    "Series": {"type": "object", "properties": {"id": {"type": "integer"}, "title": {"type": "string"}, "tags": {"type": "array", "items": {"type": "integer"}}}},
    "Item": {"type": "object", "properties": {"id": {"type": "string"}, "userId": {"type": "string"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", IDs: []config.ID{
		{Name: "SeriesID", Of: []string{"Series"}, Joined: []string{"ids"}},
		{Name: "ItemID", Of: []string{"Item"}, Names: []string{"itemId"}, Shape: "^[0-9a-f]{4}$", Example: "0a1b"},
		{Name: "UserID", Base: "string", Names: []string{"userId"}},
		// a shape the sampler's 1 and 2 do not match, so a generated test of a list must use the example or refuse its own call
		{Name: "TagID", Base: "int", Names: []string{"tags", "tagIds"}, Shape: `^[5-9]\d*$`, Example: "7"},
	}}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{Notes: "Dates are strings."})
	// the service's own notes come before the Ids heading, or they read as part of it
	if doc := read(t, dir, "doc.go"); !strings.Contains(doc, "// Dates are strings.") || strings.Index(doc, "// Dates are strings.") > strings.Index(doc, "// # Ids") {
		t.Errorf("doc.go has the notes under Ids:\n%s", doc)
	}
	// the conversion example names this package's first kind over its own base, not a kind from another service
	if doc := read(t, dir, "doc.go"); !strings.Contains(doc, "int(id) and SeriesID(n) convert one value") {
		t.Errorf("doc.go's Ids example does not name the first kind:\n%s", doc)
	}
	// a kind with a shape refuses a value without it before any request, naming the value
	if err := os.WriteFile(filepath.Join(dir, "shape_test.go"), []byte(`package mini

import (
	"strings"
	"testing"
)

func TestShape(t *testing.T) {
	t.Parallel()

	c, s := newOperationServer(t, 200, "application/json", "{}")
	if _, err := c.GetItem(t.Context(), ItemID("x32")); err == nil || err.Error() != "x32 is not an ItemID (the shape is ^[0-9a-f]{4}$)" {
		t.Errorf("a malformed id = %v", err)
	}
	if _, err := c.GetSeries(t.Context(), GetSeriesOptions{TagIds: []TagID{7, 0}}); err == nil || !strings.Contains(err.Error(), "0 is not a TagID") {
		t.Errorf("a malformed id among a list = %v", err)
	}
	if n := len(s.requests); n != 0 {
		t.Errorf("%d requests were sent", n)
	}
	if _, err := c.GetItem(t.Context(), ItemID("0a1b")); err != nil {
		t.Errorf("a well-formed id = %v", err)
	}
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"ids.go":                         {"type SeriesID int\n", "type TagID int\n", "type ItemID string\n", "type UserID string\n", "var itemIDShape = regexp.MustCompile(\"^[0-9a-f]{4}$\")", "func (id ItemID) Check() error {", "func (id TagID) Check() error {"},
		"series_model_series.go":         {"Id    SeriesID `json:\"id,omitempty\"`", "Tags  []TagID  `json:\"tags,omitzero\"`"},
		"series_method_putseriesbyid.go": {"func (c Client) PutSeriesById(ctx context.Context, id SeriesID, input Series) (", `url.PathEscape(strconv.Itoa(int(id)))`},
		"series_method_getseries.go":     {"Ids    []SeriesID", "TagIds []TagID", `out.Append("ids", client.Joined(o.Ids))`, `out.Append("tagIds", strconv.Itoa(int(v)))`},
		// a list of a shaped kind is filled with its example, not 1 and 2, or the method refuses the call before the wire is seen
		"series_method_getseries_test.go": {"TagIds: []TagID{TagID(7), TagID(7)}"},
		"items_method_getitem.go":         {"func (c Client) GetItem(ctx context.Context, itemId ItemID, options ...GetItemOptions) (", "if err := itemId.Check(); err != nil {", `url.PathEscape(string(itemId))`, `if o.UserId != "" {`, `out.Append("userId", string(o.UserId))`},
		"items_model_item.go":             {"Id     ItemID `json:\"id,omitempty\"`", "UserId UserID `json:\"userId,omitempty\"`"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}
}

// A joined list sits beside its string under one name on the wire, and the generated test sets one of the two, or it would send both
// and expect each alone (embyfin's move, 70 generated tests failing).
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestJoinedLists(t *testing.T) {
	spec, err := openapi.Parse([]byte(miniSpec))
	if err != nil {
		t.Fatal(err)
	}
	if err := workarounds.JoinedLists(workarounds.About{Name: "mini-lists", Service: "mini", Bug: "userId carries several joined by commas"}, map[string]workarounds.Joined{"userId": {Of: "string"}}).Apply(spec); err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(miniConfig, spec, []string{"mini-fix", "mini-lists"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	method := read(t, dir, "items_method_getitems.go")
	for _, want := range []string{"UserIdList []string", `out.Append("userId", client.CSV(o.UserIdList))`} {
		if !strings.Contains(method, want) {
			t.Errorf("the method lacks %q:\n%s", want, method)
		}
	}
	test := read(t, dir, "items_method_getitems_test.go")
	if !strings.Contains(test, `"v-UserId"`) || strings.Contains(test, "UserIdList:") {
		t.Errorf("the test does not set the string alone:\n%s", test)
	}
}

// callMethods is a description of a few JSON-RPC methods as TrueNAS writes its own: a query, a job taking a record, a method
// answering nothing, one answering an inline record with a date and an enum, and one with an argument named as a method's
// local is.
const callMethods = `{
  "config.save": {"description": "Save the configuration.", "roles": ["READONLY_ADMIN"], "filterable": false, "job": true, "downloadable": true,
    "accepts": [{"title": "options", "type": "object", "properties": {"secretseed": {"title": "secretseed", "type": "boolean", "_name_": "secretseed", "_required_": false}}, "_name_": "options", "_required_": false}],
    "returns": [{"title": "result", "type": "null", "_name_": "result", "_required_": true}]},
  "config.upload": {"description": "Upload a configuration.", "roles": ["FULL_ADMIN"], "filterable": false, "job": true, "uploadable": true, "accepts": [],
    "returns": [{"title": "result", "type": "null", "_name_": "result", "_required_": true}]},
  "auth.login_ex": {"description": "Authenticate.", "roles": [], "filterable": false, "job": false, "item_method": false, "no_auth_required": true,
    "accepts": [{"title": "login_data", "discriminator": {"propertyName": "mechanism"}, "oneOf": [
      {"title": "AuthApiKeyPlain", "type": "object", "properties": {"mechanism": {"title": "mechanism", "type": "string", "const": "API_KEY_PLAIN", "enum": ["API_KEY_PLAIN"], "_name_": "mechanism", "_required_": true}, "api_key": {"title": "api_key", "type": "string", "_name_": "api_key", "_required_": true}}},
      {"title": "AuthPasswordPlain", "type": "object", "properties": {"mechanism": {"title": "mechanism", "type": "string", "const": "PASSWORD_PLAIN", "enum": ["PASSWORD_PLAIN"], "_name_": "mechanism", "_required_": true}, "password": {"title": "password", "type": "string", "_name_": "password", "_required_": true}, "remember": {"title": "remember", "type": "boolean", "_name_": "remember", "_required_": false}}}],
      "_name_": "login_data", "_required_": true}],
    "returns": [{"title": "result", "type": "object", "properties": {"response_type": {"title": "response_type", "type": "string", "enum": ["SUCCESS", "AUTH_ERR"], "_name_": "response_type", "_required_": true}}, "_name_": "result", "_required_": true}]},
  "pool.query": {"description": "Query pools.", "roles": ["POOL_READ", "READONLY_ADMIN"], "filterable": true, "job": false,
    "accepts": [
      {"title": "filters", "type": "array", "items": [{}], "_name_": "filters", "_required_": false},
      {"title": "options", "type": "object", "properties": {"get": {"title": "get", "type": "boolean", "_name_": "get", "_required_": false}, "count": {"title": "count", "type": "boolean", "_name_": "count", "_required_": false}, "limit": {"title": "limit", "type": "integer", "_name_": "limit", "_required_": false}, "force_sql_filters": {"title": "force_sql_filters", "type": "boolean", "_name_": "force_sql_filters", "_required_": false}}, "_name_": "options", "_required_": false}],
    "returns": [{"title": "result", "anyOf": [{"type": "array", "items": [{"title": "PoolEntry", "type": "object", "properties": {"id": {"title": "id", "type": "integer", "_name_": "id", "_required_": true}, "status": {"title": "status", "type": "string", "enum": ["ONLINE", ""], "_name_": "status", "_required_": true}}}]}, {"type": "integer"}], "_name_": "result", "_required_": true}]},
  "pool.create": {"description": "Create a pool.", "roles": ["POOL_WRITE"], "filterable": false, "job": true,
    "accepts": [{"title": "pool_create", "type": "object", "properties": {"name": {"title": "name", "type": "string", "_name_": "name", "_required_": true}}, "_name_": "pool_create", "_required_": true}, {"title": "wait", "type": "boolean", "_name_": "wait", "_required_": false}],
    "returns": [{"title": "PoolEntry", "type": "object", "properties": {"id": {"title": "id", "type": "integer", "_name_": "id", "_required_": true}, "status": {"title": "status", "type": "string", "enum": ["ONLINE", ""], "_name_": "status", "_required_": true}}, "_name_": "result", "_required_": true}]},
  "pool.set_quota": {"description": "Set quotas.", "roles": ["POOL_WRITE"], "filterable": false, "job": false,
    "accepts": [{"title": "name", "type": "string", "_name_": "name", "_required_": true}, {"title": "quotas", "type": "array", "items": [{"title": "PoolQuota", "type": "object", "properties": {"quota_type": {"title": "quota_type", "type": "string", "_name_": "quota_type", "_required_": true}}}], "_name_": "quotas", "_required_": true}],
    "returns": [{"title": "result", "type": "null", "_name_": "result", "_required_": true}]},
  "pool.scrub.run": {"description": "Scrub a pool.", "roles": ["POOL_WRITE"], "filterable": false, "job": false,
    "accepts": [{"title": "name", "type": "string", "_name_": "name", "_required_": true}, {"title": "threshold", "type": "integer", "_name_": "threshold", "_required_": false}],
    "returns": [{"title": "result", "type": "null", "_name_": "result", "_required_": true}]},
  "system.info": {"description": "System information.", "roles": ["READONLY_ADMIN"], "filterable": false, "job": false, "accepts": [],
    "returns": [{"title": "result", "type": "object", "properties": {"hostname": {"title": "hostname", "type": "string", "_name_": "hostname", "_required_": true}, "boottime": {"title": "boottime", "type": "string", "format": "date-time", "_name_": "boottime", "_required_": true}, "state": {"title": "state", "type": "string", "enum": ["READY", "BOOTING"], "_name_": "state", "_required_": true}}, "_name_": "result", "_required_": true}]},
  "core.bulk": {"description": "Run a method many times.", "roles": ["READONLY_ADMIN"], "filterable": false, "job": true,
    "accepts": [{"title": "method", "type": "string", "_name_": "method", "_required_": true}, {"title": "params", "type": "array", "items": [{"type": "array", "items": [{}]}], "_name_": "params", "_required_": true}],
    "returns": [{"title": "result", "type": "array", "items": [{}], "_name_": "result", "_required_": true}]}
}`

func callDefinitions(t *testing.T, patches ...workarounds.Workaround) *definitions.Service {
	t.Helper()

	spec, _, err := jsonrpc.Parse([]byte(callMethods), "TrueNAS", "25.10.7")
	if err != nil {
		t.Fatal(err)
	}
	applied := make([]string, 0, len(patches))
	for _, w := range patches {
		if err := w.Apply(spec); err != nil {
			t.Fatal(err)
		}
		applied = append(applied, w.Name())
	}
	svc, err := importer.FromSpec(config.Service{Name: "truenas", Package: "truenas", Naming: config.OperationIDNaming, ReadRole: "READONLY_ADMIN", TypedUnions: true, Dates: config.Dates{Send: "$date", Read: []string{"2006-01-02T15:04:05Z07:00"}}}, spec, applied, nil)
	if err != nil {
		t.Fatal(err)
	}

	return svc
}

// A record the config copies into a smaller one gets a copy of every field they share, records and lists of records in them copied
// the same way, a field of another type left out and named; a pair that cannot be copied fails the generation.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestCopiesTo(t *testing.T) {
	spec, err := openapi.Parse([]byte(`{"openapi": "3.0.1", "info": {"title": "Shelf", "version": "1"}, "paths": {
    "/big": {"get": {"operationId": "GetBig", "tags": ["Items"], "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Big"}}}}}}},
    "/small": {"get": {"operationId": "GetSmall", "tags": ["Items"], "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Small"}}}}}}}},
  "components": {"schemas": {
    "Big": {"type": "object", "properties": {"id": {"type": "string"}, "size": {"type": "integer"}, "kind": {"type": "integer"}, "extra": {"type": "string"}, "share": {"$ref": "#/components/schemas/BigMedia"},
      "media": {"$ref": "#/components/schemas/BigMedia"}, "tracks": {"type": "array", "items": {"$ref": "#/components/schemas/BigTrack"}}}},
    "Small": {"type": "object", "properties": {"id": {"type": "string"}, "size": {"type": "integer"}, "kind": {"type": "string"}, "own": {"type": "string"}, "share": {},
      "media": {"$ref": "#/components/schemas/SmallMedia"}, "tracks": {"type": "array", "items": {"$ref": "#/components/schemas/SmallTrack"}}}},
    "BigMedia": {"type": "object", "properties": {"title": {"type": "string"}, "narrator": {"type": "string"}}},
    "SmallMedia": {"type": "object", "properties": {"title": {"type": "string"}}},
    "BigTrack": {"type": "object", "properties": {"index": {"type": "integer"}, "path": {"type": "string"}}},
    "SmallTrack": {"type": "object", "properties": {"index": {"type": "integer"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "Bearer"}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	dir := generateInModule(t, svc, generator.Options{CopiesTo: map[string]string{"Big": "Small"}})
	check := `package mini

import (
	"reflect"
	"testing"
)

func TestBigToSmall(t *testing.T) {
	t.Parallel()

	share := &BigMedia{Title: "s"}
	big := Big{Id: "a", Size: 3, Kind: 2, Extra: "x", Share: share, Media: &BigMedia{Title: "t", Narrator: "n"}, Tracks: []BigTrack{{Index: 1, Path: "p"}}}
	want := Small{Id: "a", Size: 3, Share: share, Media: &SmallMedia{Title: "t"}, Tracks: []SmallTrack{{Index: 1}}}
	if got := big.ToSmall(); !reflect.DeepEqual(got, want) {
		t.Errorf("ToSmall = %+v, want %+v", got, want)
	}
	if got := (Big{Id: "a"}).ToSmall(); got.Media != nil || got.Tracks != nil || got.Share != nil {
		t.Errorf("an empty record's copy = %+v", got)
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "copies_check_test.go"), []byte(check), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	if big := read(t, dir, "items_model_big.go"); !strings.Contains(big, "// ToSmall is the record as a Small: every field they share, records in them copied too.\n// Left out, being of another type: Kind.\nfunc (m Big) ToSmall() Small {") {
		t.Errorf("Big's copy does not say what it leaves out:\n%s", big)
	}

	for pair, want := range map[[2]string]string{
		{"Big", "Ghost"}:      "CopiesTo names Ghost, which is not a record the package has",
		{"Big", "Big"}:        "CopiesTo copies Big into itself",
		{"Big", "SmallMedia"}: "CopiesTo copies Big into SmallMedia, which share no fields",
	} {
		if _, err := generator.Render(svc, generator.Options{ClientImport: testClient, CopiesTo: map[string]string{pair[0]: pair[1]}}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("CopiesTo %s: %s: err = %v, want containing %q", pair[0], pair[1], err, want)
		}
	}
}

// A service of calls whose config asks for it says by name whether a call reads, from the same flags as Operations; a service of
// requests is refused it.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestIsRead(t *testing.T) {
	dir := generateInModule(t, callDefinitions(t), generator.Options{IsRead: true})
	check := "package truenas\n\nimport \"testing\"\n\nfunc TestIsReadByName(t *testing.T) {\n\tt.Parallel()\n\n\tif !IsRead(\"pool.query\") || IsRead(\"pool.create\") || IsRead(\"pool.unknown\") {\n\t\tt.Error(\"IsRead does not follow Operations\")\n\t}\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "isread_check_test.go"), []byte(check), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	spec, err := openapi.Parse([]byte(miniSpec))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(miniConfig, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := generator.Render(svc, generator.Options{ClientImport: testClient, IsRead: true}); err == nil || !strings.Contains(err.Error(), "IsRead is for a service of calls") {
		t.Errorf("IsRead on a service of requests = %v", err)
	}
}

// A service of JSON-RPC methods generates a method per call that hands the method's name and its arguments, in order and
// trimmed of those left off the end, to the Caller New takes, with a test per method recording the call; flat and grouped.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestCalls(t *testing.T) {
	svc := callDefinitions(t)
	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"client.go":                          {"type Client struct {\n\tCaller client.Caller\n}", "func New(caller client.Caller) (*Client, error) {"},
		"pool_method_poolquery.go":           {"func (c Client) PoolQuery(ctx context.Context, filters []any, options PoolQueryOptions) (result PoolQueryResponse, err error) {", "params := client.CallParams(0, filters, options)", `err = c.Caller.Call(ctx, "pool.query", params, &result.Answer)`, "// It changes nothing on the server."},
		"pool_method_poolcreate.go":          {"func (c Client) PoolCreate(ctx context.Context, poolCreate PoolCreate, wait bool) (result PoolCreateResponse, err error) {", "params := client.CallParams(1, poolCreate, wait)", "var answer PoolEntry", `if err := c.Caller.Call(ctx, "pool.create", params, &answer); err != nil {`, "result.PoolEntry = result.Answer", "// The server runs it as a job"},
		"poolscrub_method_poolscrubrun.go":   {"func (c Client) PoolScrubRun(ctx context.Context, name string, threshold int) (result PoolScrubRunResponse, err error) {", `err = c.Caller.Call(ctx, "pool.scrub.run", params, nil)`},
		"pool_method_poolsetquota_test.go":   {`c.PoolSetQuota(t.Context(), "v-Arg", []PoolQuota{{}})`}, // a list of records as gofmt -s writes it
		"core_method_corebulk.go":            {"func (c Client) CoreBulk(ctx context.Context, method string, paramsParam [][]any) (result CoreBulkResponse, err error) {"},
		"system_model_systeminfoanswer.go":   {"Boottime Time ", "SystemInfoAnswerState `json:\"state,omitempty\"`"},
		"pool_constants.go":                  {"PoolEntryStatusEmpty "},
		"pool_model_poolqueryoptions.go":     {"ForceSqlFilters *bool `json:\"force_sql_filters,omitempty\"`"}, // a flag in a record a call sends is left out unless set, as in a request body
		"pool_method_poolqueryone.go":        {"// PoolQueryOne calls pool.query for one record", "func (c Client) PoolQueryOne(ctx context.Context, filters []any, options PoolQueryOptions) (result PoolQueryOneResponse, err error) {", `params := client.CallParams(2, filters, client.Flagged{Record: options, Flag: "get"})`, "var answer PoolEntry"},
		"pool_method_poolquerycount.go":      {"func (c Client) PoolQueryCount(ctx context.Context, filters []any, options PoolQueryOptions) (result PoolQueryCountResponse, err error) {", `client.Flagged{Record: options, Flag: "count"}`, `c.Caller.Call(ctx, "pool.query", params, &answer)`},
		"pool_method_poolqueryone_test.go":   {`client.Flagged{Record: PoolQueryOptions{}, Flag: "get"}}; !reflect.DeepEqual(r.params, want) {`},
		"auth_model_authloginexlogindata.go": {"type AuthLoginExLoginData struct {\n\tclient.Union\n}", `func (u AuthLoginExLoginData) Kind() string { return u.Union.Kind("mechanism") }`, `AsAuthApiKeyPlain() (AuthApiKeyPlain, error)`, `client.UnionAs[AuthPasswordPlain](u.Union, "mechanism", "PASSWORD_PLAIN")`, `AuthApiKeyPlain (mechanism "API_KEY_PLAIN")`},
		"auth_method_authloginex.go":         {"func (c Client) AuthLoginEx(ctx context.Context, loginData AuthLoginExLoginData) (result AuthLoginExResponse, err error) {"},
		"config_method_configsave.go":        {"// Its answer is a file: ConfigSaveTo writes it out.", "func (c Client) ConfigSaveTo(ctx context.Context, w io.Writer, options ConfigSaveOptions) (int64, error) {", `return client.DownloadWith(ctx, c.Caller, "config.save", params, w)`},
		"config_method_configupload.go":      {"func (c Client) ConfigUpload(ctx context.Context, files ...io.Reader) (result ConfigUploadResponse, err error) {", "return client.UploadWith(ctx, c.Caller, method, params, into, files...)", `err = send(ctx, "config.upload", params, nil)`},
		"config_method_configupload_test.go": {`r.uploaded != "file bytes"`},
		"config_method_configsave_test.go":   {`c.ConfigSaveTo(t.Context(), &file, ConfigSaveOptions{})`},
		"pool_method_poolcreate_test.go":     {`if want := []any{PoolCreate{}, true}; !reflect.DeepEqual(r.params, want) {`, "// an argument the server does not insist on is left off the end when it is not set", `if want := []any{PoolCreate{}}; !reflect.DeepEqual(r.params, want) {`},
		"doc.go":                             {"Every call goes through the client.Caller"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}
	if src := read(t, dir, "pool_method_poolquery.go"); strings.Contains(src, "HttpResponse") || strings.Contains(src, "ExpectedStatusCodes") {
		t.Errorf("a call's method speaks of HTTP:\n%s", src)
	}
	// a member of a union that is sent is a sent record, its flags left out unless set
	members, _ := filepath.Glob(filepath.Join(dir, "*_model_authpasswordplain.go"))
	if len(members) != 1 {
		t.Fatalf("the union member's model = %v", members)
	}
	if src := read(t, dir, filepath.Base(members[0])); !regexp.MustCompile("Remember +\\*bool +`json:\"remember,omitempty\"`").MatchString(src) {
		t.Errorf("the union member's flag is not a pointer:\n%s", src)
	}

	// a call service takes a connection, so a credential or an authorizer says nothing
	bad := *svc
	bad.Auth = "Bearer"
	if _, err := generator.Render(&bad, generator.Options{ClientImport: testClient}); err == nil || !strings.Contains(err.Error(), "a service of calls takes a connection") {
		t.Errorf("Auth on a call service = %v", err)
	}

	// the check finds every call under its full name in one package
	if n, err := generator.Check(svc, dir); err != nil || n != 11 {
		t.Errorf("Check of the flat layout = %d, %v", n, err)
	}

	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
	// and under its short name on its own group's client in a package per namespace, where Query alone is every group's
	if n, err := generator.Check(svc, dir); err != nil || n != 11 {
		t.Errorf("Check of the grouped layout = %d, %v", n, err)
	}
	if err := os.Remove(filepath.Join(dir, "pool", "method_poolquery.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := generator.Check(svc, dir); err == nil || !strings.Contains(err.Error(), "1 methods missing") || !strings.Contains(err.Error(), "Query (CALL pool.query)") {
		t.Errorf("Check without one group's method = %v", err)
	}
	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	// in a package per namespace the method drops the namespace, and its types keep it
	for file, wants := range map[string][]string{
		"client/client.go":                  {"func New(caller base.Caller) (*Client, error) {", "pool.NewClient(caller),"},
		"pool/client.go":                    {"func NewClient(caller client.Caller) Client { return Client{Caller: caller} }"},
		"pool/method_poolquery.go":          {"// Query calls pool.query.", "func (c Client) Query(ctx context.Context, filters []any, options truenas.PoolQueryOptions) (result truenas.PoolQueryResponse, err error) {"},
		"pool/method_poolquery_test.go":     {"func TestOperationPoolQuery(t *testing.T) {", "c.Query(t.Context(), "},
		"poolscrub/method_poolscrubrun.go":  {"func (c Client) Run(ctx context.Context, name string, threshold int) (result truenas.PoolScrubRunResponse, err error) {"},
		"core/method_corebulk.go":           {"func (c Client) Bulk(ctx context.Context, method string, paramsParam [][]any) (result truenas.CoreBulkResponse, err error) {"},
		"truenas/operation_poolscrubrun.go": {"type PoolScrubRunResponse struct{}\n"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}

	// a tool calling the short name through the group's field names the method; the short name alone does not, being every namespace's
	tools := filepath.Join(dir, "tools")
	if err := os.MkdirAll(tools, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tools, "tools.go"), []byte("package tools\n\nfunc use(c *client.Client, s pool.Client) {\n\tc.Pool.Query(nil, nil, truenas.PoolQueryOptions{})\n\tc.Core.Bulk(nil, \"\", nil)\n\ts.Create(nil, nil, false)\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	uncalled, total, err := generator.Uncalled(svc, tools)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"AuthLoginEx", "ConfigSave", "ConfigUpload", "PoolCreate", "PoolQueryCount", "PoolQueryOne", "PoolScrubRun", "PoolSetQuota", "SystemInfo"}; total != 11 || !reflect.DeepEqual(uncalled, want) {
		t.Errorf("Uncalled = %v of %d, want %v of 11", uncalled, total, want)
	}

	// counted through one field, only what that field's client reaches names a method: with two services in one repository, the
	// other's call of the same name does not count, and nor does a call through no field
	if err := os.WriteFile(filepath.Join(tools, "two.go"), []byte("package tools\n\ntype servers struct {\n\tnas, other *client.Client\n}\n\nfunc (s servers) use() {\n\ts.nas.Pool.Query(nil, nil, truenas.PoolQueryOptions{})\n\ts.other.Core.Bulk(nil, \"\", nil)\n\ts.nas.System.Info(nil)\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	uncalled, total, err = generator.UncalledOn(svc, tools, "nas")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"AuthLoginEx", "ConfigSave", "ConfigUpload", "CoreBulk", "PoolCreate", "PoolQueryCount", "PoolQueryOne", "PoolScrubRun", "PoolSetQuota"}; total != 11 || !reflect.DeepEqual(uncalled, want) {
		t.Errorf("UncalledOn nas = %v of %d, want %v of 11", uncalled, total, want)
	}
}

// nullMethods is one method that clears a value on null, as Home Assistant's registries do, and one that answers the same record.
const nullMethods = `{
  "entity.update": {"description": "Update an entity.", "roles": [], "accepts": [{"title": "RegistryEntry", "type": "object", "_name_": "fields", "_required_": true, "properties": {
      "entity_id": {"title": "entity_id", "type": "string", "_name_": "entity_id", "_required_": true},
      "area_id": {"title": "area_id", "anyOf": [{"type": "string"}, {"type": "null"}], "_name_": "area_id", "_required_": false},
      "hidden_by": {"title": "hidden_by", "anyOf": [{"type": "string", "enum": ["user", "integration"]}, {"type": "null"}], "_name_": "hidden_by", "_required_": false},
      "labels": {"title": "labels", "anyOf": [{"type": "array", "items": [{"type": "string"}]}, {"type": "null"}], "_name_": "labels", "_required_": false},
      "hidden": {"title": "hidden", "anyOf": [{"type": "boolean"}, {"type": "null"}], "_name_": "hidden", "_required_": false},
      "order": {"title": "order", "anyOf": [{"type": "integer"}, {"type": "null"}], "_name_": "order", "_required_": false},
      "options": {"title": "options", "anyOf": [{"title": "RegistryOptions", "type": "object", "properties": {"unit": {"title": "unit", "type": "string", "_name_": "unit", "_required_": false}}}, {"type": "null"}], "_name_": "options", "_required_": false},
      "unit": {"title": "unit", "anyOf": [{"type": "string"}, {"type": "null"}], "_name_": "unit", "_required_": true},
      "name": {"title": "name", "type": "string", "_name_": "name", "_required_": false}}}],
    "returns": [{"title": "RegistryEntry", "type": "object", "_name_": "result", "_required_": true, "properties": {
      "entity_id": {"title": "entity_id", "type": "string", "_name_": "entity_id", "_required_": true},
      "area_id": {"title": "area_id", "anyOf": [{"type": "string"}, {"type": "null"}], "_name_": "area_id", "_required_": false},
      "hidden_by": {"title": "hidden_by", "anyOf": [{"type": "string", "enum": ["user", "integration"]}, {"type": "null"}], "_name_": "hidden_by", "_required_": false},
      "labels": {"title": "labels", "anyOf": [{"type": "array", "items": [{"type": "string"}]}, {"type": "null"}], "_name_": "labels", "_required_": false},
      "hidden": {"title": "hidden", "anyOf": [{"type": "boolean"}, {"type": "null"}], "_name_": "hidden", "_required_": false},
      "order": {"title": "order", "anyOf": [{"type": "integer"}, {"type": "null"}], "_name_": "order", "_required_": false},
      "options": {"title": "options", "anyOf": [{"title": "RegistryOptions", "type": "object", "properties": {"unit": {"title": "unit", "type": "string", "_name_": "unit", "_required_": false}}}, {"type": "null"}], "_name_": "options", "_required_": false},
      "unit": {"title": "unit", "anyOf": [{"type": "string"}, {"type": "null"}], "_name_": "unit", "_required_": true},
      "name": {"title": "name", "type": "string", "_name_": "name", "_required_": false}}}]},
  "entity.get": {"description": "One entity's area.", "roles": [], "accepts": [{"title": "entity_id", "type": "string", "_name_": "entity_id", "_required_": true}],
    "returns": [{"title": "RegistryArea", "type": "object", "_name_": "result", "_required_": true, "properties": {
      "area_id": {"title": "area_id", "anyOf": [{"type": "string"}, {"type": "null"}], "_name_": "area_id", "_required_": false}}}]}
}`

// nullSent is a test written beside the generated package: a record goes out with a field null, one empty and the rest left
// out, and comes back the same.
const nullSent = `package registry

import (
	"encoding/json"
	"testing"

	"github.com/katbyte/pandorest/client"
)

func TestSendsNull(t *testing.T) {
	t.Parallel()

	sent, err := json.Marshal(RegistryEntry{EntityId: "light.desk", AreaId: client.Null[string](), HiddenBy: client.NullableOf(RegistryEntryHiddenByUser), Labels: client.NullableOf([]string{}), Order: client.NullableOf(0)})
	if err != nil {
		t.Fatal(err)
	}
	if want := ` + "`" + `{"area_id":null,"entity_id":"light.desk","hidden_by":"user","labels":[],"order":0,"unit":null}` + "`" + `; string(sent) != want {
		t.Errorf("sent %s, want %s", sent, want)
	}

	var back RegistryEntry
	if err := json.Unmarshal(sent, &back); err != nil {
		t.Fatal(err)
	}
	if order, ok := back.Order.Get(); !back.AreaId.IsNull() || !back.Hidden.IsZero() || !ok || order != 0 {
		t.Errorf("read back as %+v", back)
	}
}
`

// With SendNull a field the document says may be null is a client.Nullable in the records a call sends, left out until set and
// null when the document requires it and nothing is set; a record only ever answered is as it was, and so is every record without it.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestSendNull(t *testing.T) {
	spec, _, err := jsonrpc.Parse([]byte(nullMethods), "Registry", "1")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "registry", Package: "registry", Naming: config.OperationIDNaming, SendRequired: true}
	plain, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := generator.Render(plain, generator.Options{ClientImport: testClient})
	if err != nil {
		t.Fatal(err)
	}
	if src := string(files["entity_model_registryentry.go"]); strings.Contains(src, "client.Nullable") || !regexp.MustCompile("AreaId +string +`json:\"area_id,omitempty\"`").MatchString(src) {
		t.Errorf("without SendNull the record moved:\n%s", src)
	}

	cfg.SendNull = true
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "sendsnull_test.go"), []byte(nullSent), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	entry := read(t, dir, "entity_model_registryentry.go")
	for _, want := range []string{
		"AreaId +client.Nullable\\[string\\] +`json:\"area_id,omitzero\"`",
		"HiddenBy +client.Nullable\\[RegistryEntryHiddenBy\\] +`json:\"hidden_by,omitzero\"`",
		"Labels +client.Nullable\\[\\[\\]string\\] +`json:\"labels,omitzero\"`",
		"Hidden +client.Nullable\\[bool\\] +`json:\"hidden,omitzero\"`",
		"Order +client.Nullable\\[int\\] +`json:\"order,omitzero\"`",
		"Options +client.Nullable\\[RegistryOptions\\] +`json:\"options,omitzero\"`",
		"Unit +client.Nullable\\[string\\] +`json:\"unit\"`", // required, so always sent: null with nothing set
		"EntityId +string +`json:\"entity_id\"`",
		"Name +string +`json:\"name,omitempty\"`",
	} {
		if !regexp.MustCompile(want).MatchString(entry) {
			t.Errorf("the sent record lacks %s:\n%s", want, entry)
		}
	}
	if src := read(t, dir, "entity_model_registryarea.go"); strings.Contains(src, "client.Nullable") {
		t.Errorf("a record only ever answered holds a Nullable:\n%s", src)
	}

	// grouped, the types package names the base client the same way
	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir+"/...", "vet")
	goTool(t, dir+"/...", "test")
}

// A field a workaround names a Go type for is held as that type, imported from where the workaround says, and the package
// built on it still builds and passes its tests; the definitions carry the type so a diff shows it.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestNamedTypes(t *testing.T) {
	secrets := workarounds.NamedTypes(workarounds.About{Name: "truenas-secrets", Service: "truenas", Bug: "a read-only caller is sent ******** in place of a secret, whatever its type"}, testClient, map[string]string{
		"SystemInfoAnswer.hostname": "client.Secret[string]",
		"SystemInfoAnswer.state":    "client.Secret[$item]", // the field's own enum, by whatever name the package gives it
		"PoolEntry.status":          "client.Secret[string]",
	})
	svc := callDefinitions(t, secrets)
	m := svc.Models()["SystemInfoAnswer"]
	if m == nil {
		t.Fatal("no SystemInfoAnswer model")
	}
	hostname := slices.IndexFunc(m.Fields, func(f definitions.Field) bool { return f.JSONName == "hostname" })
	if hostname < 0 || m.Fields[hostname].Type.Type != definitions.Named || m.Fields[hostname].Type.GoType != "client.Secret[string]" || m.Fields[hostname].Type.Import != testClient || m.Fields[hostname].Type.String() != "Named(client.Secret[string])" {
		t.Errorf("hostname = %+v", m.Fields[hostname].Type)
	}
	if !slices.Contains(svc.Workarounds, "truenas-secrets") {
		t.Errorf("the workaround is not recorded: %v", svc.Workarounds)
	}

	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")
	for file, wants := range map[string][]string{
		"system_model_systeminfoanswer.go": {"Hostname client.Secret[string]", "`json:\"hostname,omitzero\"`", "client.Secret[SystemInfoAnswerState] `json:\"state,omitzero\"`", strconv.Quote(testClient)},
		"pool_model_poolentry.go":          {"Status client.Secret[string] `json:\"status"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}

	// a type from another package is imported under the qualifier it is written with
	svc = callDefinitions(t, workarounds.NamedTypes(workarounds.About{Name: "truenas-sets", Service: "truenas", Bug: "a set is written two ways"}, "example.com/nas/rpc", map[string]string{"SystemInfoAnswer.hostname": "nasrpc.Set[string]"}))
	files, err := generator.Render(svc, generator.Options{ClientImport: testClient})
	if err != nil {
		t.Fatal(err)
	}
	if src := string(files["system_model_systeminfoanswer.go"]); !strings.Contains(src, "Hostname nasrpc.Set[string]") || !strings.Contains(src, `nasrpc "example.com/nas/rpc"`) {
		t.Errorf("the type is not imported under its qualifier:\n%s", src)
	}
}

// Every package has a table of its operations a program can go by: a request with its method and path, read for a GET, and
// whether it answers or takes a file.
func TestOperationsTable(t *testing.T) {
	t.Parallel()

	files, err := generator.Render(miniDefinitions(t), generator.Options{ClientImport: testClient})
	if err != nil {
		t.Fatal(err)
	}
	src := string(files["operations.go"])
	for _, want := range []string{"type OperationInfo struct {", "var Operations = []OperationInfo{", `{Name: "GetItems", Method: "GET", Path: "/Items", Group: "Items", Read: true},`} {
		if !strings.Contains(src, want) {
			t.Errorf("operations.go lacks %q:\n%s", want, src)
		}
	}
	if !regexp.MustCompile(`Method: "(POST|PUT|DELETE)", Path: "[^"]+", Group: "[A-Za-z]+"},`).MatchString(src) {
		t.Errorf("no write in the table:\n%s", src)
	}
}

// A credential named by a phrase is an argument called credential, and the
// phrase words the refusal.
func TestCredentialPhrase(t *testing.T) {
	t.Parallel()

	files, err := generator.Render(miniDefinitions(t), generator.Options{ClientImport: testClient, Credential: "TMDB read access token or API key"}) //nolint:gosec // the name of a credential, not one
	if err != nil {
		t.Fatal(err)
	}
	client := string(files["client.go"])
	for _, want := range []string{"func New(baseURL, credential string, opts ...client.Option) (*Client, error) {", `"TMDB read access token or API key is required"`} {
		if !strings.Contains(client, want) {
			t.Errorf("client.go has no %q:\n%s", want, client)
		}
	}
}

// serviceSource is the file a repository writes by hand beside its generated
// package: what is the service's own about being talked to.
const serviceSource = `package mini

import "github.com/katbyte/pandorest/client"

// service is what is Arr's own about being talked to.
var service = client.Service{Name: "Arr", UserAgent: "mini-test", Example: "nas:8989"}
`

// A service that pages by page number, expects a failure that answers in
// full, holds the document to its required properties and writes its
// settings whole gets a package that does each, builds, and passes its own
// tests: the walk by page among them.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestGenerateServiceOptions(t *testing.T) {
	spec, err := openapi.Parse([]byte(arrSpec))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(config.Service{
		Name: "mini", Package: "mini", Naming: config.PathNaming, Auth: "APIKey", PathPrefix: "/api/v3", Words: map[string]string{"testall": "TestAll"},
		Paging:     &config.Paging{Start: "page", Limit: "pageSize", Items: "records", Total: "totalRecords", ByPage: true},
		PreferJSON: true, ExpectSameShape: true, SendRequired: true, WrittenWhole: []string{"HostConfig"}, KeepNull: []string{"HostConfig.sslPort", "HostConfig.bindAddress"},
	}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// the service says what is its own in a file it writes by hand beside the
	// generated ones, which the generated New makes its client from
	dir := generateInModule(t, svc, generator.Options{Version: "5.0.1.9", ClientService: "service"})
	if err := os.WriteFile(filepath.Join(dir, "service.go"), []byte(serviceSource), 0o600); err != nil {
		t.Fatal(err)
	}

	for file, wants := range map[string][]string{
		"history_method_getseriesbyseriesidhistory.go": {
			"func (c Client) GetSeriesBySeriesIdHistoryComplete(ctx context.Context, seriesId int, options ...GetSeriesBySeriesIdHistoryOptions) (result GetSeriesBySeriesIdHistoryCompleteResult, err error) {",
			"// GetSeriesBySeriesIdHistoryComplete calls GetSeriesBySeriesIdHistory page by page, from the\n// page options.Page names (the first when unset), until every result is loaded.\n// options.PageSize is the page size, client.DefaultPageSize when unset.",
			"\tnumber := 1\n\tif option.Page != nil && *option.Page > 0 {\n\t\tnumber = *option.Page\n\t}\n\toption.Page = &number\n",
			"if number != 1 || page.Answer.TotalRecords <= len(page.Answer.Records) {", "limit = len(page.Answer.Records)", "if page.Answer.TotalRecords > 0 && number*limit >= page.Answer.TotalRecords {",
			"\t\tnumber++\n",
		},
		"history_method_getseriesbyseriesidhistory_test.go": {
			`c, starts := pagedServer(t, "page", "records", "totalRecords", "{}", tc.total, tc.pages)`,
			`{"total reached", 2, 9, GetSeriesBySeriesIdHistoryOptions{PageSize: new(1)}, 2, []string{"1", "2"}},`,
			`{"empty page", 0, 2, GetSeriesBySeriesIdHistoryOptions{PageSize: new(1)}, 2, []string{"1", "2", "3"}},`,
			`{"short page", 0, 9, GetSeriesBySeriesIdHistoryOptions{PageSize: new(2)}, 1, []string{"1"}},`,
		},
		"client_test.go": {`fmt.Fprintf(w, "{%q:[%s],%q:%d}", items, item, total, count)`, "reporting total items under the names the list answers\n// with, and records the page of each request.", "\t\tif status >= http.StatusMultipleChoices && status < http.StatusBadRequest {\n\t\t\tw.Header().Set(\"Location\", \"/redirected\")\n\t\t}\n"},
		// an operation whose documented answer is a redirect expects it, and its test proves the client hands it back unfollowed
		"authentication_method_postlogin.go":      {"\t\t\thttp.StatusFound,\n"},
		"authentication_method_getlogout_test.go": {"c, s := newOperationServer(t, 302, \"\", \"\")", "if result.HttpResponse == nil || result.HttpResponse.StatusCode != http.StatusFound {"},
		"indexer_method_postindexertestall.go":    {"\t\t\thttp.StatusOK,\n\t\t\thttp.StatusBadRequest,\n"},
		"client.go":                               {`const APIVersion = "3.0.0"`, `const DocumentVersion = "5.0.1.9"`, "c, err := service.New(baseURL, client.APIKey(token), append(slices.Clip(opts), client.WithSecrets(token))...)"},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}
	// a required field is always sent, and so are a settings object's strings
	// and numbers; its flags, its lists and a number whose null is kept are not
	for file, tags := range map[string][]string{
		"common_model_record.go": {"`json:\"id,omitempty\"`", "`json:\"title\"`", `Monitored +bool +` + "`json:\"monitored\"`"},
		// a string whose null is kept is a pointer left out when nil, even in a model written whole
		"hostconfig_model_hostconfig.go": {`BindAddress +\*string +` + "`json:\"bindAddress,omitempty\"`", "`json:\"port\"`", `SslPort +\*int +` + "`json:\"sslPort,omitempty\"`", "`json:\"enableSsl\"`", "`json:\"tags,omitzero\"`"},
	} {
		src := read(t, dir, file)
		for _, tag := range tags {
			if !regexp.MustCompile(tag).MatchString(src) {
				t.Errorf("%s lacks %s:\n%s", file, tag, src)
			}
		}
	}

	goTool(t, dir, "vet")
	goTool(t, dir, "test", "-count=1")
}

// A command set gives a method per command that fixes the command's name, an AndWait that queues and polls, and WaitForCommand for
// one queued the plain way; the generated tests prove each on the wire.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestCommands(t *testing.T) {
	set := workarounds.CommandSet{
		Post: "POST /api/v3/command", Get: "GET /api/v3/command/{id}", Status: "status", Finished: []string{"completed", "failed", "aborted"}, Failed: []string{"failed", "aborted"},
		Commands: map[string]map[string]*openapi.Schema{"RefreshSeries": {"seriesId": {Type: "integer"}}, "RssSync": {}}, Body: "body",
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}
	open := `{"type": "object", "additionalProperties": {}}`
	imported := func(set workarounds.CommandSet, body string) (*definitions.Service, error) {
		spec, err := openapi.Parse([]byte(strings.Replace(`{"openapi": "3.0.1", "info": {"title": "Mini", "version": "1"}, "paths": {
    "/api/v3/command": {"post": {"operationId": "PostCommand", "tags": ["Command"], "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/CommandResource"}}}},
      "responses": {"201": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/CommandResource"}}}}}}},
    "/api/v3/command/{id}": {"get": {"operationId": "GetCommandById", "tags": ["Command"], "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "integer"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/CommandResource"}}}}}}}},
  "components": {"schemas": {"CommandResource": {"type": "object", "properties": {"id": {"type": "integer"}, "name": {"type": "string"}, "status": {"$ref": "#/components/schemas/CommandStatus"}, "message": {"type": "string"}, "body": BODY}},
    "Command": {"type": "object", "properties": {"name": {"type": "string"}, "trigger": {"type": "string"}}},
    "CommandStatus": {"type": "string", "enum": ["queued", "started", "completed", "failed", "aborted"]}}}}`, "BODY", body, 1)))
		if err != nil {
			return nil, err
		}
		if err := workarounds.Commands(workarounds.About{Name: "mini-commands", Service: "mini", Bug: "the command body is an open record"}, set).Apply(spec); err != nil {
			return nil, err
		}

		return importer.FromSpec(cfg, spec, nil, nil)
	}

	// a Body the answer has no field for is refused when imported
	wrong := set
	wrong.Body = "payload"
	if _, err := imported(wrong, open); err == nil || !strings.Contains(err.Error(), `answers no record with a "payload" field`) {
		t.Errorf("a Body the answer lacks = %v", err)
	}

	svc, err := imported(set, open)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	for file, wants := range map[string][]string{
		"command_method_refreshseries.go": {"func (c Client) RefreshSeries(ctx context.Context, input RefreshSeriesCommand) (result RefreshSeriesResponse, err error) {", "\tinput.Name = \"RefreshSeries\"\n", "func (c Client) RefreshSeriesAndWait(ctx context.Context, input RefreshSeriesCommand, wait time.Duration) (result GetCommandByIdResponse, err error) {", "return c.WaitForCommand(ctx, queued.Answer.Id, wait)"},
		"command_method_postcommand.go":   {"func (c Client) WaitForCommand(ctx context.Context, id int, wait time.Duration) (result GetCommandByIdResponse, err error) {", `if slices.Contains([]string{"failed", "aborted"}, status) {`, `if slices.Contains([]string{"completed", "failed", "aborted"}, status) {`, "id, result.Answer.Name, status, result.Answer.Message, client.ErrCommandFailed)", "client.ErrCommandRunning)"},
		"command_model_rsssynccommand.go": {"type RssSyncCommand struct {", "Name string `json:\"name,omitempty\"`"},
		"command_model_commandresource.go": {
			"func (m CommandResource) AsRefreshSeriesCommand() (RefreshSeriesCommand, error) {\n\treturn client.CommandAs[RefreshSeriesCommand](m.Name, \"RefreshSeries\", m.Body)\n}",
			"func (m CommandResource) AsRssSyncCommand() (RssSyncCommand, error) {\n\treturn client.CommandAs[RssSyncCommand](m.Name, \"RssSync\", m.Body)\n}",
		},
	} {
		src := read(t, dir, file)
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %q:\n%s", file, want, src)
			}
		}
	}
	if _, err := generator.Check(svc, dir); err != nil {
		t.Errorf("Check = %v", err)
	}

	// the grouped layout has the same methods on the tag's client
	dir = generateInModule(t, svc, generator.Options{Grouped: true, ImportPath: "github.com/katbyte/pandorest/generator/testdata/mini"})
	goTool(t, dir, "vet")
	goTool(t, dir, "test")
	if src := read(t, dir, "command/method_refreshseries.go"); !strings.Contains(src, "func (c Client) RefreshSeriesAndWait(ctx context.Context, input mini.RefreshSeriesCommand, wait time.Duration) (result mini.GetCommandByIdResponse, err error) {") {
		t.Errorf("the grouped command method lacks AndWait:\n%s", src)
	}

	// a body declared as the record of what every command shares still reads back each command's own fields
	svc, err = imported(set, `{"$ref": "#/components/schemas/Command"}`)
	if err != nil {
		t.Fatal(err)
	}
	dir = generateInModule(t, svc, generator.Options{})
	check := `package mini

import (
	"encoding/json"
	"testing"
)

func TestCommandOwnFields(t *testing.T) {
	t.Parallel()

	var queued CommandResource
	if err := json.Unmarshal([]byte(` + "`" + `{"id": 1, "name": "RefreshSeries", "body": {"name": "RefreshSeries", "trigger": "manual", "seriesId": 5}}` + "`" + `), &queued); err != nil {
		t.Fatal(err)
	}
	got, err := queued.AsRefreshSeriesCommand()
	if err != nil || got.SeriesId != 5 || queued.Body.Trigger != "manual" {
		t.Errorf("AsRefreshSeriesCommand = %+v, %v", got, err)
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "command_check_test.go"), []byte(check), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")
}

// A record typed from what a real server answered says so in its doc comment, rather than claim the document declares it.
func TestLearnedRecordSaysSo(t *testing.T) {
	t.Parallel()

	answer, err := shapes.Rules{}.Of("thing/get", []byte(`{"id": "a"}`))
	if err != nil {
		t.Fatal(err)
	}
	spec, _, err := jsonrpc.ParseWith([]byte(`{"thing/get": {"accepts": [], "returns": [{"type": "object"}]}}`), "Things", "1", jsonrpc.Options{Separator: "/", Answers: shapes.File{"thing/get": answer}})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := importer.FromSpec(config.Service{Name: "things", Package: "things", Naming: config.OperationIDNaming, MethodSeparator: "/"}, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := generator.Render(svc, generator.Options{ClientImport: testClient})
	if err != nil {
		t.Fatal(err)
	}

	want := "// ThingGetResult is what a real server was seen to answer, which the document does not say.\ntype ThingGetResult struct"
	if !slices.ContainsFunc(slices.Collect(maps.Values(files)), func(src []byte) bool { return strings.Contains(string(src), want) }) {
		t.Error("no file says ThingGetResult was learned")
	}
}

// emptyListsSpec has a record a request sends with lists the document requires, one of them of records and one that may be null, a
// list it does not require, a record that also keeps other keys, and a record only ever answered.
const emptyListsSpec = `{"openapi": "3.0.1", "info": {"title": "Zones", "version": "1"}, "paths": {
  "/zones": {
    "get": {"operationId": "ListZones", "tags": ["Zones"], "responses": {"200": {"content": {"application/json": {"schema": {"type": "array", "items": {"$ref": "#/components/schemas/Zone"}}}}}}},
    "post": {"operationId": "CreateZone", "tags": ["Zones"], "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/NewZone"}}}},
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Zone"}}}}}}},
  "/policies": {"post": {"operationId": "CreatePolicy", "tags": ["Zones"], "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Policy"}}}}, "responses": {"204": {"description": "ok"}}}}},
  "components": {"schemas": {
    "NewZone": {"type": "object", "required": ["name", "networkIds", "hosts", "aliases"], "properties": {"name": {"type": "string"}, "networkIds": {"type": "array", "items": {"type": "string"}},
      "hosts": {"type": "array", "items": {"$ref": "#/components/schemas/Host"}}, "aliases": {"type": "array", "nullable": true, "items": {"type": "string"}}, "notes": {"type": "array", "items": {"type": "string"}}}},
    "Host": {"type": "object", "properties": {"address": {"type": "string"}}},
    "Policy": {"type": "object", "additionalProperties": true, "required": ["ports"], "properties": {"name": {"type": "string"}, "ports": {"type": "array", "items": {"type": "integer"}}}},
    "Zone": {"type": "object", "required": ["networkIds"], "properties": {"id": {"type": "string"}, "networkIds": {"type": "array", "items": {"type": "string"}}}}}}}`

// emptyListsTest is a test written into the generated package: a required list goes out as [] when it holds nothing and as it is
// when it holds something, and the caller's record is left as it was.
const emptyListsTest = `package mini

import (
	"encoding/json"
	"testing"
)

func TestEmptyLists(t *testing.T) {
	t.Parallel()

	zone := NewZone{Name: "lan"}
	sent, err := json.Marshal(zone)
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\"hosts\":[],\"name\":\"lan\",\"networkIds\":[]}"; string(sent) != want {
		t.Errorf("sent %s, want %s", sent, want)
	}
	if zone.NetworkIds != nil || zone.Hosts != nil {
		t.Errorf("the caller's record was changed: %+v", zone)
	}

	sent, err = json.Marshal(&NewZone{Name: "lan", NetworkIds: []string{"a"}, Hosts: []Host{{Address: "10.0.0.1"}}, Aliases: []string{"home"}, Notes: []string{"n"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\"aliases\":[\"home\"],\"hosts\":[{\"address\":\"10.0.0.1\"}],\"name\":\"lan\",\"networkIds\":[\"a\"],\"notes\":[\"n\"]}"; string(sent) != want {
		t.Errorf("sent %s, want %s", sent, want)
	}

	// a record that keeps other keys sends them beside the empty list
	sent, err = json.Marshal(Policy{Name: "web", Extra: map[string]any{"log": true}})
	if err != nil {
		t.Fatal(err)
	}
	var policy map[string]any
	if err := json.Unmarshal(sent, &policy); err != nil {
		t.Fatal(err)
	}
	if ports, ok := policy["ports"].([]any); !ok || len(ports) != 0 || policy["log"] == nil || policy["name"] != "web" {
		t.Errorf("sent %s, want ports as an empty list beside name and log", sent)
	}
}
`

// With SendEmptyLists a list the document requires goes out as [] when it holds nothing, in the records a request sends: one that
// may be null, one not required and a record only ever answered are as they were. Without it nothing is generated for it.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestSendEmptyLists(t *testing.T) {
	spec, err := openapi.Parse([]byte(emptyListsSpec))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey", ExtraKeys: true}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := generateInModule(t, svc, generator.Options{})
	if src := read(t, dir, "zones_model_newzone.go"); strings.Contains(src, "MarshalJSON") || !strings.Contains(src, "`json:\"networkIds,omitzero\"`") {
		t.Errorf("without SendEmptyLists the record is not as it was:\n%s", src)
	}

	cfg.SendEmptyLists = true
	if svc, err = importer.FromSpec(cfg, spec, nil, nil); err != nil {
		t.Fatal(err)
	}
	dir = generateInModule(t, svc, generator.Options{})
	if err := os.WriteFile(filepath.Join(dir, "emptylists_check_test.go"), []byte(emptyListsTest), 0o600); err != nil {
		t.Fatal(err)
	}
	goTool(t, dir, "vet")
	goTool(t, dir, "test")

	src := read(t, dir, "zones_model_newzone.go")
	for _, want := range []string{"NetworkIds []string `json:\"networkIds\"`", "Hosts []Host `json:\"hosts\"`", "`json:\"aliases,omitzero\"`", "`json:\"notes,omitzero\"`", "if m.NetworkIds == nil {\n\t\tm.NetworkIds = []string{}\n\t}"} {
		if !strings.Contains(strings.Join(strings.Fields(src), " "), strings.Join(strings.Fields(want), " ")) {
			t.Errorf("the record sent lacks %q:\n%s", want, src)
		}
	}
	if src := read(t, dir, "zones_model_zone.go"); strings.Contains(src, "MarshalJSON") || !strings.Contains(src, "`json:\"networkIds,omitzero\"`") {
		t.Errorf("a record only ever answered was changed:\n%s", src)
	}
}
