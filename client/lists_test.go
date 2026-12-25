package client_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/katbyte/pandorest/client"
)

type listed struct{ Name string }

// call makes a request with ctx as a generated method does, and reads its answer into model.
func call(ctx context.Context, t *testing.T, c *client.Client, model any) error {
	t.Helper()

	req, err := c.NewRequest(ctx, get("/items"))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := req.Execute(ctx)
	if err != nil {
		return err
	}

	return resp.Unmarshal(model)
}

// A list read item by item fills the caller's slice, or hands each item over, and the rest of the answer is still read into the call's own,
// its list left empty: bare, under a member, and under the member a server wraps every answer in.
func TestListInto(t *testing.T) {
	t.Parallel()

	c, _ := serve(t, arr, client.APIKey("secret"), answer(http.StatusOK, `[{"Name": "a"}, {"Name": "b"}]`))
	var items, answered []listed
	if err := call(client.ListInto(t.Context(), &items), t, c, &answered); err != nil || len(items) != 2 || items[1].Name != "b" || len(answered) != 0 {
		t.Errorf("a bare list = %+v, answer %+v, %v", items, answered, err)
	}
	// a second call adds to what the first read, as a list read in parts would
	if err := call(client.ListInto(t.Context(), &items), t, c, &answered); err != nil || len(items) != 4 {
		t.Errorf("a second call = %+v, %v", items, err)
	}

	c, _ = serve(t, arr, client.APIKey("secret"), answer(http.StatusOK, `{"Items": [{"Name": "a"}], "TotalRecordCount": 5, "Note": {"x": [1]}}`))
	var page struct {
		Items            []listed
		TotalRecordCount int
		Note             map[string][]int
	}
	items = nil
	if err := call(client.ListInto(t.Context(), &items, "Items"), t, c, &page); err != nil || len(items) != 1 || page.TotalRecordCount != 5 || len(page.Items) != 0 || len(page.Note["x"]) != 1 {
		t.Errorf("a list under Items = %+v, page %+v, %v", items, page, err)
	}

	c, _ = serve(t, client.Service{Name: "Proxmox", AnswerIn: "data"}, client.Bearer("token"), answer(http.StatusOK, `{"data": [{"Name": "a"}], "total": 1}`))
	items = nil
	if err := call(client.ListInto(t.Context(), &items), t, c, &answered); err != nil || len(items) != 1 {
		t.Errorf("a wrapped list = %+v, %v", items, err)
	}

	c, _ = serve(t, arr, client.APIKey("secret"), answer(http.StatusOK, `[{"Name": "a"}, {"Name": "b"}, {"Name": "c"}]`))
	var names []string
	stop := errors.New("enough")
	each := client.EachItem(t.Context(), func(item listed) error {
		names = append(names, item.Name)
		if len(names) == 2 {
			return stop
		}

		return nil
	})
	if err := call(each, t, c, &answered); !errors.Is(err, stop) || strings.Join(names, ",") != "a,b" {
		t.Errorf("EachItem stopped = %v, %v", names, err)
	}
}

