package generator_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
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
	"github.com/katbyte/pandorest/importer/workarounds"
	"github.com/katbyte/pandorest/openapi"
	"github.com/katbyte/pandorest/shapes"
)

// everySpec is one document with something for every setting to act on: a list that pages, a record sent and read with nulls, required
// fields, dates and yes-or-nos, choices of records written both ways, a form, an upload, text answers, a record with keys beyond its
// fields, numbered keys and a list of set length. It is also wrong in each way a workaround puts right: answers, statuses, parameters and
// fields left out or declared as something else, a page that is no part of the API, and a queue of commands taken as an open record.
const everySpec = `{"openapi": "3.0.1", "info": {"title": "Every", "version": "1"}, "paths": {
  "/things": {
    "get": {"operationId": "ListThings", "tags": ["Things"], "parameters": [
        {"name": "start", "in": "query", "schema": {"type": "integer"}}, {"name": "limit", "in": "query", "schema": {"type": "integer"}},
        {"name": "full", "in": "query", "schema": {"type": "boolean"}}, {"name": "since", "in": "query", "schema": {"type": "string", "format": "date-time"}},
        {"name": "kinds", "in": "query", "schema": {"type": "array", "items": {"$ref": "#/components/schemas/Kind"}}}, {"name": "names", "in": "query", "schema": {"type": "string"}}],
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
  "/ping": {"get": {"operationId": "Ping", "tags": ["Session"], "parameters": [{"name": "loud", "in": "query", "schema": {"type": "boolean"}}], "responses": {"200": {"content": {"text/plain": {"schema": {"type": "string"}}}}}}},
  "/ui": {"get": {"operationId": "Home", "tags": ["Session"], "responses": {"200": {"content": {"text/html": {"schema": {"type": "string"}}}}}}},
  "/version": {"get": {"operationId": "GetVersion", "tags": ["Session"], "responses": {"200": {"description": "ok"}}}},
  "/motd": {"get": {"operationId": "GetMotd", "tags": ["Session"], "responses": {"200": {"content": {"application/json": {"schema": {"type": "string"}}}}}}},
  "/notes": {
    "get": {"operationId": "GetNotes", "tags": ["Notes"], "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {
      "count": {"type": "integer"}, "config": {"type": "object", "properties": {"colour": {"type": "string"}, "pinned": {"type": "boolean"}}}}}}}}}},
    "post": {"operationId": "AddNote", "tags": ["Notes"], "requestBody": {"content": {"application/json": {"schema": {"type": "object", "properties": {"text": {"type": "string"}, "ref": {"type": "integer"}}}}}},
      "responses": {"200": {"content": {"application/json": {"schema": {"type": "object", "properties": {
        "id": {"type": "integer"}, "config": {"type": "object", "properties": {"colour": {"type": "string"}, "pinned": {"type": "boolean"}}}}}}}}}}},
  "/notes/{id}": {
    "get": {"operationId": "GetNote", "tags": ["Notes"], "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "integer"}}], "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Share"}}}}}},
    "put": {"operationId": "SetNote", "tags": ["Notes"], "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "string"}}],
      "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/Share"}}}}, "responses": {"204": {"description": "ok"}}}},
  "/command": {"post": {"operationId": "PostCommand", "tags": ["Command"], "requestBody": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/CommandResource"}}}},
    "responses": {"201": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/CommandResource"}}}}}}},
  "/command/{id}": {"get": {"operationId": "GetCommandById", "tags": ["Command"], "parameters": [{"name": "id", "in": "path", "required": true, "schema": {"type": "integer"}}],
    "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/CommandResource"}}}}}}}},
  "components": {"schemas": {
    "Kind": {"type": "string", "enum": ["Big", "Small"]},
    "Thing": {"type": "object", "required": ["id", "name", "tags"], "properties": {"id": {"type": "integer"}, "name": {"type": "string", "nullable": true}, "enabled": {"type": "boolean"},
      "size": {"type": "integer", "format": "int64", "nullable": true}, "tags": {"type": "array", "items": {"type": "string"}}, "kind": {"$ref": "#/components/schemas/Kind"},
      "made": {"type": "string", "format": "date-time"}, "day": {"type": "string", "format": "date", "nullable": true}, "parent": {"$ref": "#/components/schemas/Thing"},
      "extra": {"type": "object"}, "weight": {"type": "number"}, "seen": {"type": "string"}, "born": {"type": "string"}, "updated": {"type": "string"}, "due": {"type": "string"},
      "stamp": {"type": "integer"}, "status": {"type": "string"}}},
    "NewThing": {"type": "object", "required": ["name", "labels"], "properties": {"name": {"type": "string"}, "labels": {"type": "array", "items": {"type": "string"}}, "start": {"type": "boolean", "nullable": true}, "note": {"type": "string", "nullable": true},
      "target": {"oneOf": [{"$ref": "#/components/schemas/Disk"}, {"$ref": "#/components/schemas/Share"}], "discriminator": {"propertyName": "type", "mapping": {"disk": "#/components/schemas/Disk", "share": "#/components/schemas/Share"}}},
      "owner": {"oneOf": [{"type": "string"}, {"$ref": "#/components/schemas/Share"}]}}},
    "Disk": {"type": "object", "required": ["type"], "properties": {"type": {"type": "string"}, "path": {"type": "string"}, "readonly": {"type": "boolean"}}},
    "Share": {"type": "object", "required": ["type"], "properties": {"type": {"type": "string"}, "server": {"type": "string"}, "updated": {"type": "string"}, "due": {"type": "string"}}},
    "CommandResource": {"type": "object", "properties": {"id": {"type": "integer"}, "name": {"type": "string"}, "status": {"$ref": "#/components/schemas/CommandStatus"}, "body": {"type": "object", "additionalProperties": {}}}},
    "CommandStatus": {"type": "string", "enum": ["queued", "completed", "failed"]},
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
	callDate  = config.Dates{Send: "$date", Read: []string{time.RFC3339}}
)

const everyImport = "github.com/katbyte/pandorest/generator/testdata/mini"

// together is one setting or workaround as the test switches it: its name, and what turns it on, or the workaround applied to the
// document before it is imported.
type together struct {
	name string
	on   func(cfg *config.Service, opts *generator.Options)
	fix  workarounds.Workaround
}

// always is the one workaround every package has applied; fixes sets it.
var always workarounds.Workaround

// fixes are the workaround helpers tried together and with the settings, each putting right something everySpec has wrong.
func fixes() []together {
	about := func(name string) workarounds.About {
		return workarounds.About{Name: "mini-" + name, Service: "mini", Bug: "everySpec is wrong here"}
	}
	count := &openapi.Schema{Type: openapi.TypeObject, Properties: map[string]*openapi.Schema{"count": {Type: openapi.TypeInteger}}}
	result := &openapi.Schema{Type: openapi.TypeObject, Properties: map[string]*openapi.Schema{"ok": {Type: openapi.TypeBoolean}, "message": {Type: openapi.TypeString}}}
	commands := workarounds.CommandSet{Post: "POST /command", Get: "GET /command/{id}", Status: "status", Finished: []string{"completed", "failed"}, Failed: []string{"failed"}, Commands: map[string]map[string]*openapi.Schema{"Refresh": {"thingId": {Type: openapi.TypeInteger}}, "Sync": {}}, Body: "body"}

	// in every package: the import refuses a document that leaves an answer out. It says JSON and not what it holds, which a learned
	// answer then does
	always = workarounds.UndeclaredAnswers(about("UndeclaredAnswers"), map[string]workarounds.Answer{"GET /version": workarounds.JSON()})

	return []together{
		{name: "NotAPI", fix: workarounds.NotAPI(about("NotAPI"), "/ui")},
		{name: "WrongAnswers", fix: workarounds.WrongAnswers(about("WrongAnswers"), map[string]workarounds.Correction{"GET /motd": {Declared: workarounds.JSONString(), Answers: workarounds.Text("text/plain")}})},
		{name: "WrongStatus", fix: workarounds.WrongStatus(about("WrongStatus"), http.StatusOK, map[int][]string{http.StatusCreated: {"POST /things/{id}/files"}})},
		{name: "UndeclaredParameters", fix: workarounds.UndeclaredParameters(about("UndeclaredParameters"), []string{"GET /rules"}, workarounds.Param{Name: "name", In: openapi.InQuery, Type: openapi.TypeString})},
		{name: "UndeclaredProperties", fix: workarounds.UndeclaredProperties(about("UndeclaredProperties"), map[string]map[string]*openapi.Schema{"Share": {"port": {Type: openapi.TypeInteger}}})},
		{name: "NamedTypes", fix: workarounds.NamedTypes(about("NamedTypes"), testClient, map[string]string{"Disk.path": "client.Secret[string]"})},
		{name: "DeclaredShapes", fix: workarounds.DeclaredShapes(about("DeclaredShapes"), map[string]*openapi.Schema{"Thing.extra": count})},
		{name: "UndeclaredNulls", fix: workarounds.UndeclaredNulls(about("UndeclaredNulls"), "Share.server")},
		{name: "UndeclaredSentNulls", fix: workarounds.UndeclaredSentNulls(about("UndeclaredSentNulls"), "POST /notes ref")},
		{name: "NumbersAsText", fix: workarounds.NumbersAsText(about("NumbersAsText"), "Thing.weight")},
		{name: "UndeclaredDates", fix: workarounds.UndeclaredDates(about("UndeclaredDates"), "seen")},
		{name: "UndeclaredDays", fix: workarounds.UndeclaredDays(about("UndeclaredDays"), "born")},
		{name: "UndeclaredDatesExcept", fix: workarounds.UndeclaredDatesExcept(about("UndeclaredDatesExcept"), map[string][]string{"Share": {"updated"}}, "updated")},
		{name: "UndeclaredDaysExcept", fix: workarounds.UndeclaredDaysExcept(about("UndeclaredDaysExcept"), map[string][]string{"Share": {"due"}}, "due")},
		{name: "UndeclaredUnixDates", fix: workarounds.UndeclaredUnixDates(about("UndeclaredUnixDates"), "seconds", "stamp")},
		{name: "UndeclaredEnums", fix: workarounds.UndeclaredEnums(about("UndeclaredEnums"), map[string]workarounds.Enum{"status": {Name: "ThingStatus", Values: []string{"new", "done"}, In: []string{"Thing .status"}}})},
		{name: "JoinedLists", fix: workarounds.JoinedLists(about("JoinedLists"), map[string]workarounds.Joined{"names": {Of: "string"}})},
		{name: "NumberedPathIDs", fix: workarounds.NumberedPathIDs(about("NumberedPathIDs"))},
		{name: "EnumValues", fix: workarounds.EnumValues(about("EnumValues"), map[string][]string{"Kind": {"Huge"}})},
		{name: "OneRecord", fix: workarounds.OneRecord(about("OneRecord"), map[string][]string{"NoteConfig": {"GET /notes config", "POST /notes config"}})},
		{name: "DeclaredSchemas", fix: workarounds.DeclaredSchemas(about("DeclaredSchemas"), map[string]*openapi.Schema{"Result": result})},
		{name: "AlsoAnswers", fix: workarounds.AlsoAnswers(about("AlsoAnswers"), map[string]map[int]workarounds.Answer{"DELETE /things/{id}": {http.StatusConflict: workarounds.Model("Thing")}})},
		{name: "Commands", fix: workarounds.Commands(about("Commands"), commands)},
	}
}

// everySeen is what a real server was seen to answer everySpec's calls with: an answer the document does not describe, and a record
// with a field it leaves out.
var everySeen = map[string]string{
	"GET /version":     `{"version": "1.2", "build": 7}`,
	"GET /things/{id}": `{"id": 1, "name": "a", "colour": "red", "owner": {"name": "kt"}}`,
}

// settings are the settings and workarounds tried together on everySpec, each acting on something it has.
var settings = append([]together{
	{name: "ExpectSameShape", on: func(cfg *config.Service, _ *generator.Options) { cfg.ExpectSameShape = true }},
	{name: "ExtraKeys", on: func(cfg *config.Service, _ *generator.Options) { cfg.ExtraKeys = true }},
	{name: "Flags", on: func(cfg *config.Service, _ *generator.Options) { cfg.Flags = true }},
	{name: "Int64", on: func(cfg *config.Service, _ *generator.Options) { cfg.Int64 = true }},
	{name: "FormFields", on: func(cfg *config.Service, _ *generator.Options) { cfg.FormFields = true }},
	{name: "MixedUnions", on: func(cfg *config.Service, _ *generator.Options) { cfg.MixedUnions = true }},
	{name: "PreferJSON", on: func(cfg *config.Service, _ *generator.Options) { cfg.PreferJSON = true }},
	{name: "SendNull", on: func(cfg *config.Service, _ *generator.Options) { cfg.SendNull = true }},
	{name: "SendRequired", on: func(cfg *config.Service, _ *generator.Options) { cfg.SendRequired = true }},
	{name: "SendEmptyLists", on: func(cfg *config.Service, _ *generator.Options) { cfg.SendEmptyLists = true }},
	{name: "TextAnswers", on: func(cfg *config.Service, _ *generator.Options) { cfg.TextAnswers = true }},
	{name: "Tuples", on: func(cfg *config.Service, _ *generator.Options) { cfg.Tuples = true }},
	{name: "TypedUnions", on: func(cfg *config.Service, _ *generator.Options) { cfg.TypedUnions = true }},
	{name: "UploadFields", on: func(cfg *config.Service, _ *generator.Options) { cfg.UploadFields = true }},
	{name: "KeepNull", on: func(cfg *config.Service, _ *generator.Options) { cfg.KeepNull = everyNull }},
	{name: "WrittenWhole", on: func(cfg *config.Service, _ *generator.Options) { cfg.WrittenWhole = []string{"Thing"} }},
	{name: "Dates", on: func(cfg *config.Service, _ *generator.Options) { cfg.Dates, cfg.Days = everyDate, everyDay }},
	{name: "Paging", on: func(cfg *config.Service, _ *generator.Options) { cfg.Paging = &everyPage }},
	{name: "PathNaming", on: func(cfg *config.Service, _ *generator.Options) { cfg.Naming = config.PathNaming }},
	{name: "Grouped", on: func(_ *config.Service, opts *generator.Options) { opts.Grouped, opts.ImportPath = true, everyImport }},
	{name: "InlineSingleOptions", on: func(_ *config.Service, opts *generator.Options) { opts.InlineSingleOptions = true }},
	{name: "OptionsByName", on: func(_ *config.Service, opts *generator.Options) { opts.OptionsByName = true }},
	{name: "Windows", on: func(_ *config.Service, opts *generator.Options) { opts.Windows = true }},
	{name: "AnswerIn", on: func(_ *config.Service, opts *generator.Options) { opts.AnswerIn = "data" }},
	{name: "LearnAnswers", on: func(cfg *config.Service, _ *generator.Options) { cfg.LearnAnswers = true }},
	{name: "LearnFields", on: func(cfg *config.Service, _ *generator.Options) { cfg.LearnFields = true }},
}, fixes()...)

// everyCalls is a list of JSON-RPC methods with something for each setting of a service of calls to act on: the lists the tests of one
// setting each use, and a record written out twice at two depths of indent.
var everyCalls = "{" + strings.Join([]string{methodsOf(callMethods), methodsOf(triggerMethods), methodsOf(manifestMethods), methodsOf(nullMethods), `
  "device.get": {"description": "A device.", "roles": ["READONLY_ADMIN"], "accepts": [], "returns": [
    {
      "title": "Device", "type": "object", "_name_": "result", "_required_": true,
      "properties": {
        "labels": {"type": "array", "items": {
          "type": "string"
        }}
      }
    }
  ]},
  "device.list": {"description": "Every device.", "roles": ["READONLY_ADMIN"], "accepts": [], "returns": [{"type": "array", "_name_": "result", "_required_": true, "items": {
      "title": "Device", "type": "object",
      "properties": {
        "labels": {"type": "array", "items": {
          "type": "string"
        }}
      }
    }}]},
  "device.tag": {"description": "Label a device.", "roles": ["FULL_ADMIN"], "accepts": [{"title": "DeviceTags", "type": "object", "_name_": "tags", "_required_": true, "properties": {
      "labels": {"title": "labels", "type": "array", "items": {"type": "string"}, "_name_": "labels", "_required_": true}}}],
    "returns": [{"title": "result", "type": "null", "_name_": "result", "_required_": true}]},
  "device.raw": {"description": "What a device says of itself.", "roles": ["READONLY_ADMIN"], "accepts": [], "returns": [{"title": "result", "_name_": "result", "_required_": true}]}
