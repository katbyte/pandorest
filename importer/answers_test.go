package importer

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/katbyte/pandorest/config"
	"github.com/katbyte/pandorest/importer/workarounds"
	"github.com/katbyte/pandorest/shapes"
)

// learned imports a document beside the answers a real server was seen to give, with LearnAnswers set as asked, and answers each
// operation's answer type by its Go name, and each model's fields as name: type.
func learned(t *testing.T, cfg config.Service, document string, answers shapes.File, learn bool, all ...workarounds.Workaround) (types map[string]string, models map[string]map[string]string, err error) {
	t.Helper()

	root := t.TempDir()
	cfg = cfg.In(root)
	if err := os.MkdirAll(filepath.Join(root, config.DefaultDir), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, cfg.SpecPath("1")), []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := answers.Save(filepath.Join(root, cfg.AnswersPath("1"))); err != nil {
		t.Fatal(err)
	}
	cfg, err = cfg.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	cfg.LearnAnswers = learn

	svc, err := Import(cfg, all, nil)
	if err != nil {
		return nil, nil, err
	}

	types, models = map[string]string{}, map[string]map[string]string{}
	for _, op := range svc.Operations() {
		types[op.Name] = "nothing"
		if op.Response != nil {
			types[op.Name] = op.Response.Type.String()
		}
	}
	for _, m := range svc.Models() {
		models[m.Name] = map[string]string{}
		for _, f := range m.Fields {
			field := f.Type.String()
			if f.Nullable {
				field += " or null"
			}
			models[m.Name][f.JSONName] = field
		}
	}

	return types, models, nil
}

// seen is the shapes of answers, by place, or the test fails.
func seen(t *testing.T, answers map[string]string) shapes.File {
	t.Helper()

	f := shapes.File{}
	for place, answer := range answers {
		s, err := shapes.Rules{}.Of(place, []byte(answer))
		if err != nil {
			t.Fatal(err)
		}
		f[place] = s
	}

	return f
}

// A JSON-RPC method whose answer the list leaves untyped answers what a real server was seen to answer it with, a record several methods
// answer is one type, and an answer the list types is left as it says.
func TestLearnAnswersJSONRPC(t *testing.T) {
	t.Parallel()

	const methods = `{
  "thing/list": {"accepts": [], "returns": [{"title": "result"}]},
  "thing/get": {"accepts": [], "returns": [{"type": "object"}]},
  "thing/states": {"accepts": [], "returns": [{"type": "array", "items": {"type": "object"}}]},
  "thing/count": {"accepts": [], "returns": [{"type": "integer"}]},
  "thing/never": {"accepts": [], "returns": [{"title": "result"}]},
  "thing/archived": {"accepts": [], "returns": [{"type": "array", "items": {"type": "object", "additionalProperties": {}}}]},
  "thing/mixed": {"accepts": [], "returns": [{"type": "array", "items": {"type": "object", "additionalProperties": {}}}]}
}`
	answers := seen(t, map[string]string{
		"thing/list":   `[{"id": "a", "icon": null, "made": "2026-12-08T03:07:38Z", "load": 0, "uses": 0}]`,
		"thing/get":    `{"id": "b", "icon": "mdi:x", "made": "2026-12-08T03:07:38Z", "floor": "up", "load": 0, "uses": 2}`,
		"thing/states": `[{"light.kitchen": "on"}]`,
		"thing/count":  `"seven"`,
	})
	// a list only ever empty, and an answer of two kinds, say no more than the list does, so it keeps its own
	answers["thing/archived"] = seen(t, map[string]string{"thing/archived": `[]`})["thing/archived"]
	answers["thing/mixed"] = shapes.Merge(seen(t, map[string]string{"x": `{"a": 1}`})["x"], seen(t, map[string]string{"x": `"text"`})["x"])
	cfg := config.Service{Name: "ha", Package: "ha", Naming: config.OperationIDNaming, Document: config.JSONRPCDocument, MethodSeparator: "/", Dates: config.Dates{Send: time.RFC3339}, AnswerRules: shapes.Rules{Records: map[string][]string{"Thing": {"thing/list []", "thing/get"}}}}

	types, models, err := learned(t, cfg, methods, answers, true)
	if err != nil {
		t.Fatal(err)
	}
	for op, want := range map[string]string{"ThingList": "List[Reference(Thing)]", "ThingGet": "Reference(Thing)", "ThingStates": "List[Dictionary[String]]", "ThingCount": "Integer", "ThingNever": "RawObject", "ThingArchived": "List[Dictionary[Any]]", "ThingMixed": "List[Dictionary[Any]]"} {
		if types[op] != want {
			t.Errorf("%s answers %s, want %s", op, types[op], want)
		}
	}
	// a number only ever 0 may have a fraction, and one seen once as a whole number is whole
	for field, want := range map[string]string{"id": "String", "icon": "String or null", "made": "DateTime", "floor": "String", "load": "Double", "uses": "Integer"} {
		if got := models["Thing"][field]; got != want {
			t.Errorf("Thing.%s is %s, want %s (the record is %v)", field, got, want, models["Thing"])
		}
	}

	// without LearnAnswers nothing is learned
	types, _, err = learned(t, cfg, methods, answers, false)
	if err != nil {
		t.Fatal(err)
	}
	if types["ThingList"] == "List[Reference(Thing)]" || types["ThingGet"] == "Reference(Thing)" {
		t.Errorf("the answers were learned without LearnAnswers: %v", types)
	}

	// a record whose places were never answered is not half joined
	cfg.AnswerRules.Records["Thing"] = append(cfg.AnswerRules.Records["Thing"], "thing/never")
	if _, _, err := learned(t, cfg, methods, answers, true); err == nil || !strings.Contains(err.Error(), "thing/never was never answered") {
		t.Errorf("a record joined by halves = %v", err)
	}
}

