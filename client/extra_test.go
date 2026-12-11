package client_test

import (
	"encoding/json"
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
