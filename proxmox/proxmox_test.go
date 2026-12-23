package proxmox_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/katbyte/pandorest/openapi"
	"github.com/katbyte/pandorest/proxmox"
)

// description is a few paths as Proxmox writes them, inside the apidoc.js it publishes: a read said to answer nothing, a list of
// records written as all of two, a write that takes a body, a value that is one of several shapes, and a read and a write whose values
// are written as all of several records, one inside another.
const description = `const apiSchema = [
  {"path": "/nodes", "text": "nodes", "info": {"GET": {"description": "Cluster node index.", "parameters": {"additionalProperties": 0}, "returns": {"type": "null"}}},
   "children": [
    {"path": "/nodes/{node}/tasks", "text": "tasks", "info": {
      "GET": {"description": "Read task list for one node.\nMore words.", "parameters": {"additionalProperties": 0, "properties": {
        "node": {"type": "string", "format": "pve-node"},
        "limit": {"type": "integer", "optional": 1, "minimum": 0},
        "running": {"type": "boolean", "optional": "1"}}},
        "returns": {"type": "array", "items": {"allOf": [
          {"type": "object", "properties": {"upid": {"type": "string"}, "comment": {"type": "string", "optional": 1}}, "additionalProperties": false},
          {"type": "object", "properties": {"status": {"type": "string", "enum": ["ok", "error"]}}, "additionalProperties": 1}]}}},
      "POST": {"description": "Start a task.", "parameters": {"properties": {
        "node": {"type": "string"},
        "kind": {"type": "string"},
        "note": {"type": "string", "optional": true},
        "target": {"oneOf": [{"type": "string"}, {"type": "object"}], "optional": 1}}},
        "returns": {"type": "string"}},
      "DELETE": {"description": "Clear the list.", "parameters": {"properties": {"node": {"type": "string"}}}, "returns": {"type": "null"}}}},
    {"path": "/stores", "text": "stores", "info": {
      "POST": {"description": "Make a store of some kind.", "parameters": {"type": "object", "allOf": [
        {"type": "object", "properties": {"store": {"type": "string", "description": "Its name."}}},
        {"type-property": "kind", "type-property-schema": {"type": "string", "description": "What kind it is.", "enum": ["dir", "nfs"]}, "oneOf": [
          {"instance-type": "dir", "properties": {"path": {"type": "string"}, "shared": {"type": "boolean", "optional": 1}, "content": {"type": "string"}}},
          {"instance-type": "nfs", "properties": {"server": {"type": "string"}, "shared": {"type": "boolean"}, "content": {"type": "string"}, "disk[n]": {"type": "string", "optional": 1}}}]}]},
        "returns": {"type": "null"}}}},
    {"path": "/nodes/{node}/files", "text": "files", "info": {
      "GET": {"description": "List a backup's files.", "parameters": {"type": "object", "allOf": [
        {"type": "object", "additionalProperties": false, "properties": {"node": {"type": "string", "description": "The node."}, "ns": {"type": "string", "optional": 1}}},
        {"type": "object", "allOf": [
          {"type": "object", "properties": {"backup-time": {"type": "integer"}}},
          {"type": "object", "properties": {"backup-id": {"type": "string"}}}]}]},
        "returns": {"type": "array", "items": {"type": "string"}}},
      "PUT": {"description": "Note a backup.", "parameters": {"allOf": [
        {"type": "object", "properties": {"node": {"type": "string"}, "notes": {"type": "string"}, "net[n]": {"type": "string", "optional": 1}}},
        {"type": "object", "properties": {"ns": {"type": "string", "optional": 1}}}]}, "returns": {"type": "null"}}}}]}
];

Ext.onReady(function() {});`

