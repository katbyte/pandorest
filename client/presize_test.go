package client

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// bigRow is a record big enough to count a list of.
type bigRow struct {
	Name, Path, Kind, Note, Owner, Group, Mode, Link string
	Tags                                             []string
	Inner                                            []bigRow `json:"inner"`
}

type page struct {
	Total int       `json:"total"`
	Rows  []bigRow  `json:"rows"`
	Names []string  `json:"names"`
	Refs  []*bigRow `json:"refs"`
}

func rows(n int) string {
	var b strings.Builder
	for i := range n {
		if i > 0 {
			b.WriteString(", ")
		}
		// text that looks like the end of a list, a quote after one backslash and after two, and lists and records inside a record
		fmt.Fprintf(&b, `{"Name": "row %d", "Path": "a ] } , \" [ {", "Note": "ends in a backslash \\", "Tags": ["x", "]"], "inner": [{"Name": "in"}, {}]}`, i)
	}

	return b.String()
}

// A list of big records is made the size it will be before it is read, wherever its key's case, and reads as it would have.
func TestPresize(t *testing.T) {
	t.Parallel()

	const n = 1000
	for name, body := range map[string]string{
		"a record's list":    `{"total": 7, "names": ["a", "b"], "ROWS": [` + rows(n) + `], "refs": [{"Name": "r"}]}`,
		"spaced out":         "\n {\t\"rows\" :\r\n [ " + rows(n) + " ] ,\n \"total\" : 7 }\n",
		"after other values": `{"a": {"rows": [1, 2]}, "b": [[1], [2]], "c": "rows", "d": null, "e": -1.5e3, "rows": [` + rows(n) + `]}`,
	} {
		var counted, plain page
		presize([]byte(body), &counted)
		if cap(counted.Rows) != n || len(counted.Rows) != 0 {
			t.Errorf("%s: room for %d rows, want %d", name, cap(counted.Rows), n)
		}
		if counted.Names != nil || counted.Refs != nil {
			t.Errorf("%s: room was made in a list of small things: %v, %v", name, counted.Names, counted.Refs)
		}

		if _, err := ReadWhatFits([]byte(body), &counted); err != nil {
			t.Fatal(name, err)
		}
		if err := json.Unmarshal([]byte(body), &plain); err != nil {
			t.Fatal(name, err)
		}
		if len(counted.Rows) != n || cap(counted.Rows) != n || !reflect.DeepEqual(counted, plain) {
			t.Errorf("%s: read %d rows with room for %d, the same as read plainly: %v", name, len(counted.Rows), cap(counted.Rows), reflect.DeepEqual(counted, plain))
		}
	}

	// an answer that is the list itself
	var list []bigRow
	presize([]byte(" ["+rows(n)+"]"), &list)
	if cap(list) != n {
		t.Errorf("a list at the top: room for %d rows, want %d", cap(list), n)
	}
}

// Room is not made where it would not help: an empty list, no list, a list that has room, or records so empty that the list would dwarf the answer.
func TestPresizeLeavesAlone(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"an empty list":   `{"rows": []}`,
		"no list":         `{"rows": null, "total": 3}`,
		"not a list":      `{"rows": {"Name": "a"}}`,
		"empty records":   `{"rows": [` + strings.Repeat("{},", 5000) + `{}]}`,
		"nothing at all":  ``,
		"not a record":    `"rows"`,
		"a list of lists": `[[1], [2]]`,
	} {
		var got page
		presize([]byte(body), &got)
		if got.Rows != nil {
			t.Errorf("%s: room for %d rows was made", name, cap(got.Rows))
		}
	}

	had := page{Rows: make([]bigRow, 0, 8)}
	presize([]byte(`{"rows": [{}, {}]}`), &had)
	if cap(had.Rows) != 8 {
		t.Errorf("a list with room was remade with room for %d", cap(had.Rows))
	}

	// what cannot hold an answer is not touched
	presize([]byte(`{"rows": [{}]}`), page{})
	presize([]byte(`{"rows": [{}]}`), (*page)(nil))
	presize([]byte(`{"rows": [{}]}`), nil)
}

// An answer cut short or broken anywhere is left for the decoder, which refuses it as it would have.
func TestPresizeBrokenAnswers(t *testing.T) {
	t.Parallel()

	whole := `{"total": 2, "rows": [` + rows(3) + `], "names": ["a"]}`
	broken := make([]string, 0, 10+len(whole))
	broken = append(broken, `{"rows": [}`, `{"rows": [,]}`, `{"rows": [{]}`, `{"rows" [{}]}`, `{"rows": [{}] "total": 1}`, `{"rows": ["\"]}`, `{"rows": [{}}`, `[}`, `{"rows`, `{"rows": [1 2]}`)
	for i := range len(whole) {
		broken = append(broken, whole[:i])
	}

	for _, body := range broken {
		var counted, plain page
		presize([]byte(body), &counted)

		got, want := json.Unmarshal([]byte(body), &counted), json.Unmarshal([]byte(body), &plain)
		if (got == nil) != (want == nil) || got != nil && got.Error() != want.Error() {
			t.Errorf("%q: counted first it reads as %v, plainly as %v", body, got, want)
		}
		if want == nil && !reflect.DeepEqual(counted, plain) {
			t.Errorf("%q: counted first it reads as %+v, plainly as %+v", body, counted, plain)
		}
	}
}
