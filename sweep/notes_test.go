package sweep_test

import (
	"testing"

	"github.com/katbyte/pandorest/definitions"
	"github.com/katbyte/pandorest/shapes"
	"github.com/katbyte/pandorest/sweep"
)

// A sweep given notes records the shape of every answer it hears, by verb and path or by method, whether or not the model reads it; a refusal
// is no answer and is not noted.
func TestSweepNotesWhatItHears(t *testing.T) {
	t.Parallel()

	s, _ := newSweep(t, served)
	s.Notes = &shapes.Notes{}
	s.Operation(t.Context(), operation(t, s, "GetItems"))
	if items := s.Notes.Seen()["GET /items"]; items == nil || items.Fields["Items"].Items.Fields["Name"].Kind() != shapes.String || items.Fields["Total"].Kind() != shapes.Integer {
		t.Errorf("GET /items was noted as %+v", items)
	}

	n := &nas{}
	calls := sweep.Sweep{
		Definitions: callService(),
		Client:      &callClient{Caller: n, Pool: poolClient{Caller: n}},
		Fixtures:    sweep.Fixtures{Options: map[string]string{"id": "1"}},
		Cases:       map[string]sweep.Case{"PoolSecrets": {Refused: "EACCES", Why: "the read-only user may not"}, "PoolOdd": {Decode: true, Why: "answers one record"}},
		Notes:       &shapes.Notes{},
	}
	ops := map[string]*definitions.Operation{}
	for _, op := range calls.Definitions.Operations() {
		ops[op.Name] = op
	}
	for _, name := range []string{"PoolQuery", "PoolOdd", "PoolSecrets"} {
		calls.Operation(t.Context(), ops[name])
	}

	seen := calls.Notes.Seen()
	if seen["pool.query"].Kind() != shapes.Array || seen["pool.odd"].Kind() != shapes.Object {
		t.Errorf("the calls were noted as %v", seen)
	}
	if _, refused := seen["pool.secrets"]; refused {
		t.Error("a refusal was noted as an answer")
	}
}
