package sweep

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/katbyte/pandorest/client"
)

// A field that may be null is judged by what it holds: a record inside one is walked as any other, and a null is nothing lost.
func TestNullableField(t *testing.T) {
	t.Parallel()

	type area struct {
		Name string `json:"name"`
	}
	type entity struct {
		Area   client.Nullable[area]   `json:"area,omitzero"`
		Icon   client.Nullable[string] `json:"icon,omitzero"`
		Labels client.Nullable[[]area] `json:"labels,omitzero"`
	}

	const answer = `{"area": {"name": "kitchen", "floor": 2}, "icon": null, "labels": [{"name": "a", "colour": "red"}]}`
	var sent any
	var model entity
	if err := json.Unmarshal([]byte(answer), &sent); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(answer), &model); err != nil {
		t.Fatal(err)
	}

	if got := dropped(sent, reflect.ValueOf(model), "the answer"); len(got) != 0 {
		t.Errorf("dropped = %v, want nothing", got)
	}
	seen := map[string]string{}
	undeclared(reflect.TypeFor[entity](), sent, "", seen)
	if got, want := slices.Sorted(maps.Keys(seen)), []string{"area.colour", "area.floor"}; !slices.Equal(got, want) {
		t.Errorf("undeclared = %v, want %v", got, want)
	}

	// a list held short of what was sent is still caught through the field
	model.Labels = client.NullableOf([]area{})
	if got := dropped(sent, reflect.ValueOf(model), "the answer"); len(got) != 1 {
		t.Errorf("dropped = %v, want the short list", got)
	}
}
