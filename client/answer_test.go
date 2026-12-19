package client

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

// An answer read by ReadAnswer is the one json.Unmarshal reads, its list made the right size first, and its refusals the same.
func TestReadAnswer(t *testing.T) {
	t.Parallel()

	const n = 500
	body := []byte(`[` + rows(n) + `]`)

	var counted, plain []bigRow
	if err := ReadAnswer(body, &counted); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &plain); err != nil {
		t.Fatal(err)
	}
	if len(counted) != n || cap(counted) != n || !reflect.DeepEqual(counted, plain) {
		t.Errorf("read %d rows with room for %d, the same as read plainly: %v", len(counted), cap(counted), reflect.DeepEqual(counted, plain))
	}

	for _, broken := range []string{``, `[{]`, `{"Name": 1}`, `[{"Name": "a"}`} {
		var a, b []bigRow
		got, want := ReadAnswer([]byte(broken), &a), json.Unmarshal([]byte(broken), &b)
		if got == nil || got.Error() != want.Error() {
			t.Errorf("%q is refused with %v, want %v", broken, got, want)
		}
	}
}

// Member hands over the value under a key at the top of a record, as a piece of the data it was given.
func TestMember(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ data, key, want string }{
		"a list":                  {`{"id": 7, "result": [{"a": 1}, {"a": "]"}], "ok": true}`, "result", `[{"a": 1}, {"a": "]"}]`},
		"a record":                {`{"result": {"a": {"result": 2}}, "id": 7}`, "result", `{"a": {"result": 2}}`},
		"the key deeper is not":   {`{"a": {"result": 1}, "b": [{"result": 2}]}`, "result", ``},
		"the last of two":         {`{"result": 1, "result": 2}`, "result", `2`},
		"text with a quote in it": {`{"result": "a \" } , b\\", "id": 7}`, "result", `"a \" } , b\\"`},
		"a number at the end":     {"{\"id\": 7, \"result\": -1.5e3 \n}", "result", `-1.5e3`},
		"a number in the middle":  {`{"result" : 12 , "id": 7}`, "result", `12`},
		"null":                    {`{"result": null}`, "result", `null`},
		"spaced out":              {" \n{ \"id\" : 7 ,\n \"result\" :\t[ 1 , 2 ] }", "result", `[ 1 , 2 ]`},
		"another case":            {`{"Result": 1}`, "result", ``},
		"not there":               {`{"id": 7}`, "result", ``},
		"an empty record":         {`{}`, "result", ``},
		"not a record":            {`[{"result": 1}]`, "result", ``},
		"nothing":                 {``, "result", ``},
		"text that does not end":  {`{"result": "a`, "result", ``},
		"no colon":                {`{"result" 1}`, "result", ``},
		"cut off after the key":   {`{"id": 7, "result":`, "result", ``},
		"broken after it":         {`{"result": [1], "id`, "result", ``},
	} {
		if got := Member([]byte(tt.data), tt.key); string(got) != tt.want {
			t.Errorf("%s: Member = %q, want %q", name, got, tt.want)
		}
	}

	// a piece of what it was given, not a copy
	frame := []byte(`{"id": 7, "result": [1, 2]}`)
	if got := Member(frame, "result"); len(got) == 0 || &got[0] != &frame[bytes.IndexByte(frame, '[')] {
		t.Errorf("Member copied the value: %q", got)
	}
}

// A call's answer is taken out of its envelope and read, as a connection does it.
func TestMemberThenReadAnswer(t *testing.T) {
	t.Parallel()

	const n = 300
	frame := []byte(`{"id": 7, "type": "result", "success": true, "result": [` + rows(n) + `]}`)

	var envelope struct {
		ID      int  `json:"id"`
		Success bool `json:"success"`
	}
	if err := json.Unmarshal(frame, &envelope); err != nil || envelope.ID != 7 || !envelope.Success {
		t.Fatalf("the envelope read as %+v, %v", envelope, err)
	}

	var got []bigRow
	if err := ReadAnswer(Member(frame, "result"), &got); err != nil || len(got) != n || cap(got) != n || got[n-1].Name != "row 299" {
		t.Errorf("read %d rows with room for %d, %v", len(got), cap(got), err)
	}
}
