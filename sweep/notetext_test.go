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
	s.note(ping, "text/plain", []byte("Emby Server"))

	if got := s.Notes.Seen()["GET /System/Ping"]; got.Kind() != shapes.NotJSON {
		t.Errorf("the ping was noted as %+v", got)
	}
	if err := s.Notes.Save(filepath.Join(t.TempDir(), "answers.json")); err != nil {
		t.Errorf("a text answer stopped the notes saving: %v", err)
	}
}

// A download the document does not say is one (Proxmox Backup Server's, of a backup's file) is noted as no JSON, whatever is in the file:
// one that reads as JSON would teach the notes a shape that is the file's and not the server's. JSON sent as text, or as nothing named,
// is still noted for its shape.
func TestNoteDownload(t *testing.T) {
	t.Parallel()

	s := Sweep{Notes: &shapes.Notes{}}
	place := func(path string) *definitions.Operation {
		return &definitions.Operation{Method: "GET", Path: path, Response: &definitions.Body{ContentType: "application/json", Type: definitions.TypeRef{Type: definitions.Any}}}
	}
	s.note(place("/download"), "application/octet-stream", []byte(`{"files": 3}`))
	s.note(place("/picture"), "image/png", []byte("\x89PNG"))
	s.note(place("/status"), "application/json; charset=utf-8", []byte(`{"up": true}`))
	s.note(place("/loose"), "text/plain", []byte(`{"up": true}`))
	s.note(place("/unsaid"), "", []byte(`[1]`))

	seen := s.Notes.Seen()
	for path, want := range map[string]string{"/download": shapes.NotJSON, "/picture": shapes.NotJSON, "/status": shapes.Object, "/loose": shapes.Object, "/unsaid": shapes.Array} {
		if got := seen["GET "+path]; got.Kind() != want {
			t.Errorf("%s was noted as %+v, want %s", path, got, want)
		}
	}
	if err := s.Notes.Save(filepath.Join(t.TempDir(), "answers.json")); err != nil {
		t.Errorf("a download stopped the notes saving: %v", err)
	}
}
