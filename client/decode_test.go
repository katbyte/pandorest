package client_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/katbyte/pandorest/client"
)

// A raw answer decodes into a local type; nothing, and a key the strict form
// has no field for, are errors that say so.
func TestDecode(t *testing.T) {
	t.Parallel()

	type job struct {
		ID    string `json:"id"`
		State string `json:"state"`
	}
	raw := json.RawMessage(`{"id": "j1", "state": "done", "extra": true}`)
	j, err := client.Decode[job](raw)
	if err != nil || j.ID != "j1" || j.State != "done" {
		t.Errorf("Decode = %+v, %v", j, err)
	}
	if _, err := client.DecodeStrict[job](raw); err == nil || !strings.Contains(err.Error(), `"extra"`) {
		t.Errorf("DecodeStrict of a key the type lacks = %v", err)
	}
	if j, err := client.DecodeStrict[job](json.RawMessage(`{"id": "j2"}`)); err != nil || j.ID != "j2" {
		t.Errorf("DecodeStrict = %+v, %v", j, err)
	}
	if _, err := client.Decode[job](nil); err == nil || err.Error() != "no answer to decode" {
		t.Errorf("Decode of nothing = %v", err)
	}
	if _, err := client.Decode[job](json.RawMessage(`[1]`)); err == nil || !strings.Contains(err.Error(), "client_test.job") {
		t.Errorf("Decode of the wrong shape = %v", err)
	}
	if list, err := client.Decode[[]job](json.RawMessage(`[{"id": "a"}]`)); err != nil || len(list) != 1 {
		t.Errorf("Decode of a list = %v, %v", list, err)
	}
}

// A queued command's body reads back as its own type, passing over what the server adds; a command of another name is an error.
func TestCommandAs(t *testing.T) {
	t.Parallel()

	type refresh struct {
		MovieIDs []int  `json:"movieIds"`
		Name     string `json:"name"`
	}
	body := map[string]any{"movieIds": []any{float64(4), float64(7)}, "name": "RefreshMovie", "sendUpdatesToClient": true, "isExclusive": false}
	got, err := client.CommandAs[refresh]("RefreshMovie", "RefreshMovie", body)
	if err != nil || len(got.MovieIDs) != 2 || got.MovieIDs[1] != 7 || got.Name != "RefreshMovie" {
		t.Errorf("CommandAs = %+v, %v", got, err)
	}
	if _, err := client.CommandAs[refresh]("RssSync", "RefreshMovie", body); err == nil || err.Error() != `the command is "RssSync", not "RefreshMovie"` {
		t.Errorf("another command = %v", err)
	}
	if _, err := client.CommandAs[refresh]("RefreshMovie", "RefreshMovie", map[string]any{"movieIds": "all"}); err == nil {
		t.Error("a body of the wrong kind read")
	}
}
