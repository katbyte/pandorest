package client_test

import (
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/katbyte/pandorest/client"
)

type panel struct {
	Title  string         `json:"title"`
	Config string         `json:"config"`
	Size   int            `json:"size"`
	Tags   []string       `json:"tags"`
	Extra  map[string]int `json:"extra"`
	When   time.Time      `json:"when"`
	Inner  *panel         `json:"inner,omitempty"`
}

const surprising = `{"title": "Map", "config": {"a": 1}, "size": 1.5, "tags": ["a", 2, "c"], "extra": {"x": 1, "y": "two"}, "when": "yesterday",
	"inner": {"title": 5, "size": 3}, "unknown": {"z": 1}}`

// An answer with values of the wrong kind in it is read without them, each place named, and the rest kept.
func TestReadWhatFits(t *testing.T) {
	t.Parallel()

	var got panel
	misfits, err := client.ReadWhatFits([]byte(surprising), &got)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"config", "extra.y", "inner.title", "size", "tags[1]", "when"}; !slices.Equal(misfits, want) {
		t.Errorf("misfits = %q, want %q", misfits, want)
	}
	want := panel{Title: "Map", Tags: []string{"a", "", "c"}, Extra: map[string]int{"x": 1}, Inner: &panel{Size: 3}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %+v, want %+v", got, want)
	}

	if misfits, err := client.ReadWhatFits([]byte(`{"title": "Map"}`), &got); err != nil || misfits != nil || got.Title != "Map" {
		t.Errorf("an answer that fits = %q, %v", misfits, err)
	}
	if _, err := client.ReadWhatFits([]byte(`[1]`), &got); err == nil {
		t.Error("a list read as a record")
	}
	if _, err := client.ReadWhatFits([]byte(`{"title": `), &got); err == nil {
		t.Error("an answer cut off was read")
	}
}

// With WithMisfits a client reads such an answer and says where; without it the answer is an error.
func TestWithMisfits(t *testing.T) {
	t.Parallel()

	var heard []string
	report := client.WithMisfits(func(where string, places []string) { heard = append(append(heard, where), places...) })
	c, _ := serve(t, client.Service{}, client.APIKey("k"), answer(http.StatusOK, surprising), report)
	resp, err := execute(t, c, get("/panels"))
	if err != nil {
		t.Fatal(err)
	}
	var got panel
	if err := resp.Unmarshal(&got); err != nil || got.Title != "Map" {
		t.Fatalf("Unmarshal = %+v, %v", got, err)
	}
	if want := []string{"GET /panels", "config", "extra.y", "inner.title", "size", "tags[1]", "when"}; !slices.Equal(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}

	strict, _ := serve(t, client.Service{}, client.APIKey("k"), answer(http.StatusOK, surprising))
	if resp, err = execute(t, strict, get("/panels")); err != nil {
		t.Fatal(err)
	}
	if err := resp.Unmarshal(&got); err == nil {
		t.Error("without WithMisfits a surprising answer was read")
	}
}
