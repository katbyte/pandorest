package client

import (
	"encoding/json"
	"testing"
)

// A Nullable is left out, null or a value, on the way out and on the way back.
func TestNullable(t *testing.T) {
	t.Parallel()

	type record struct {
		Area   Nullable[string]   `json:"area_id,omitzero"`
		Name   Nullable[string]   `json:"name,omitzero"`
		Icon   Nullable[string]   `json:"icon,omitzero"`
		Labels Nullable[[]string] `json:"labels,omitzero"`
		Always Nullable[int]      `json:"always"`
	}

	sent, err := json.Marshal(record{Area: Null[string](), Name: NullableOf(""), Labels: NullableOf([]string{})})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"area_id":null,"name":"","labels":[],"always":null}`; string(sent) != want {
		t.Errorf("sent %s, want %s", sent, want)
	}

	var got record
	if err := json.Unmarshal([]byte(`{"area_id": null, "name": "", "always": 7}`), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Area.IsNull() || got.Area.IsZero() {
		t.Errorf("a null read as %+v", got.Area)
	}
	if got.Always.Value() != 7 || got.Area.Value() != "" {
		t.Errorf("Value = %d and %q, want 7 and nothing", got.Always.Value(), got.Area.Value())
	}
	if v, ok := got.Name.Get(); !ok || v != "" || got.Name.IsNull() {
		t.Errorf("an empty value read as %+v", got.Name)
	}

	if !NullIfZero("").IsNull() || !NullIfZero(0).IsNull() || NullIfZero("x").Value() != "x" || NullIfZero(3).IsNull() {
		t.Error("NullIfZero does not send a zero as null and a value as itself")
	}
	if v, ok := got.Always.Get(); !ok || v != 7 {
		t.Errorf("a number read as %+v", got.Always)
	}
	if _, ok := got.Icon.Get(); ok || !got.Icon.IsZero() || got.Icon.IsNull() {
		t.Errorf("a field left out read as %+v", got.Icon)
	}

	if err := json.Unmarshal([]byte(`{"always": "seven"}`), &got); err == nil {
		t.Error("a value of the wrong type was read")
	}
}