// An OpenAPI operation whose answer the document leaves untyped answers what a real server was seen to answer, by its verb and path; a record
// several answer is written once among the components. An answer a workaround says is JSON, without saying what it holds, is learned too.
func TestLearnAnswersOpenAPI(t *testing.T) {
	t.Parallel()

	const document = `{"openapi": "3.0.1", "info": {"title": "Things", "version": "1"}, "paths": {
  "/things": {"get": {"tags": ["Things"], "operationId": "ListThings", "responses": {"200": {"description": "", "content": {"application/json": {"schema": {}}}}}}},
  "/things/{id}": {"get": {"tags": ["Things"], "operationId": "GetThing", "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "string"}}], "responses": {"200": {"description": "", "content": {"application/json": {"schema": {"type": "object", "additionalProperties": true}}}}}}},
  "/count": {"get": {"tags": ["Things"], "operationId": "Count", "responses": {"200": {"description": "", "content": {"application/json": {"schema": {"type": "integer"}}}}}}},
  "/picture": {"get": {"tags": ["Things"], "operationId": "Picture", "responses": {"200": {"description": "", "content": {"application/json": {"schema": {}}}}}}},
  "/routes": {"get": {"tags": ["Things"], "operationId": "Routes", "responses": {"200": {"description": "OK"}}}}
}}`
	answers := seen(t, map[string]string{
		"GET /things":      `[{"id": "a", "size": 1}]`,
		"GET /things/{id}": `{"id": "a", "size": null, "tags": ["x"]}`,
		"GET /count":       `{"n": 1}`,
		"GET /routes":      `{"current": "v3"}`,
	})
	answers["GET /picture"] = &shapes.Shape{Kinds: []string{shapes.NotJSON}}
	cfg := config.Service{Name: "things", Package: "things", Naming: config.OperationIDNaming, AnswerRules: shapes.Rules{Records: map[string][]string{"Thing": {"GET /things []", "GET /things/{id}"}}}}

	declared := workarounds.UndeclaredAnswers(workarounds.About{Name: "things-routes", Service: "things", Bug: "the routes answer is not declared"}, map[string]workarounds.Answer{"GET /routes": workarounds.JSON()})

	types, models, err := learned(t, cfg, document, answers, true, declared)
	if err != nil {
		t.Fatal(err)
	}
	for op, want := range map[string]string{"ListThings": "List[Reference(Thing)]", "GetThing": "Reference(Thing)", "Count": "Integer", "Picture": "RawObject", "Routes": "Reference(RoutesAnswer)"} {
		if types[op] != want {
			t.Errorf("%s answers %s, want %s", op, types[op], want)
		}
	}
	for field, want := range map[string]string{"id": "String", "size": "Integer or null", "tags": "List[String]"} {
		if got := models["Thing"][field]; got != want {
			t.Errorf("Thing.%s is %s, want %s (the record is %v)", field, got, want, models["Thing"])
		}
	}
}

