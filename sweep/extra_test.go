package sweep

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/katbyte/pandorest/client"
)

// trigger is a record that keeps keys beyond its fields, written as the generator writes one.
type trigger struct {
	DeviceID string   `json:"device_id"`
	Options  *options `json:"options,omitempty"`

	// Extra holds the keys beyond the fields above.
	Extra map[string]any `json:"-" pandorest:"extra"`
}

type options struct {
	Name string `json:"name"`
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

// A record that keeps keys beyond its fields is judged as any record, although it reads itself: its keys of its own are neither
// dropped nor undeclared, and a record inside it is still walked.
func TestExtraKeys(t *testing.T) {
	t.Parallel()

	const answer = `{"device_id": "d1", "type": "turned_on", "options": {"name": "hall", "colour": "red"}}`
	var sent any
	var model trigger
	if err := json.Unmarshal([]byte(answer), &sent); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(answer), &model); err != nil {
		t.Fatal(err)
	}

	if heldWhole(reflect.TypeFor[trigger]()) {
		t.Error("a record that keeps extra keys is held whole, so nothing inside it is judged")
	}
	if got := dropped(sent, reflect.ValueOf(model), "the answer"); len(got) != 0 {
		t.Errorf("dropped = %v, want nothing", got)
	}
	seen := map[string]string{}
	undeclared(reflect.TypeFor[trigger](), sent, "", seen)
	if got, want := slices.Sorted(maps.Keys(seen)), []string{"options.colour"}; !slices.Equal(got, want) {
		t.Errorf("undeclared = %v, want %v", got, want)
	}

	// an answer of keys of its own alone is kept only where Extra holds them
	only := map[string]any{"type": "turned_on"}
	if got := dropped(only, reflect.ValueOf(trigger{Extra: map[string]any{"type": "turned_on"}}), "the answer"); len(got) != 0 {
		t.Errorf("dropped = %v, want nothing", got)
	}
	if got := dropped(only, reflect.ValueOf(trigger{}), "the answer"); len(got) != 1 {
		t.Errorf("dropped = %v, want the key Extra did not keep", got)
	}
}

// Where an undeclared key sits is written with [] for a list's item and {} for a keyed record's entry, so one key met under many
// entities is one place and no entity's name is in it.
func TestUndeclaredPlaces(t *testing.T) {
	t.Parallel()

	var sent any
	if err := json.Unmarshal([]byte(`{"binary_sensor.kitchen": [{"device_id": "d1", "colour": "red"}], "light.hall": [{"device_id": "d2", "colour": "blue"}]}`), &sent); err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	undeclared(reflect.TypeFor[map[string][]options](), sent, "", seen)
	if want := map[string]string{"options.colour": "{}[].colour", "options.device_id": "{}[].device_id"}; !maps.Equal(seen, want) {
		t.Errorf("seen = %v, want %v", seen, want)
	}
}
