package client_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/katbyte/pandorest/client"
)

// A number a server may write as text reads both ways and is written as a number; a null leaves it be, and anything else is refused.
func TestNumbersAsText(t *testing.T) {
	t.Parallel()

	var got struct {
		A, B, C client.Integer
		Kept    client.Integer
		Set     *client.Integer
		X, Y, Z client.Decimal
	}
	got.Kept = 9
	if err := json.Unmarshal([]byte(`{"A": 3, "B": "4", "C": "-5", "Kept": null, "Set": "0", "X": 0.41, "Y": "0.5", "Z": "2"}`), &got); err != nil {
		t.Fatal(err)
	}
	if got.A != 3 || got.B != 4 || got.C != -5 || got.Kept != 9 || got.Set == nil || *got.Set != 0 || got.X != 0.41 || got.Y != 0.5 || got.Z != 2 {
		t.Errorf("read %+v", got)
	}

	out, err := json.Marshal(struct {
		N client.Integer
		D client.Decimal
		U *client.Integer `json:",omitempty"`
	}{N: 7, D: 1.5})
	if err != nil || string(out) != `{"N":7,"D":1.5}` {
		t.Errorf("wrote %s, %v", out, err)
	}

	for _, odd := range []string{`"three"`, `1.5`, `true`, `""`, `{}`} {
		var w client.Integer
		if err := json.Unmarshal([]byte(odd), &w); err == nil || !strings.Contains(err.Error(), odd+" is not a whole number") {
			t.Errorf("%s read as the whole number %d, %v", odd, w, err)
		}
	}
	for _, odd := range []string{`"half"`, `true`, `""`, `[]`} {
		var d client.Decimal
		if err := json.Unmarshal([]byte(odd), &d); err == nil || !strings.Contains(err.Error(), odd+" is not a number") {
			t.Errorf("%s read as the number %v, %v", odd, d, err)
		}
	}
}
