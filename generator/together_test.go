package generator_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/katbyte/pandorest/config"
	"github.com/katbyte/pandorest/generator"
	"github.com/katbyte/pandorest/importer"
	"github.com/katbyte/pandorest/openapi"
)

// everySpec is one document with something for every setting to act on: a list that pages, a record sent and read with nulls, required
// fields, dates and yes-or-nos, choices of records written both ways, a form, an upload, text answers, a record with keys beyond its
// fields, numbered keys and a list of set length.
const everySpec = `{"openapi": "3.0.1", "info": {"title": "Every", "version": "1"}, "paths": {
  "/things": {
    "get": {"operationId": "ListThings", "tags": ["Things"], "parameters": [
        {"name": "start", "in": "query", "schema": {"type": "integer"}}, {"name": "limit", "in": "query", "schema": {"type": "integer"}},
        {"name": "full", "in": "query", "schema": {"type": "boolean"}}, {"name": "since", "in": "query", "schema": {"type": "string", "format": "date-time"}},
        {"name": "kinds", "in": "query", "schema": {"type": "array", "items": {"$ref": "#/components/schemas/Kind"}}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {"items": {"type": "array", "items": {"$ref": "#/components/schemas/Thing"}}, "total": {"type": "integer"}}}}}}}},
    "post": {"operationId": "CreateThing", "tags": ["Things"], "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/NewThing"}}}},
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Thing"}}}}, "400": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Thing"}}}}}}},
  "/things/{id}": {
    "get": {"operationId": "GetThing", "tags": ["Things"], "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "integer"}}],
      "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Thing"}}}}}},
    "put": {"operationId": "SetThing", "tags": ["Things"], "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "integer"}}],
      "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Thing"}}}}, "responses": {"200": {"content": {"application/json": {"schema": {"type": "boolean"}}}}}},
    "delete": {"operationId": "DeleteThing", "tags": ["Things"], "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "integer"}}], "responses": {"204": {"description": "gone"}}}},
  "/things/{id}/files": {"post": {"operationId": "AddFile", "tags": ["Things"], "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "integer"}}],
    "requestBody": {"content": {"multipart/form-data": {"schema": {"type": "object", "required": ["file"], "properties": {"file": {"type": "string", "format": "binary"}, "label": {"type": "string"}, "hidden": {"type": "boolean"}}}}}},
    "responses": {"200": {"content": {"application/json": {"schema": {"type": "string"}}}}}}},
  "/rules": {"get": {"operationId": "ListRules", "tags": ["Rules"], "responses": {"200": {"content": {"application/json": {"schema": {"type": "array", "items": {"$ref": "#/components/schemas/Rule"}}}}}}}},
  "/login": {"post": {"operationId": "Login", "tags": ["Session"], "requestBody": {"content": {"application/x-www-form-urlencoded": {"schema": {"type": "object", "required": ["user"], "properties": {
      "user": {"type": "string"}, "remember": {"type": "boolean"}, "ttl": {"type": "integer"}}}}}},
    "responses": {"200": {"content": {"text/plain": {"schema": {"type": "string"}}}}}}},
  "/status": {"get": {"operationId": "GetStatus", "tags": ["Session"], "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Status"}}, "text/plain": {"schema": {"$ref": "#/components/schemas/Status"}}}}}}},
  "/ping": {"get": {"operationId": "Ping", "tags": ["Session"], "parameters": [{"name": "loud", "in": "query", "schema": {"type": "boolean"}}], "responses": {"200": {"content": {"text/plain": {"schema": {"type": "string"}}}}}}}},
  "components": {"schemas": {
    "Kind": {"type": "string", "enum": ["Big", "Small"]},
    "Thing": {"type": "object", "required": ["id", "name"], "properties": {"id": {"type": "integer"}, "name": {"type": "string", "nullable": true}, "enabled": {"type": "boolean"},
      "size": {"type": "integer", "format": "int64", "nullable": true}, "tags": {"type": "array", "items": {"type": "string"}}, "kind": {"$ref": "#/components/schemas/Kind"},
      "made": {"type": "string", "format": "date-time"}, "day": {"type": "string", "format": "date", "nullable": true}, "parent": {"$ref": "#/components/schemas/Thing"}}},
    "NewThing": {"type": "object", "required": ["name"], "properties": {"name": {"type": "string"}, "start": {"type": "boolean", "nullable": true}, "note": {"type": "string", "nullable": true},
      "target": {"oneOf": [{"$ref": "#/components/schemas/Disk"}, {"$ref": "#/components/schemas/Share"}], "discriminator": {"propertyName": "type", "mapping": {"disk": "#/components/schemas/Disk", "share": "#/components/schemas/Share"}}},
      "owner": {"oneOf": [{"type": "string"}, {"$ref": "#/components/schemas/Share"}]}}},
    "Disk": {"type": "object", "required": ["type"], "properties": {"type": {"type": "string"}, "path": {"type": "string"}, "readonly": {"type": "boolean"}}},
    "Share": {"type": "object", "required": ["type"], "properties": {"type": {"type": "string"}, "server": {"type": "string"}}},
    "Rule": {"type": "object", "required": ["type"], "discriminator": {"propertyName": "type", "mapping": {"IPV4": "#/components/schemas/IpRule", "MAC": "#/components/schemas/MacRule"}},
      "properties": {"type": {"type": "string"}, "name": {"type": "string"}, "on": {"type": "boolean"}}},
    "IpRule": {"allOf": [{"$ref": "#/components/schemas/Rule"}, {"type": "object", "properties": {"port": {"type": "integer"}}}]},
    "MacRule": {"allOf": [{"$ref": "#/components/schemas/Rule"}, {"type": "object", "properties": {"mac": {"type": "string", "nullable": true}}}]},
    "Status": {"type": "object", "additionalProperties": true, "required": ["up"], "properties": {"up": {"type": "boolean"}, "since": {"type": "string", "format": "date-time"},
      "point": {"type": "array", "prefixItems": [{"type": "number"}, {"type": "number"}]}, "net[n]": {"type": "string", "x-numbered": true}}}}}}`