// LearnAnswers with no file of answers learns nothing and says so, which is what a test that copies the document alone would see.
func TestLearnAnswersWithNoFileWarns(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	cfg := miniConfig.In(root)
	if err := os.MkdirAll(filepath.Join(root, config.DefaultDir), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, cfg.SpecPath("1")), []byte(miniSpec), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := cfg.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	// records named for places never answered are no error until there is a file to join them in
	cfg.LearnAnswers, cfg.AnswerRules = true, shapes.Rules{Records: map[string][]string{"Thing": {"GET /things []"}}}

	var logged []string
	if _, err := Import(cfg, nil, func(msg string) { logged = append(logged, msg) }); err != nil {
		t.Fatal(err)
	}
	if want := "mini: warning: LearnAnswers is set but api-defs/mini-answers-1.json is not there, so no answer is learned"; !slices.Contains(logged, want) {
		t.Errorf("logged %q, want %q", logged, want)
	}
}

// A folder holds folders of its own. An OpenAPI document says so by naming the record inside itself; a list of methods writes each record out in
// full, so it cannot, and the import says which record and what to do rather than write it for ever.
func TestLearnAnswersOfARecordThatHoldsItself(t *testing.T) {
	t.Parallel()

	const document = `{"openapi": "3.0.1", "info": {"title": "Folders", "version": "1"}, "paths": {
  "/folders": {"get": {"tags": ["Folders"], "operationId": "ListFolders", "responses": {"200": {"description": "", "content": {"application/json": {"schema": {}}}}}}}
}}`
	answer := `[{"name": "a", "children": [{"name": "b", "children": []}]}]`
	cfg := config.Service{Name: "folders", Package: "folders", Naming: config.OperationIDNaming, AnswerRules: shapes.Rules{Records: map[string][]string{"Folder": {"GET /folders []", "GET /folders [].children[]"}}}}

	types, models, err := learned(t, cfg, document, seen(t, map[string]string{"GET /folders": answer}), true)
	if err != nil {
		t.Fatal(err)
	}
	if types["ListFolders"] != "List[Reference(Folder)]" || models["Folder"]["children"] != "List[Reference(Folder)]" {
		t.Errorf("ListFolders answers %s and a folder holds %s, want folders all the way down", types["ListFolders"], models["Folder"]["children"])
	}

	const methods = `{"folder/list": {"accepts": [], "returns": [{"title": "result"}]}}`
	cfg = config.Service{Name: "folders", Package: "folders", Naming: config.OperationIDNaming, Document: config.JSONRPCDocument, MethodSeparator: "/", AnswerRules: shapes.Rules{Records: map[string][]string{"Folder": {"folder/list []", "folder/list [].children[]"}}}}
	if _, _, err := learned(t, cfg, methods, seen(t, map[string]string{"folder/list": answer}), true); err == nil || !strings.Contains(err.Error(), "the record Folder holds itself") {
		t.Errorf("a list of methods with a record that holds itself = %v", err)
	}
}