// A description becomes calls under /api2/json, a path's values in the path, the rest in a read's query or a write's body, required
// unless optional; a read said to answer nothing is left open, a record of two is one, and a value of several shapes is left open.
func TestParse(t *testing.T) {
	t.Parallel()

	spec, notes, err := proxmox.Parse([]byte(description), "pbs", "4.0")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"1 values that are one of several shapes are left open", "1 reads said to answer nothing have their answers left open"}; !slices.Equal(notes, want) {
		t.Errorf("notes = %q", notes)
	}

	index := spec.Operation("GET", "/api2/json/nodes")
	if index == nil || index.Tags[0] != "nodes" || index.Responses["200"].Content["application/json"].Schema.Type != "" {
		t.Fatalf("GET /nodes = %+v", index)
	}

	read := spec.Operation("GET", "/api2/json/nodes/{node}/tasks")
	if read.Summary != "Read task list for one node." || read.RequestBody != nil {
		t.Errorf("GET tasks = %+v", read)
	}
	params := make([]string, 0, len(read.Parameters))
	for _, p := range read.Parameters {
		params = append(params, p.In+" "+p.Name+" "+p.Schema.Type+map[bool]string{true: " required"}[p.Required])
	}
	if want := []string{"path node string required", "query limit integer", "query running boolean"}; !slices.Equal(params, want) {
		t.Errorf("GET tasks takes %q", params)
	}
	task := read.Responses["200"].Content["application/json"].Schema.Items
	if task.Type != openapi.TypeObject || len(task.AllOf) != 0 || len(task.Properties) != 3 || !slices.Equal(task.Required, []string{"status", "upid"}) || string(task.AdditionalProperties) != "true" {
		t.Errorf("a task = %+v, want one record of both parts", task)
	}

	start := spec.Operation("POST", "/api2/json/nodes/{node}/tasks")
	body := start.RequestBody.Content["application/json"].Schema
	if len(start.Parameters) != 1 || !start.RequestBody.Required || !slices.Equal(body.Required, []string{"kind"}) || len(body.Properties) != 3 || body.Properties["target"].Type != "" {
		t.Errorf("POST tasks takes %+v, body %+v", start.Parameters, body)
	}
	if emptied := spec.Operation("DELETE", "/api2/json/nodes/{node}/tasks"); emptied.Responses["200"].Content != nil {
		t.Errorf("a write said to answer nothing answers %+v", emptied.Responses["200"].Content)
	}

	// values written as all of several records are the call's values all the same (most of Proxmox Backup Server's calls)
	files := spec.Operation("GET", "/api2/json/nodes/{node}/files")
	params = params[:0]
	for _, p := range files.Parameters {
		params = append(params, p.In+" "+p.Name+" "+p.Schema.Type+map[bool]string{true: " required"}[p.Required])
	}
	if want := []string{"path node string required", "query backup-id string required", "query backup-time integer required", "query ns string"}; !slices.Equal(params, want) || files.Parameters[0].Description != "The node." {
		t.Errorf("GET files takes %q", params)
	}
	note := spec.Operation("PUT", "/api2/json/nodes/{node}/files")
	body = note.RequestBody.Content["application/json"].Schema
	if len(note.Parameters) != 1 || len(body.Properties) != 3 || !slices.Equal(body.Required, []string{"notes"}) {
		t.Errorf("PUT files takes %+v, body %+v", note.Parameters, body)
	}
	// a call that takes one record of several kinds takes one that holds every kind's values: required only where every kind requires
	// it, with the value that names the kind beside them
	store := spec.Operation("POST", "/api2/json/stores").RequestBody.Content["application/json"].Schema
	if kind := store.Properties["kind"]; len(store.Properties) != 7 || !slices.Equal(store.Required, []string{"content", "store"}) || kind == nil || len(kind.Enum) != 2 || kind.Description != "What kind it is." || store.Properties["shared"].Type != "boolean" || !store.Properties["disk[n]"].Numbered {
		t.Errorf("POST stores takes %+v, required %q", store.Properties, store.Required)
	}

	// a value named net[n] stands for the keys net0, net1 and so on, and is marked so
	if !body.Properties["net[n]"].Numbered || body.Properties["notes"].Numbered {
		t.Errorf("net[n] is numbered %t, notes %t", body.Properties["net[n]"].Numbered, body.Properties["notes"].Numbered)
	}
}

// A description that is neither the tree nor the file it comes in, or that has a method the reader does not know, is refused.
func TestParseRefuses(t *testing.T) {
	t.Parallel()

	for data, want := range map[string]string{
		`{"paths": {}}`: "neither a list of paths nor an apidoc.js",
		`[]`:            "the description has no calls",
		`[{"path": "/x", "info": {"PATCH": {"description": "x"}}}]`: "PATCH /x: a method this reader does not know",
	} {
		if _, _, err := proxmox.Parse([]byte(data), "x", "1"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %v, want %q", data, err, want)
		}
	}
}
