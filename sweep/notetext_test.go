package sweep

import (
	"path/filepath"
	"testing"

	"github.com/katbyte/pandorest/definitions"
	"github.com/katbyte/pandorest/shapes"
)

// A text answer the document says is text, such as Emby's ping, is noted as no JSON, so it neither fails the notes nor stops them saving.
func TestNoteTextAnswer(t *testing.T) {
	t.Parallel()

	s := Sweep{Notes: &shapes.Notes{}}
	ping := &definitions.Operation{Method: "GET", Path: "/System/Ping", Response: &definitions.Body{ContentType: "text/plain", Type: definitions.TypeRef{Type: definitions.String}}}
	s.note(ping, []byte("Emby Server"))

	if got := s.Notes.Seen()["GET /System/Ping"]; got.Kind() != shapes.NotJSON {
		t.Errorf("the ping was noted as %+v", got)
	}
	if err := s.Notes.Save(filepath.Join(t.TempDir(), "answers.json")); err != nil {
		t.Errorf("a text answer stopped the notes saving: %v", err)
	}
}
