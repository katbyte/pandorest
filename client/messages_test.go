package client_test

import (
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/katbyte/pandorest/client"
)

// What a server said went wrong is read from the members named, in order and once each, from a list or a record of them by name, from
// each record of a list (the *arr's failed checks), or from short plain text; a page and an empty body say nothing.
func TestMessagesIn(t *testing.T) {
	t.Parallel()

	read := client.MessagesIn("error", "message", "errors")
	for body, want := range map[string][]string{
		`{"error": "Not found", "message": "Not found"}`:                      {"Not found"},
		`{"message": " bad ", "details": "ignored"}`:                          {"bad"},
		`{"errors": {"name": ["is required", "is too short"], "age": "low"}}`: {"age: low", "name: is required", "name: is too short"},
		`{"error": ["one", "two"]}`:                                           {"one", "two"},
		`"Unauthorized"`:                                                      {"Unauthorized"},
		"Forbidden\n":                                                         {"Forbidden"},
		"<html><body>Bad Gateway</body></html>":                               nil,
		`[{"propertyName": "Path", "message": "Path does not exist"}, {"message": "Path does not exist"}, {"error": "Too long"}]`: {"Path does not exist", "Too long"},
		`["one", "two"]`:          {"one", "two"},
		`[{"propertyName": "x"}]`: nil,
		`[]`:                      nil,
		`{"other": "x"}`:          nil,
		"  ":                      nil,
	} {
		if got := read([]byte(body)); !slices.Equal(got, want) {
			t.Errorf("%q = %q, want %q", body, got, want)
		}
	}
}

// failure is an error body as a server writes one.
type failure struct {
	Field string `json:"field"`
}

// An answer with an undocumented status reads as the caller's own type, and Record hands back a call's record or its error.
func TestErrorBodyAndRecord(t *testing.T) {
	t.Parallel()

	c, _ := serve(t, arr, client.APIKey("secret"), answer(http.StatusBadRequest, `{"field": "name"}`))
	_, err := execute(t, c, get("/items"))
	if got, ok := client.ErrorBody[failure](err); !ok || got.Field != "name" {
		t.Errorf("ErrorBody = %+v, %v", got, ok)
	}
	if _, ok := client.ErrorBody[[]int](err); ok {
		t.Error("ErrorBody read a record as a list")
	}
	if _, ok := client.ErrorBody[failure](errors.New("no answer")); ok {
		t.Error("ErrorBody read an error with no answer")
	}

	if got, err := client.Record(recorded{name: "a"}, nil); err != nil || got != "a" {
		t.Errorf("Record = %q, %v", got, err)
	}
	failed := errors.New("refused")
	if _, err := client.Record(recorded{name: "a"}, failed); !errors.Is(err, failed) {
		t.Errorf("Record of a failed call = %v", err)
	}
}

// recorded is a response whose answer is one record, as a generated one is.
type recorded struct{ name string }

func (r recorded) Record() (string, error) { return r.name, nil }
