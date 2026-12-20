package client

import (
	"reflect"
	"strings"
	"testing"
)

type mapInner struct {
	Theme string `json:"theme,omitempty"`
}

type mapRecord struct {
	mapInner

	ID      int      `json:"id,omitempty"`
	Port    int      `json:"port"`
	Enabled bool     `json:"enabled,omitempty"`
	Hosts   []string `json:"hosts,omitzero"`
	Plain   string
	Skipped string `json:"-"`
	hidden  string
}

// A record goes to a map by its JSON names and back whole, and a name it does not have or a value of the wrong kind is refused with the names
// it has.
func TestMaps(t *testing.T) {
	t.Parallel()

	record := mapRecord{Theme: "dark", ID: 3, Port: 8080, Hosts: []string{"a"}, Plain: "p", Skipped: "s", hidden: "h"}
	values, err := ToMap(record)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"theme": "dark", "id": float64(3), "port": float64(8080), "hosts": []any{"a"}, "Plain": "p"}; !reflect.DeepEqual(values, want) {
		t.Errorf("ToMap = %v, want %v", values, want)
	}

	values["port"] = 9090
	back, err := FromMap[mapRecord](values)
	if err != nil {
		t.Fatal(err)
	}
	if want := (mapRecord{Theme: "dark", ID: 3, Port: 9090, Hosts: []string{"a"}, Plain: "p"}); !reflect.DeepEqual(back, want) {
		t.Errorf("FromMap = %+v, want %+v", back, want)
	}

	const names = "(it has: Plain, enabled, hosts, id, port, theme)"
	if _, err := FromMap[mapRecord](map[string]any{"portt": 1}); err == nil || !strings.Contains(err.Error(), `unknown field "portt"`) || !strings.HasSuffix(err.Error(), names) {
		t.Errorf("a name the record does not have = %v", err)
	}
	if _, err := FromMap[*mapRecord](map[string]any{"port": "high"}); err == nil || !strings.HasSuffix(err.Error(), names) {
		t.Errorf("a value of the wrong kind = %v", err)
	}
	if _, err := ToMap([]int{1}); err == nil || !strings.Contains(err.Error(), "[]int is not a record") {
		t.Errorf("ToMap of a list = %v", err)
	}
	if got := Names[[]int](); got != nil {
		t.Errorf("Names of a list = %v", got)
	}
}
