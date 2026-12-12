package sweep_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/katbyte/pandorest/definitions"
	"github.com/katbyte/pandorest/sweep"
)

// A survey calls every read with no fixtures or cases, and sorts what came back: what the model cannot hold, keys not typed yet,
// reads refused, and reads it could not or was told not to call. Nothing it finds fails it.
func TestSurvey(t *testing.T) {
	t.Parallel()

	n := &nas{}
	svc := callService()
	list := definitions.TypeRef{Type: definitions.List, NestedItem: &definitions.TypeRef{Type: definitions.Reference, ReferenceName: "Pool"}}
	svc.Groups[0].Operations = append(svc.Groups[0].Operations, callOp("PoolWrong", "pool.wrong", true, list))
	s := sweep.Sweep{Definitions: svc, Client: &callClient{Caller: n, Pool: poolClient{Caller: n}}}

	got, err := s.Survey(t.Context(), map[string]string{"PoolOdd": "answers one record where it says a list"})
	if err != nil {
		t.Fatal(err)
	}
	reads := map[string]sweep.SurveyRead{}
	for _, r := range got.Reads {
		reads[r.Name] = r
	}
	if len(reads) != 5 || reads["PoolCreate"].Key != "" {
		t.Errorf("surveyed %v, want the five reads", got.Reads)
	}
	if r := reads["PoolQuery"]; !slices.Equal(r.Untyped, []string{"pool.extra at [].extra"}) || len(r.Problems) != 0 {
		t.Errorf("PoolQuery = %+v", r)
	}
	if r := reads["PoolWrong"]; !slices.Equal(r.Problems, []string{"a value of the wrong kind at [0].size"}) {
		t.Errorf("PoolWrong = %+v", r)
	}
	if r := reads["PoolSecrets"]; !strings.HasPrefix(r.Note, "refused: ") {
		t.Errorf("PoolSecrets = %+v", r)
	}
	if r := reads["PoolGetInstance"]; r.Skipped == "" || slices.Contains(n.calls, "pool.get_instance") {
		t.Errorf("PoolGetInstance, which needs an id, = %+v", r)
	}
	if r := reads["PoolOdd"]; r.Skipped != "answers one record where it says a list" {
		t.Errorf("PoolOdd = %+v", r)
	}

	text := got.String()
	for _, want := range []string{
		"nas: 5 reads, 3 called, 1 with problems, 1 with keys not typed yet\n",
		"problem: CALL pool.wrong: a value of the wrong kind at [0].size\n",
		"not typed yet: CALL pool.query: pool.extra at [].extra\n",
		"noted: CALL pool.secrets: refused: ",
		"not called: CALL pool.odd: answers one record where it says a list",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the survey lacks %q:\n%s", want, text)
		}
	}

	if _, err := (sweep.Sweep{}).Survey(t.Context(), nil); err == nil {
		t.Error("a survey with nothing to survey ran")
	}
}