`}, ",") + "}"

// methodsOf are the methods of a list, without the braces around them, to join with another's.
func methodsOf(list string) string {
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(list), "{"), "}")
}

// callsSeen is what a real server was seen to answer the one call whose answer the list leaves open.
var callsSeen = map[string]string{"device.raw": `{"model": "x1", "ports": 4}`}

// callSettings are the settings tried together on everyCalls.
var callSettings = []together{
	{name: "IsRead", on: func(_ *config.Service, opts *generator.Options) { opts.IsRead = true }},
	{name: "IgnoreSpacing", on: func(cfg *config.Service, _ *generator.Options) { cfg.IgnoreSpacing = true }},
	{name: "ExtraKeys", on: func(cfg *config.Service, _ *generator.Options) { cfg.ExtraKeys = true }},
	{name: "MixedUnions", on: func(cfg *config.Service, _ *generator.Options) { cfg.MixedUnions = true }},
	{name: "TypedUnions", on: func(cfg *config.Service, _ *generator.Options) { cfg.TypedUnions = true }},
	{name: "Tuples", on: func(cfg *config.Service, _ *generator.Options) { cfg.Tuples = true }},
	{name: "SendNull", on: func(cfg *config.Service, _ *generator.Options) { cfg.SendNull = true }},
	{name: "SendRequired", on: func(cfg *config.Service, _ *generator.Options) { cfg.SendRequired = true }},
	{name: "SendEmptyLists", on: func(cfg *config.Service, _ *generator.Options) { cfg.SendEmptyLists = true }},
	{name: "Flags", on: func(cfg *config.Service, _ *generator.Options) { cfg.Flags = true }},
	{name: "Int64", on: func(cfg *config.Service, _ *generator.Options) { cfg.Int64 = true }},
	{name: "KeepNull", on: func(cfg *config.Service, _ *generator.Options) { cfg.KeepNull = []string{"RegistryEntry.area_id"} }},
	{name: "Dates", on: func(cfg *config.Service, _ *generator.Options) { cfg.Dates = callDate }},
	{name: "LearnAnswers", on: func(cfg *config.Service, _ *generator.Options) { cfg.LearnAnswers = true }},
	{name: "Grouped", on: func(_ *config.Service, opts *generator.Options) { opts.Grouped, opts.ImportPath = true, everyImport }},
	{name: "InlineSingleOptions", on: func(_ *config.Service, opts *generator.Options) { opts.InlineSingleOptions = true }},
	{name: "OptionsByName", on: func(_ *config.Service, opts *generator.Options) { opts.OptionsByName = true }},
}

// trial is one document tried under its settings and workarounds: what every package of it has, the document and what a server was
// seen to answer it with, the workarounds always applied, and those switched.
type trial struct {
	name     string
	base     config.Service
	document string
	seen     map[string]string
	always   func() []workarounds.Workaround
	switches []together
}

// trials are a service of requests and a service of calls.
var trials = []trial{
	{name: "requests", base: config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Auth: "APIKey"}, document: everySpec, seen: everySeen, always: func() []workarounds.Workaround { return []workarounds.Workaround{always} }, switches: settings},
	{name: "calls", base: config.Service{Name: "mini", Package: "mini", Naming: config.OperationIDNaming, Document: config.JSONRPCDocument, ReadRole: "READONLY_ADMIN"}, document: everyCalls, seen: callsSeen, switches: callSettings},
}

// Settings and workarounds are each proved alone by a test of their own; this proves them together. For a service of requests and for a
// service of calls, every two are switched on together, each on without the other, and both off, in as few packages as that takes,
// and all at once in one more. Each package must import, generate, vet and pass its own generated tests. One that does not is cut down
// to the fewest switches that still fail, and those are named.
//
//nolint:paralleltest // writes the testdata package the other tests would remove
func TestSettingsTogether(t *testing.T) {
	for _, tr := range trials {
		t.Run(tr.name, func(t *testing.T) {
			rows := everyPair(len(tr.switches))
			for a := range tr.switches {
				for b := a + 1; b < len(tr.switches); b++ {
					seen := map[[2]bool]bool{}
					for _, row := range rows {
						seen[[2]bool{row[a], row[b]}] = true
					}
					if len(seen) != 4 {
						t.Fatalf("%s and %s are not tried every way: %v", tr.switches[a].name, tr.switches[b].name, seen)
					}
				}
			}
			rows = append(rows, slices.Repeat([]bool{true}, len(tr.switches)))
			if !t.Run("none", func(t *testing.T) {
				if err := tr.generate(t, rows[0]); err != nil {
					t.Fatalf("with nothing switched on, so the document is at fault: %v", err)
				}
			}) {
				return
			}

			for i, row := range rows[1:] {
				t.Run(fmt.Sprintf("package %d", i+1), func(t *testing.T) {
					err := tr.generate(t, row)
					if err == nil {
						return
					}

					// cut down to the fewest switches that still fail
					for at := range row {
						if !row[at] {
							continue
						}
						row[at] = false
						if again := tr.generate(t, row); again == nil {
							row[at] = true
						} else {
							err = again
						}
					}
					t.Errorf("%s together: %v", strings.Join(tr.on(row), ", "), err)
				})
			}
		})
	}
}

// notTogether are the yes-or-no settings no trial switches, and why. A setting added to the config must join a trial or this list, so
// none is left untried by oversight.
var notTogether = map[string]string{}

// Every yes-or-no setting of a service's config and of the generator's options, and every workaround helper, is switched in a trial or
// left out with a reason.
func TestSettingsTogetherCoversEverySetting(t *testing.T) {
	t.Parallel()

	tried := map[string]bool{"UndeclaredAnswers": true}
	for _, tr := range trials {
		for _, s := range tr.switches {
			tried[s.name] = true
		}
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

	// a workaround helper is a function of the workarounds package that hands back a Workaround
	files, err := filepath.Glob(filepath.Join("..", "importer", "workarounds", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	helpers := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !fn.Name.IsExported() || fn.Type.Results == nil || len(fn.Type.Results.List) != 1 {
				continue
			}
			if result, ok := fn.Type.Results.List[0].Type.(*ast.Ident); !ok || result.Name != "Workaround" {
				continue
			}
			helpers++
			if !tried[fn.Name.Name] && notTogether[fn.Name.Name] == "" {
				t.Errorf("the workaround helper %s is neither tried with the others nor left out with a reason", fn.Name.Name)
			}
		}
	}
	if helpers == 0 {
		t.Error("no workaround helper was found, so none was checked")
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

// on are the names of the switches a row has on.
func (tr trial) on(row []bool) []string {
	var names []string
	for at, on := range row {
		if on {
			names = append(names, tr.switches[at].name)
		}
	}

	return names
}

// generate writes the trial's document and what was seen of it where a service keeps them, imports it with the settings and
// workarounds a row has on, and generates its package, then vets it and runs its tests. The error says which step failed, with what
// the go command said cut short.
func (tr trial) generate(t *testing.T, row []bool) error {
	t.Helper()

	cfg := tr.base.In(t.TempDir())
	opts := generator.Options{Dir: filepath.Join("testdata", "mini"), Definitions: "api-defs/mini", ClientImport: testClient}
	var all []workarounds.Workaround
	if tr.always != nil {
		all = tr.always()
	}
	for at, on := range row {
		switch s := tr.switches[at]; {
		case !on:
		case s.fix != nil:
			all = append(all, s.fix)
		default:
			s.on(&cfg, &opts)
		}
	}
	// kept when asked, for the lint of what the generator writes; a grouped package stays at testdata/mini, which its import path names
	keep := os.Getenv("PANDOREST_KEEP_TESTDATA") != ""
	if keep && !opts.Grouped {
		opts.Dir = filepath.Join("testdata", strings.ToLower(strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())))
	}
	if !keep {
		t.Cleanup(func() { _ = os.RemoveAll("testdata") })
	}

	seen := shapes.File{}
	for place, answer := range tr.seen {
		shape, err := shapes.Rules{}.Of(place, []byte(answer))
		if err != nil {
			return fmt.Errorf("reading what was seen at %s: %w", place, err)
		}
		seen[place] = shape
	}
	if err := os.MkdirAll(cfg.Path(filepath.Dir(cfg.SpecPath("1"))), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(cfg.Path(cfg.SpecPath("1")), []byte(tr.document), 0o600); err != nil {
		return err
	}
	if err := seen.Save(cfg.Path(cfg.AnswersPath("1"))); err != nil {
		return err
	}
	cfg, err := cfg.Resolve()
	if err != nil {
		return fmt.Errorf("finding the document: %w", err)
	}

	svc, err := importer.Import(cfg, all, nil)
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
