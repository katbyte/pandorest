package client

import (
	"encoding/json"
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

// A record goes to a map by its JSON names and back whole; a name it does not have is refused with the names it has, and a value of the
// wrong kind with what the name takes.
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

	if back, err := FromMap[mapRecord](map[string]any{"PORT": 1}); err != nil || back.Port != 1 {
		t.Errorf("a name in other case = %+v, %v", back, err)
	}
	for values, want := range map[string]string{
		`{"portt": 1}`:        `no "portt" (it has: Plain, enabled, hosts, id, port, theme)`,
		`{"port": "high"}`:    "port takes a whole number, not text",
		`{"port": 1.5}`:       "port takes a whole number, not 1.5",
		`{"enabled": "yes"}`:  "enabled takes true or false, not text",
		`{"hosts": {"a": 1}}`: "hosts takes a list, not a record",
	} {
		var m map[string]any
		if err := json.Unmarshal([]byte(values), &m); err != nil {
			t.Fatal(err)
		}
		if _, err := FromMap[*mapRecord](m); err == nil || err.Error() != want {
			t.Errorf("FromMap(%s) = %v, want %s", values, err, want)
		}
	}

	if empty, err := ToMap((*mapRecord)(nil)); err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("ToMap of a nil record = %#v, %v, want an empty map", empty, err)
	}

	if got := PlainNames[mapRecord](); !reflect.DeepEqual(got, []string{"Plain", "enabled", "id", "port", "theme"}) {
		t.Errorf("PlainNames = %v", got)
	}
	values, err = ToMap(mapRecord{Port: 80, Hosts: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"Plain": "", "enabled": false, "hosts": []any{"a"}, "id": float64(0), "port": float64(80), "theme": ""}; !reflect.DeepEqual(Whole[mapRecord](values), want) {
		t.Errorf("Whole = %v, want %v", values, want)
	}
	if _, err := ToMap([]int{1}); err == nil || !strings.Contains(err.Error(), "[]int is not a record") {
		t.Errorf("ToMap of a list = %v", err)
	}
	if got := Names[[]int](); got != nil {
		t.Errorf("Names of a list = %v", got)
	}
}
