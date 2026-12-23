package client_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/katbyte/pandorest/client"
)

// A flag reads a yes or no as true or false, 1 or 0, or either in quotes, by value or by pointer, writes true or false, leaves a
// null alone, and refuses anything else by what it was.
func TestFlag(t *testing.T) {
	t.Parallel()

	type record struct {
		A, B, C, D, E, F client.Flag
		Kept             client.Flag
		Set, Unset       *client.Flag
	}
	got := record{Kept: true}
	if err := json.Unmarshal([]byte(`{"A": 1, "B": 0, "C": true, "D": "1", "E": "0", "F": "true", "Kept": null, "Set": 0, "Unset": null}`), &got); err != nil {
		t.Fatal(err)
	}
	if !got.A || got.B || !got.C || !got.D || got.E || !got.F || !got.Kept || got.Set == nil || *got.Set || got.Unset != nil {
		t.Errorf("read %+v", got)
	}

	out, err := json.Marshal(struct {
		On, Off client.Flag
		Set     *client.Flag `json:",omitempty"`
		Unset   *client.Flag `json:",omitempty"`
	}{On: true, Set: new(client.Flag)})
	if err != nil || string(out) != `{"On":true,"Off":false,"Set":false}` {
		t.Errorf("wrote %s, %v", out, err)
	}

	if client.OneOrZero(true) != "1" || client.OneOrZero(false) != "0" {
		t.Errorf("as a server takes one = %s, %s", client.OneOrZero(true), client.OneOrZero(false))
	}

	for _, odd := range []string{`2`, `"yes"`, `{}`, `[1]`, `""`} {
		var f client.Flag
		if err := json.Unmarshal([]byte(odd), &f); err == nil || !strings.Contains(err.Error(), "a yes or no is true, false, 1 or 0, and "+odd+" is none of them") {
			t.Errorf("%s read as %t, %v", odd, f, err)
		}
	}
}