// What the settings that take more than a yes are given: the fields whose null is kept, how dates and days are written, how the list
// pages, and where a grouped package is imported from.
var (
	everyNull = []string{"Thing.name", "Thing.size", "NewThing.note"}
	everyDate = config.Dates{Send: time.RFC3339, Read: []string{time.RFC3339Nano}}
	everyDay  = config.Dates{Send: time.DateOnly}
	everyPage = config.Paging{Start: "start", Limit: "limit", Items: "items", Total: "total"}
)

const everyImport = "github.com/katbyte/pandorest/generator/testdata/mini"

// together is one setting as the test switches it: its name, and what turns it on.
type together struct {
	name string
	on   func(cfg *config.Service, opts *generator.Options)
}

// settings are the settings tried together, each acting on something everySpec has. The ones for JSON-RPC lists and for answers
// learned from a real server are not among them: they need a document of another kind, or a file of answers.
var settings = []together{
	{"ExpectSameShape", func(cfg *config.Service, _ *generator.Options) { cfg.ExpectSameShape = true }},
	{"ExtraKeys", func(cfg *config.Service, _ *generator.Options) { cfg.ExtraKeys = true }},
	{"Flags", func(cfg *config.Service, _ *generator.Options) { cfg.Flags = true }},
	{"FormFields", func(cfg *config.Service, _ *generator.Options) { cfg.FormFields = true }},
	{"MixedUnions", func(cfg *config.Service, _ *generator.Options) { cfg.MixedUnions = true }},
	{"PreferJSON", func(cfg *config.Service, _ *generator.Options) { cfg.PreferJSON = true }},
	{"SendNull", func(cfg *config.Service, _ *generator.Options) { cfg.SendNull = true }},
	{"SendRequired", func(cfg *config.Service, _ *generator.Options) { cfg.SendRequired = true }},
	{"TextAnswers", func(cfg *config.Service, _ *generator.Options) { cfg.TextAnswers = true }},
	{"Tuples", func(cfg *config.Service, _ *generator.Options) { cfg.Tuples = true }},
	{"TypedUnions", func(cfg *config.Service, _ *generator.Options) { cfg.TypedUnions = true }},
	{"UploadFields", func(cfg *config.Service, _ *generator.Options) { cfg.UploadFields = true }},
	{"KeepNull", func(cfg *config.Service, _ *generator.Options) { cfg.KeepNull = everyNull }},
	{"WrittenWhole", func(cfg *config.Service, _ *generator.Options) { cfg.WrittenWhole = []string{"Thing"} }},
	{"Dates", func(cfg *config.Service, _ *generator.Options) { cfg.Dates, cfg.Days = everyDate, everyDay }},
	{"Paging", func(cfg *config.Service, _ *generator.Options) { cfg.Paging = &everyPage }},
	{"PathNaming", func(cfg *config.Service, _ *generator.Options) { cfg.Naming = config.PathNaming }},
	{"Grouped", func(_ *config.Service, opts *generator.Options) { opts.Grouped, opts.ImportPath = true, everyImport }},
	{"InlineSingleOptions", func(_ *config.Service, opts *generator.Options) { opts.InlineSingleOptions = true }},
	{"OptionsByName", func(_ *config.Service, opts *generator.Options) { opts.OptionsByName = true }},
	{"Windows", func(_ *config.Service, opts *generator.Options) { opts.Windows = true }},
	{"AnswerIn", func(_ *config.Service, opts *generator.Options) { opts.AnswerIn = "data" }},
}

