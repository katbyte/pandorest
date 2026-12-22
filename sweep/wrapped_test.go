package sweep_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/katbyte/pandorest/client"
	"github.com/katbyte/pandorest/definitions"
	"github.com/katbyte/pandorest/sweep"
)

// wrapped is a client in the shape of a generated one whose base client reads every answer from inside a member, as Technitium's does.
type wrapped struct{ Client *client.Client }

func (w wrapped) GetItems(ctx context.Context, o options) (result[page], error) {
	return get[page](ctx, w.Client, "/items", o)
}

func (w wrapped) GetNone(ctx context.Context) (result[page], error) {
	return get[page](ctx, w.Client, "/none", nil)
}

// A survey judges what sits inside the member a server wraps its answers in, as the client reads it, so the wrapper's own fields are
// neither dropped nor untyped; an answer left bare is read whole when the service says some are.
func TestWrappedAnswers(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/none" {
			_, _ = io.WriteString(w, `{"status": "ok", "Items": [{"Id": "b"}], "Total": 1}`)

			return
		}
		_, _ = io.WriteString(w, `{"status": "ok", "server": "ns1", "response": {"Items": [{"Id": "a"}], "Total": 1}}`)
	}))
	t.Cleanup(srv.Close)

	for _, bare := range []bool{true, false} {
		c, err := client.Service{Name: "Technitium", AnswerIn: "response", BareAnswers: bare}.New(srv.URL, client.Bearer("t"))
		if err != nil {
			t.Fatal(err)
		}
		c.HTTPClient = srv.Client()

		svc := service()
		svc.Groups[0].Operations = slices.DeleteFunc(svc.Groups[0].Operations, func(o definitions.Operation) bool { return o.Name != "GetItems" && o.Name != "GetNone" })
		got, err := sweep.Sweep{Definitions: svc, Client: wrapped{c}, StatusCode: client.StatusCode}.Survey(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}

		reads := map[string]sweep.SurveyRead{}
		for _, r := range got.Reads {
			reads[r.Name] = r
		}
		if r := reads["GetItems"]; len(r.Problems) > 0 || len(r.Untyped) > 0 || r.Note != "" {
			t.Errorf("a wrapped answer = %+v", r)
		}
		// a bare answer's status sits beside what it answers, so it is a key the model has no field for
		r := reads["GetNone"]
		switch {
		case bare && (len(r.Problems) > 0 || !slices.Equal(r.Untyped, []string{"page.status at status"})):
			t.Errorf("a bare answer, which the service allows = %+v", r)
		case !bare && (len(r.Problems) != 1 || !strings.Contains(r.Problems[0], `the answer has no "response"`)):
			t.Errorf("a bare answer, which the service does not allow = %+v", r)
		}
	}
}
