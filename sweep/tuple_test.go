package sweep

import (
	"maps"
	"reflect"
	"testing"

	"github.com/katbyte/pandorest/client"
)

// pair is a list of set length read into a record, written as the generator writes one.
type pair struct {
	Name string
	On   bool
}

func (m pair) MarshalJSON() ([]byte, error) { return client.MarshalTuple(m.Name, m.On) }

func (m *pair) UnmarshalJSON(data []byte) error { return client.UnmarshalTuple(data, &m.Name, &m.On) }

type pairs struct {
	Items []pair `json:"items"`
	Ready bool   `json:"ready"`
}

// A list read into a record has no places an answer's keys fill, so its fields are not counted as places never seen.
func TestTupleHasNoPlaces(t *testing.T) {
	t.Parallel()

	c := &coverage{places: map[string]placeKind{}, enums: map[string]string{}}
	c.walkType(reflect.TypeFor[pairs](), map[reflect.Type]bool{})
	if want := map[string]placeKind{"pairs.Ready": boolPlace}; !maps.Equal(c.places, want) {
		t.Errorf("places = %v, want %v", c.places, want)
	}
}