// Settings are each proved alone by a test of their own; this proves them together. Every two of them are switched on together, each
// on without the other, and both off, in as few packages as that takes (eight for up to thirty-five settings), and all at once in
// one more. Each package must import, generate, vet and pass its own generated tests. One that does not is cut down to the fewest
// settings that still fail, and those are named.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestSettingsTogether(t *testing.T) {
	rows := everyPair(len(settings))
	for a := range settings {
		for b := a + 1; b < len(settings); b++ {
			seen := map[[2]bool]bool{}
			for _, row := range rows {
				seen[[2]bool{row[a], row[b]}] = true
			}
			if len(seen) != 4 {
				t.Fatalf("%s and %s are not tried every way: %v", settings[a].name, settings[b].name, seen)
			}
		}
	}
	rows = append(rows, slices.Repeat([]bool{true}, len(settings)))
	if !t.Run("none", func(t *testing.T) {
		if err := generateWith(t, make([]bool, len(settings))); err != nil {
			t.Fatalf("with no setting on, so the document is at fault and not a setting: %v", err)
		}
	}) {
		return
	}

	for i, row := range rows[1:] {
		t.Run(fmt.Sprintf("package %d", i+1), func(t *testing.T) {
			err := generateWith(t, row)
			if err == nil {
				return
			}

			// cut down to the fewest settings that still fail
			for at := range row {
				if !row[at] {
					continue
				}
				row[at] = false
				if again := generateWith(t, row); again == nil {
					row[at] = true
				} else {
					err = again
				}
			}
			t.Errorf("%s together: %v", strings.Join(namesOf(row), ", "), err)
		})
	}
}

// notTogether are the yes-or-no settings the test leaves out, and why. A setting added to the config must join settings or this list,
// so none is left untried by oversight.
var notTogether = map[string]string{
	"IgnoreSpacing": "for a JSON-RPC list, which everySpec is not",
	"IsRead":        "for a service of calls, which everySpec is not",
	"LearnAnswers":  "needs a file of answers beside the document",
	"LearnFields":   "needs a file of answers beside the document",
}