// With LearnFields a record the document describes gains the fields a real server was seen to send that it leaves out, in a named record
// and in one written in place, at any depth, each never required. One only ever 0 is a number that may have a fraction. A key that differs from a field only in case, or that is one of a
// numbered field's, is that field's and adds nothing. Without the setting the records are as the document says.
func TestLearnFields(t *testing.T) {
	t.Parallel()

	const document = `{"openapi": "3.0.1", "info": {"title": "Nodes", "version": "1"}, "paths": {
  "/nodes": {"get": {"tags": ["Nodes"], "operationId": "ListNodes", "responses": {"200": {"description": "", "content": {"application/json": {"schema": {"type": "array", "items": {"$ref": "#/components/schemas/Node"}}}}}}}},
  "/status": {"get": {"tags": ["Nodes"], "operationId": "GetStatus", "responses": {"200": {"description": "", "content": {"application/json": {"schema": {"type": "object", "required": ["Uptime"], "properties": {
    "Uptime": {"type": "integer"}, "memory": {"type": "object", "properties": {"total": {"type": "integer"}}}, "net[n]": {"type": "string", "x-numbered": true}}}}}}}}}},
  "components": {"schemas": {"Node": {"type": "object", "required": ["node"], "properties": {"node": {"type": "string"}, "status": {"type": "string"}}}}}}`
	answers := seen(t, map[string]string{
		"GET /nodes":  `[{"node": "a", "status": "online", "disk": 5, "maxdisk": 10.5, "type": "node", "wait": 0}]`,
		"GET /status": `{"uptime": 5, "memory": {"total": 1, "free": 2}, "kversion": "6", "swap": {"total": 1}, "net0": "virtio"}`,
	})
	cfg := config.Service{Name: "nodes", Package: "nodes", Naming: config.OperationIDNaming}

	_, models, err := learned(t, cfg, document, answers, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(models["Node"]) != 2 || len(models["GetStatusAnswer"]) != 3 {
		t.Errorf("without LearnFields the records are %v", models)
	}

	cfg.LearnFields = true
	_, models, err = learned(t, cfg, document, answers, true)
	if err != nil {
		t.Fatal(err)
	}
	for record, want := range map[string]map[string]string{
		"Node":                  {"node": "String", "status": "String", "disk": "Integer", "maxdisk": "Double", "type": "String", "wait": "Double"},
		"GetStatusAnswer":       {"Uptime": "Integer", "memory": "Reference(GetStatusAnswerMemory)", "net[n]": "String", "kversion": "String", "swap": "Reference(GetStatusAnswerSwap)"},
		"GetStatusAnswerMemory": {"total": "Integer", "free": "Integer"},
		"GetStatusAnswerSwap":   {"total": "Integer"},
	} {
		if !maps.Equal(models[record], want) {
			t.Errorf("%s is %v, want %v (the records are %v)", record, models[record], want, models)
		}
	}

	// LearnFields alone, with nothing learned, changes nothing
	if _, models, err = learned(t, cfg, document, answers, false); err != nil || len(models["Node"]) != 2 {
		t.Errorf("without LearnAnswers the records are %v, %v", models, err)
	}
}

// A field learned in a record whose numbers a NumbersAsText workaround names by the start of their names is read as they are: seen as text or as
// a number it is a number read from text, and a date, a yes or no, or a name that starts another way is as it was learned.
func TestLearnFieldsReadsANamedRunOfNumbersFromText(t *testing.T) {
	t.Parallel()

	const document = `{"openapi": "3.0.1", "info": {"title": "Guests", "version": "1"}, "paths": {
  "/guests": {"get": {"tags": ["Guests"], "operationId": "ListGuests", "responses": {"200": {"description": "", "content": {"application/json": {"schema": {"type": "array", "items": {"type": "object", "properties": {
    "name": {"type": "string"}, "pressurecpusome": {"type": "number"}}}}}}}}}},
  "/nodes": {"get": {"tags": ["Guests"], "operationId": "ListNodes", "responses": {"200": {"description": "", "content": {"application/json": {"schema": {"type": "array", "items": {"$ref": "#/components/schemas/Node"}}}}}}}}},
  "components": {"schemas": {"Node": {"type": "object", "properties": {"node": {"type": "string"}, "load1": {"type": "number"}}}}}}`
	answers := seen(t, map[string]string{
		"GET /guests": `[{"name": "a", "pressurecpusome": "0.00", "pressurecpufull": "0.00", "pressureio": 3, "pressured": true, "pressuresince": "2026-01-02T03:04:05Z", "note": "0.00"}]`,
		"GET /nodes":  `[{"node": "a", "load1": "0.5", "load5": "0.4"}]`,
	})
	cfg := config.Service{Name: "guests", Package: "guests", Naming: config.OperationIDNaming, LearnFields: true}
	asText := workarounds.NumbersAsText(workarounds.About{Name: "guests-numbers-as-text", Service: "guests", Bug: "a guest's pressure and a node's load are written as text"}, "GET /guests [].pressure*", "Node.load*")

	_, models, err := learned(t, cfg, document, answers, true, asText)
	if err != nil {
		t.Fatal(err)
	}
	for record, want := range map[string]map[string]string{
		"ListGuestsAnswer": {"name": "String", "pressurecpusome": "TextNumber", "pressurecpufull": "TextNumber", "pressureio": "TextInteger", "pressured": "Boolean", "pressuresince": "String", "note": "String"},
		"Node":             {"node": "String", "load1": "TextNumber", "load5": "TextNumber"},
	} {
		if !maps.Equal(models[record], want) {
			t.Errorf("with the workaround %s is %v, want %v (the records are %v)", record, models[record], want, models)
		}
	}

	// without the workaround the learned fields are what was seen
	if _, models, err = learned(t, cfg, document, answers, true); err != nil || models["Node"]["load5"] != "String" || models["ListGuestsAnswer"]["pressureio"] != "Integer" {
		t.Errorf("without the workaround the records are %v, %v", models, err)
	}
}
