package client_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/katbyte/pandorest/client"
)

// trigger is a record that keeps keys beyond its fields, written as the generator writes one.
type trigger struct {
	DeviceID string `json:"device_id"`
	Alias    string `json:"alias,omitempty"`

	// Extra holds the keys beyond the fields above.
	Extra map[string]any `json:"-" pandorest:"extra"`
}

func (m trigger) MarshalJSON() ([]byte, error) {
	type plain trigger

	return client.MarshalExtra(plain(m), m.Extra)
}

func (m *trigger) UnmarshalJSON(data []byte) (err error) {
	type plain trigger
	m.Extra, err = client.UnmarshalExtra(data, (*plain)(m))

	return err
}

// A record's keys beyond its fields are read into Extra and written back as they came, numbers included; a key a field has is the
// field's, however it is cased.
func TestExtraKeys(t *testing.T) {
	t.Parallel()

	const sent = `{"device_id": "d1", "Alias": "hall", "type": "turned_on", "subtype": null, "count": 12345678901234567890, "nested": {"a": [1, "b"]}}`
	var got trigger
	if err := json.Unmarshal([]byte(sent), &got); err != nil {
		t.Fatal(err)
	}
	if got.DeviceID != "d1" || got.Alias != "hall" || len(got.Extra) != 4 || got.Extra["type"] != "turned_on" || got.Extra["count"] != json.Number("12345678901234567890") {
		t.Errorf("read %+v", got)
	}

	back, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"alias":"hall","count":12345678901234567890,"device_id":"d1","nested":{"a":[1,"b"]},"subtype":null,"type":"turned_on"}`; string(back) != want {
		t.Errorf("written back as %s, want %s", back, want)
	}

	// a field's key in Extra is the field's; with nothing in Extra the record is written as plainly as one without it
	for record, want := range map[*trigger]string{
		{DeviceID: "d2", Extra: map[string]any{"device_id": "other", "alias": "x", "type": "on"}}: `{"device_id":"d2","type":"on"}`,
		{DeviceID: "d3"}: `{"device_id":"d3"}`,
	} {
		data, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want {
			t.Errorf("%+v is written as %s, want %s", *record, data, want)
		}
	}

	var none trigger
	if err := json.Unmarshal([]byte(`{"device_id": "d4"}`), &none); err != nil || none.Extra != nil {
		t.Errorf("a record of its fields alone read as %+v, %v", none, err)
	}
	if err := json.Unmarshal([]byte(`{"device_id": 4}`), &none); err == nil {
		t.Error("a field of the wrong type was read")
	}
	if _, err := json.Marshal(trigger{Extra: map[string]any{"bad": func() {}}}); err == nil {
		t.Error("an extra key that is not JSON was written")
	}
}

// guest is a record as one is generated with fields of numbered keys: a plain field whose name begins one's, one whose own key ends in
// a number, and two numbered names where one begins the other.
type guest struct {
	Name  string         `json:"name,omitempty"`
	Numa  bool           `json:"numa,omitempty"`
	Rng0  string         `json:"rng0,omitempty"`
	NetN  map[int]string `json:"-"`
	NumaN map[int]string `json:"-"`
	RngN  map[int]int    `json:"-"`
	NetxN map[int]string `json:"-"`
}

// numbered names the guest's fields of numbered keys, as its generated methods would.
func (g *guest) numbered() []client.NumberedKeys {
	return []client.NumberedKeys{client.Numbered("net", &g.NetN), client.Numbered("numa", &g.NumaN), client.Numbered("rng", &g.RngN), client.Numbered("netx", &g.NetxN)}
}

// A field of numbered keys reads each key that is its name and a number, with gaps, and writes them back; a key a field of its own
// has stays that field's, a longer name keeps its keys from a shorter one, and a key that is neither is left for the extra keys.
func TestNumberedKeys(t *testing.T) {
	t.Parallel()

	var got guest
	if err := client.UnmarshalNumbered([]byte(`{"name": "web", "numa": true, "numa0": "cpus=0", "net0": "virtio", "net2": "e1000", "netx1": "x", "rng0": "own", "rng1": 7, "net": "no number", "net01": "not a number as written", "netz": "no"}`), &got, got.numbered()...); err != nil {
		t.Fatal(err)
	}
	want := guest{Name: "web", Numa: true, Rng0: "own", NetN: map[int]string{0: "virtio", 2: "e1000"}, NumaN: map[int]string{0: "cpus=0"}, RngN: map[int]int{1: 7}, NetxN: map[int]string{1: "x"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %+v, want %+v", got, want)
	}

	out, err := client.MarshalNumbered(got, got.numbered()...)
	if err != nil || string(out) != `{"name":"web","net0":"virtio","net2":"e1000","netx1":"x","numa":true,"numa0":"cpus=0","rng0":"own","rng1":7}` {
		t.Errorf("wrote %s, %v", out, err)
	}
	bare := guest{Name: "bare"}
	if out, err := client.MarshalNumbered(bare, bare.numbered()...); err != nil || string(out) != `{"name":"bare"}` {
		t.Errorf("a record with no numbered keys wrote %s, %v", out, err)
	}

	// what is neither a field nor a numbered key is an extra key, and the three are written together
	extra, err := client.UnmarshalExtra([]byte(`{"name": "web", "net1": "virtio", "other": 3}`), &got, got.numbered()...)
	if err != nil || len(extra) != 1 || extra["other"] != json.Number("3") || got.NetN[1] != "virtio" {
		t.Errorf("extra = %v, %v; net %v", extra, err, got.NetN)
	}
	one := guest{NetN: map[int]string{1: "virtio"}}
	if out, err := client.MarshalExtra(one, map[string]any{"other": 3, "net1": "lost to the field"}, one.numbered()...); err != nil || string(out) != `{"net1":"virtio","other":3}` {
		t.Errorf("wrote %s, %v", out, err)
	}

	if err := client.UnmarshalNumbered([]byte(`{"rng2": "text"}`), &got, got.numbered()...); err == nil || !strings.Contains(err.Error(), "the key rng2") {
		t.Errorf("a numbered key of the wrong kind = %v", err)
	}
	below := guest{NetN: map[int]string{-1: "x"}}
	if _, err := client.MarshalNumbered(below, below.numbered()...); err == nil || !strings.Contains(err.Error(), "net-1: a numbered key takes 0 or more") {
		t.Errorf("a key below 0 = %v", err)
	}
}