// Every yes-or-no setting of a service's config, and of the generator's options, is among the settings tried together or among those
// left out with a reason.
func TestSettingsTogetherCoversEverySetting(t *testing.T) {
	t.Parallel()

	tried := map[string]bool{}
	for _, s := range settings {
		tried[s.name] = true
	}
	for _, of := range []reflect.Type{reflect.TypeFor[config.Service](), reflect.TypeFor[generator.Options]()} {
		for f := range of.Fields() {
			if f.Type.Kind() == reflect.Bool && !tried[f.Name] && notTogether[f.Name] == "" {
				t.Errorf("%s.%s is neither tried with the other settings nor left out with a reason", of.Name(), f.Name)
			}
		}
	}
	for name := range notTogether {
		if tried[name] {
			t.Errorf("%s is tried and also listed as left out", name)
		}
	}
}

// everyPair is the fewest rows of n switches in which every two switches are seen both on, each on alone, and both off. The first
// row is all off; each switch is then on in its own half of the other rows, no two alike, so any two share a row, and each has a row
// the other lacks.
func everyPair(n int) [][]bool {
	for size := 2; ; size++ {
		var picks [][]int
		var pick func(from int, held []int)
		pick = func(from int, held []int) {
			if len(held) == size/2 {
				picks = append(picks, slices.Clone(held))

				return
			}
			for r := from; r < size; r++ {
				pick(r+1, append(held, r))
			}
		}
		pick(1, nil)
		if len(picks) < n || 2*(size/2) <= size-1 {
			continue
		}

		rows := make([][]bool, size)
		for r := range rows {
			rows[r] = make([]bool, n)
		}
		for at := range n {
			for _, r := range picks[at] {
				rows[r][at] = true
			}
		}

		return rows
	}
}

// namesOf are the settings a row has on.
func namesOf(row []bool) []string {
	var names []string
	for at, on := range row {
		if on {
			names = append(names, settings[at].name)
		}
	}

	return names
}

// generateWith imports everySpec and generates its package with the settings a row has on, then vets it and runs its tests. The error
// says which step failed, with what the go command said cut short.
func generateWith(t *testing.T, row []bool) error {
	t.Helper()

	cfg := config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}
	opts := generator.Options{Dir: filepath.Join("testdata", "mini"), Definitions: "api-defs/mini", ClientImport: testClient}
	for at, on := range row {
		if on {
			settings[at].on(&cfg, &opts)
		}
	}
	// kept when asked, for the lint of what the generator writes; a grouped package stays at testdata/mini, which its import path names
	keep := os.Getenv("PANDOREST_KEEP_TESTDATA") != ""
	if keep && !opts.Grouped {
		opts.Dir = filepath.Join("testdata", strings.ToLower(strings.ReplaceAll(t.Name(), "/", "_")))
	}
	if !keep {
		t.Cleanup(func() { _ = os.RemoveAll("testdata") })
	}

	spec, err := openapi.Parse([]byte(everySpec))
	if err != nil {
		return fmt.Errorf("reading the document: %w", err)
	}
	svc, err := importer.FromSpec(cfg, spec, nil, nil)
	if err != nil {
		return fmt.Errorf("importing: %w", err)
	}
	if err := os.RemoveAll(opts.Dir); err != nil {
		return err
	}
	if _, err := generator.Generate(svc, opts); err != nil {
		return fmt.Errorf("generating: %w", err)
	}

	where := "./" + filepath.ToSlash(opts.Dir)
	if opts.Grouped {
		where += "/..."
	}
	for _, step := range []string{"vet", "test"} {
		if out, err := exec.CommandContext(t.Context(), "go", step, where).CombinedOutput(); err != nil { //nolint:gosec // a fixed command on the test's own package
			return fmt.Errorf("go %s: %w\n%.1500s", step, err, out)
		}
	}

	return nil
}