// A list read item by item is refused when asked for wrongly, a refusal is read whole as ever, and what does not fit is left out and reported
// when the client was made to.
func TestListIntoRefuses(t *testing.T) {
	t.Parallel()

	c, _ := serve(t, arr, client.APIKey("secret"), answer(http.StatusOK, `{"Items": [{"Name": "a"}]}`))
	var items []listed
	for want, ctx := range map[string]context.Context{
		"client.ListInto takes a pointer to a slice, not []client_test.listed": client.ListInto(t.Context(), items),
		"use one or the other": client.KeepAnswers(client.ListInto(t.Context(), &items)),
		`GET /items: the answer's Records is not there: the answer has no "Records"`: client.ListInto(t.Context(), &items, "Records"),
		"GET /items: the answer is not a list":                                       client.ListInto(t.Context(), &items),
	} {
		if err := call(ctx, t, c, &struct{}{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v, want containing %q", err, want)
		}
	}

	c, _ = serve(t, arr, client.APIKey("secret"), answer(http.StatusNotFound, `{"message": "no such list"}`))
	if err := call(client.ListInto(t.Context(), &items), t, c, &struct{}{}); client.StatusCode(err) != http.StatusNotFound || !strings.Contains(err.Error(), "no such list") {
		t.Errorf("a refusal = %v", err)
	}

	var where string
	var misfits []string
	c, _ = serve(t, arr, client.APIKey("secret"), answer(http.StatusOK, `[{"Name": "a"}, {"Name": 7}]`), client.WithMisfits(func(at string, places []string) { where, misfits = at, places }))
	items = nil
	if err := call(client.ListInto(t.Context(), &items), t, c, &[]listed{}); err != nil || len(items) != 2 || where != "GET /items" || len(misfits) != 1 {
		t.Errorf("a misfit = %+v, %s %v, %v", items, where, misfits, err)
	}
}

// An answer cut off part way is asked for again: a slice is filled afresh, and items already handed over are not handed again.
func TestListIntoCutOff(t *testing.T) {
	t.Parallel()

	cutOff := func() http.HandlerFunc {
		var asked atomic.Int32

		return func(w http.ResponseWriter, _ *http.Request) {
			if asked.Add(1) == 1 {
				w.Header().Set("Content-Length", "200")
				_, _ = io.WriteString(w, `[{"Name": "a"}, {"Name": "b"},`)

				return
			}
			_, _ = io.WriteString(w, `[{"Name": "a"}, {"Name": "b"}, {"Name": "c"}]`)
		}
	}

	c, _ := serve(t, arr, client.APIKey("secret"), cutOff())
	var items []listed
	if err := call(client.ListInto(t.Context(), &items), t, c, &[]listed{}); err != nil || len(items) != 3 {
		t.Errorf("a slice after a cut-off answer = %+v, %v", items, err)
	}

	c, _ = serve(t, arr, client.APIKey("secret"), cutOff())
	handed := 0
	each := client.EachItem(t.Context(), func(listed) error { handed++; return nil })
	if err := call(each, t, c, &[]listed{}); err == nil || !strings.Contains(err.Error(), "the answer was cut off after 2 items were handed over") || handed != 2 {
		t.Errorf("EachItem after a cut-off answer = %d, %v", handed, err)
	}
}

// An item that does not decode is read again from its own text, however far into a long answer it sits: the error shows that item and no other,
// and a client made to leave out what does not fit keeps the rest of it, and every item after.
func TestListIntoAnItemThatDoesNotDecode(t *testing.T) {
	t.Parallel()

	type sized struct {
		Name string
		Size int
	}
	var body strings.Builder
	body.WriteString(`{"Before": {"x": [1, 2]}, "Items": [`)
	for i := range 5000 {
		switch i {
		case 0:
			body.WriteString(`{"Name": "first", "Size": 1}`)
		case 3000:
			body.WriteString(` , {"Name": 7, "Size": 3000}`)
		default:
			body.WriteString(`, {"Name": "item", "Size": ` + strconv.Itoa(i) + `}`)
		}
	}
	body.WriteString(`], "After": 5}`)

	c, _ := serve(t, arr, client.APIKey("secret"), answer(http.StatusOK, body.String()))
	var page struct{ After int }
	handed := 0
	each := client.EachItem(t.Context(), func(sized) error { handed++; return nil }, "Items")
	err := call(each, t, c, &page)
	if err == nil || handed != 3000 || !strings.Contains(err.Error(), `an item of the list is not what this client reads there`) || !strings.HasSuffix(err.Error(), `: {"Name": 7, "Size": 3000}`) {
		t.Errorf("a bad item = %d handed, %v", handed, err)
	}

	var misfits []string
	c, _ = serve(t, arr, client.APIKey("secret"), answer(http.StatusOK, body.String()), client.WithMisfits(func(_ string, places []string) { misfits = places }))
	var items []sized
	if err := call(client.ListInto(t.Context(), &items, "Items"), t, c, &page); err != nil || len(items) != 5000 || page.After != 5 || len(misfits) != 1 || misfits[0] != "Name" {
		t.Fatalf("a misfit = %d items, after %d, %v, %v", len(items), page.After, misfits, err)
	}
	if items[3000] != (sized{Size: 3000}) || items[2999] != (sized{Name: "item", Size: 2999}) || items[4999] != (sized{Name: "item", Size: 4999}) {
		t.Errorf("around the misfit = %+v, %+v, last %+v", items[2999], items[3000], items[4999])
	}
}
