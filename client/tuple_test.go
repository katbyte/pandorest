package client

import (
	"encoding/json"
	"testing"
)

func TestTuple(t *testing.T) {
	t.Parallel()

	var network string
	var id Union
	if err := UnmarshalTuple([]byte(`["chirpstack", 744]`), &network, &id); err != nil || network != "chirpstack" || string(id.Raw) != "744" {
		t.Fatalf("UnmarshalTuple = %q, %s, %v", network, id.Raw, err)
	}
	if n, err := UnionAs[int](id, ""); err != nil || n != 744 {
		t.Errorf("UnionAs[int] = %d, %v", n, err)
	}
	if _, err := UnionAs[string](id, ""); err == nil {
		t.Error("a number was handed over as text")
	}
	if _, err := UnionAs[struct{ Type string }](id, "type", "x"); err == nil || err.Error() != "the value is a number, not a record" {
		t.Errorf("UnionAs a record = %v", err)
	}

	out, err := MarshalTuple(network, id)
	if err != nil || string(out) != `["chirpstack",744]` {
		t.Errorf("MarshalTuple = %s, %v", out, err)
	}

	var short string
	if err := UnmarshalTuple([]byte(`["tts"]`), &network, &short); err != nil || network != "tts" || short != "" {
		t.Errorf("a short list = %q, %q, %v", network, short, err)
	}
	if err := UnmarshalTuple([]byte(`["a", 1, 2]`), &network, &id); err == nil {
		t.Error("a long list was read")
	}
	if err := UnmarshalTuple([]byte(`[1, 2]`), &network, &id); err == nil || err.Error() != "item 1: json: cannot unmarshal number into Go value of type string" {
		t.Errorf("an item of the wrong kind = %v", err)
	}

	var raw json.RawMessage
	if err := UnmarshalTuple([]byte(`{}`), &raw); err == nil {
		t.Error("a record was read as a list")
	}
}
