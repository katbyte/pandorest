package client_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/katbyte/go-kt/httpc"
	"github.com/katbyte/pandorest/client"
)

// noWait retries at once, so a test of a request tried again does not sleep.
var noWait = client.WithRetry(httpc.Retry{Wait: func(int) time.Duration { return 0 }})

// arr is a service in the shape a repository declares one.
var arr = client.Service{
	Name: "Arr", UserAgent: "arr-test/1.2.3", Example: "nas:8989", SecretHeaders: []string{"X-Arr-Token"}, RedirectAdvice: "set the url to the address Arr answers on, with its URL base", WebPageAdvice: "check the server url and its URL base",
	Messages: func(body []byte) []string {
		if !bytes.HasPrefix(body, []byte("failed: ")) {
			return nil
		}

		return strings.Split(strings.TrimPrefix(string(body), "failed: "), ", ")
	},
	Note: func(f client.Failure) string {
		switch {
		case f.StatusCode == http.StatusUnauthorized && f.Credentialed:
			return "the key was refused"
		case f.StatusCode == http.StatusUnauthorized:
			return "no key was sent"
		case f.StatusCode == http.StatusNotFound && !bytes.HasPrefix(f.Body, []byte("{")):
			return "the server has no such call"
		}

		return ""
	},
}

// seen is what a test server was sent.
type seen struct {
	sync.Mutex

	requests []*http.Request
	bodies   []string
}

func (s *seen) last(t *testing.T) (r *http.Request, body string) {
	t.Helper()

	s.Lock()
	defer s.Unlock()
	if len(s.requests) == 0 {
		t.Fatal("the server saw no request")
	}

	return s.requests[len(s.requests)-1], s.bodies[len(s.bodies)-1]
}

func (s *seen) count() int {
	s.Lock()
	defer s.Unlock()

	return len(s.requests)
}

// serve starts a server answering with handler, and a client for it made by
// the service.
func serve(t *testing.T, service client.Service, authorizer client.Authorizer, handler http.HandlerFunc, opts ...client.Option) (c *client.Client, got *seen) {
	t.Helper()

	got = &seen{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.Lock()
		got.requests, got.bodies = append(got.requests, r.Clone(r.Context())), append(got.bodies, string(b))
		got.Unlock()
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	c, err := service.New(srv.URL+"/", authorizer, append([]client.Option{noWait}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}

	return c, got
}

func answer(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func execute(t *testing.T, c *client.Client, opts client.RequestOptions) (*client.Response, error) {
	t.Helper()

	req, err := c.NewRequest(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}

	return req.Execute(t.Context())
}

func get(path string) client.RequestOptions {
	return client.RequestOptions{ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodGet, Path: path}
}

// options is an options object, as a generated one is.
type options struct{ query, header string }

func (o options) ToHeaders() *client.Headers {
	out := client.Headers{}
	out.Append("X-Client", o.header)

	return &out
}

func (o options) ToQuery() *client.QueryParams {
	out := client.QueryParams{}
	out.Append("ids", o.query)

	return &out
}

// accepting is the options of an operation with an Accept option, set.
type accepting string

func (a accepting) ToHeaders() *client.Headers {
	out := client.Headers{}
	out.Append("Accept", string(a))

	return &out
}

func (accepting) ToQuery() *client.QueryParams { return &client.QueryParams{} }

// A server url is the address the server answers on and nothing more, and a
// refusal says so in the service's words without repeating a password.
func TestNew(t *testing.T) {
	t.Parallel()

	for address, want := range map[string]string{ //nolint:gosec // the password is the test: a refusal must not repeat it
		"":                             "a server url is required",
		"http://nas:8989\x7f":          "the server url cannot be read as one: it must be the address Arr answers on, e.g. https://nas:8989",
		"http://user:hunter2@nas:8989": "the server url must not contain credentials",
		"nas:8989":                     `must be the address Arr answers on, with its scheme and host, e.g. https://nas:8989`,
		"ftp://nas":                    "must be the address Arr answers on",
		"http://nas:8989?apikey=abc":   `server url "http://nas:8989?apikey=REDACTED" must not carry a query or a fragment`,
		"http://nas:8989#top":          "must not carry a query or a fragment",
	} {
		_, err := arr.New(address, client.APIKey("k"))
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "abc") {
			t.Errorf("New(%q) = %v, want containing %q", address, err, want)
		}
	}
	if _, err := arr.New("http://nas:8989", nil); err == nil || err.Error() != "an authorizer is required" {
		t.Errorf("New without an authorizer = %v", err)
	}

	// a path is the server's URL base and is kept; a trailing slash is not
	c, err := arr.New("https://nas/arr/", client.APIKey("k"))
	if err != nil || c.BaseURL != "https://nas/arr" {
		t.Errorf("New = %+v, %v", c, err)
	}
	// a hosted API gives its whole address as the example, and it is shown as given
	if _, err := (client.Service{Name: "TMDB", Example: "https://api.example.org"}).New("api.example.org", client.Bearer("t")); err == nil || !strings.Contains(err.Error(), "must be the address TMDB answers on, with its scheme and host, e.g. https://api.example.org") {
		t.Errorf("New for a hosted API = %v", err)
	}
	// a server of no particular kind is named as one
	if _, err := client.New("nas", client.Bearer("t")); err == nil || !strings.Contains(err.Error(), `server url "nas" must be the address the server answers on, with its scheme and host`) || strings.Contains(err.Error(), "e.g.") {
		t.Errorf("New for no service = %v", err)
	}
}

// A request carries the credential, the service's user agent, the options and a JSON body. Its answer can be read again until it decodes, and is
// then let go.
func TestRequest(t *testing.T) {
	t.Parallel()

	c, got := serve(t, arr, client.APIKey("secret"), answer(http.StatusOK, `{"Name": "a"}`))
	req, err := c.NewRequest(t.Context(), client.RequestOptions{
		ContentType: "application/json", ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodPost, Path: "/Items/a%2Fb", OptionsObject: options{query: client.CSV([]string{"1", "2"}), header: "h"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := req.Marshal(map[string]int{"n": 1}); err != nil {
		t.Fatal(err)
	}
	resp, err := req.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	r, body := got.last(t)
	if r.Method != http.MethodPost || r.URL.EscapedPath() != "/Items/a%2Fb" || r.URL.Query().Get("ids") != "1,2" || r.Header.Get("X-Client") != "h" || r.Header.Get("X-Api-Key") != "secret" || r.Header.Get("User-Agent") != "arr-test/1.2.3" || r.Header.Get("Accept") != "application/json" || r.Header.Get("Content-Type") != "application/json" || r.ContentLength != 7 || body != `{"n":1}` {
		t.Errorf("the server saw %s %s, headers %v, body %q", r.Method, r.URL, r.Header, body)
	}

	// one that does not decode is kept, to be read again
	if err := resp.Unmarshal(&[]int{}); err == nil || client.StatusCode(err) != 0 || !strings.Contains(err.Error(), `POST /Items/a%2Fb: the answer is not what this client reads there`) && !strings.Contains(err.Error(), "the answer is not what this client reads there") {
		t.Errorf("an answer that does not decode = %v", err)
	}
	if again, _ := io.ReadAll(resp.Body); string(again) != `{"Name": "a"}` {
		t.Errorf("the body read again = %q", again)
	}

	// one that decodes is let go, and a second read says so rather than leaving the model empty, read raw or not
	var model struct{ Name string }
	if err := resp.Unmarshal(&model); err != nil || model.Name != "a" {
		t.Errorf("Unmarshal = %+v, %v", model, err)
	}
	if again, err := io.ReadAll(resp.Body); len(again) != 0 || err == nil || !strings.Contains(err.Error(), "POST /Items/a/b: the answer was read once already, and let go; pass client.KeepAnswers") {
		t.Errorf("the body read raw after decoding = %q, %v", again, err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Errorf("closing the let go body = %v", err)
	}
	if err := resp.Unmarshal(&model); err == nil || !strings.Contains(err.Error(), "the answer was read once already") {
		t.Errorf("a second Unmarshal = %v", err)
	}

	// a caller that reads it raw as well, as the sweep does, has it kept
	keeping, err := req.Execute(client.KeepAnswers(t.Context()))
	if err != nil {
		t.Fatal(err)
	}
	if err := keeping.Unmarshal(&model); err != nil || model.Name != "a" {
		t.Errorf("Unmarshal kept = %+v, %v", model, err)
	}
	if again, _ := io.ReadAll(keeping.Body); string(again) != `{"Name": "a"}` {
		t.Errorf("the body kept = %q", again)
	}
	if err := req.Marshal(func() {}); err == nil {
		t.Error("Marshal of what is not JSON succeeded")
	}

	// an empty answer leaves the model alone
	c, _ = serve(t, arr, client.APIKey("k"), answer(http.StatusOK, ""))
	resp, err = execute(t, c, get("/x"))
	kept := "kept"
	if err != nil || resp.Unmarshal(&kept) != nil || kept != "kept" {
		t.Errorf("an empty answer = %q, %v", kept, err)
	}
}

// Text is the body as it was sent, whatever the server calls it, and leaves the body to be read again: unlike JSON, text is short.
func TestText(t *testing.T) {
	t.Parallel()

	c, _ := serve(t, arr, client.APIKey("secret"), func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = io.WriteString(w, " /media\n")
	})
	resp, err := execute(t, c, client.RequestOptions{Accept: "text/plain", ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodGet, Path: "/path"})
	if err != nil {
		t.Fatal(err)
	}

	var text string
	if err := resp.Text(&text); err != nil || text != " /media\n" {
		t.Errorf("Text = %q, %v", text, err)
	}
	if again, _ := io.ReadAll(resp.Body); string(again) != " /media\n" {
		t.Errorf("the body read again = %q", again)
	}
}

// A server that wraps every answer is read straight through the member it puts the answer in, and an answer without one says so unless the
// server leaves some bare.
func TestAnswerIn(t *testing.T) {
	t.Parallel()

	wraps := client.Service{Name: "Proxmox", AnswerIn: "data"}
	for body, want := range map[string]string{`{"data": {"Name": "a"}}`: "a", `{"data": null}`: "", `{"errors": {}}`: ""} {
		c, _ := serve(t, wraps, client.Bearer("token"), answer(http.StatusOK, body))
		resp, err := execute(t, c, get("/nodes"))
		if err != nil {
			t.Fatal(err)
		}

		var got struct{ Name string }
		err = resp.Unmarshal(&got)
		switch {
		case body == `{"errors": {}}`:
			if err == nil || !strings.Contains(err.Error(), `GET /nodes: the answer has no "data", which is where this server puts what it answers`) {
				t.Errorf("%s: %v", body, err)
			}
		case err != nil || got.Name != want:
			t.Errorf("%s = %+v, %v", body, got, err)
		}
	}

	// a server that leaves some answers bare has those read as they are
	some := client.Service{Name: "Technitium", AnswerIn: "response", BareAnswers: true}
	for body, want := range map[string]string{`{"status": "ok", "response": {"Name": "a"}}`: "a", `{"status": "ok", "Name": "b"}`: "b"} {
		c, _ := serve(t, some, client.Bearer("token"), answer(http.StatusOK, body))
		resp, err := execute(t, c, get("/api/user/login"))
		if err != nil {
			t.Fatal(err)
		}

		var got struct{ Name string }
		if err := resp.Unmarshal(&got); err != nil || got.Name != want {
			t.Errorf("%s = %+v, %v", body, got, err)
		}
	}
}

// A client for another credential sends it on the same connection and hides it from errors; a call can read its answer into the
// caller's own record, and hand back a redirect it would have followed.
func TestAsAnswerIntoAndHandBack(t *testing.T) {
	t.Parallel()

	c, got := serve(t, arr, client.APIKey("secret"), func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/download" {
			http.Redirect(w, r, "magnet:?xt=urn:btih:abc", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, `{"Name": "a", "Size": 9}`)
	})

	other := c.As(client.APIKey("other-key"))
	if _, err := execute(t, other, get("/items")); err != nil {
		t.Fatal(err)
	}
	if r, _ := got.last(t); r.Header.Get("X-Api-Key") != "other-key" || other.HTTPClient != c.HTTPClient {
		t.Errorf("As sent %q, sharing the connection %v", r.Header.Get("X-Api-Key"), other.HTTPClient == c.HTTPClient)
	}
	if _, err := execute(t, c, get("/items")); err != nil {
		t.Fatal(err)
	} else if r, _ := got.last(t); r.Header.Get("X-Api-Key") != "secret" {
		t.Errorf("the first client now sends %q", r.Header.Get("X-Api-Key"))
	}

	var own struct{ Name string }
	ctx := client.AnswerInto(t.Context(), &own)
	req, err := c.NewRequest(ctx, get("/items"))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := req.Execute(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var generated struct{ Name string }
	if err := resp.Unmarshal(&generated); err != nil || own.Name != "a" || generated.Name != "" {
		t.Errorf("AnswerInto read %+v, the call's own %+v, %v", own, generated, err)
	}

	ctx = client.HandBackRedirects(t.Context())
	req, err = c.NewRequest(ctx, get("/download"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := req.Execute(ctx); client.StatusCode(err) != http.StatusFound || client.RedirectTo(err) != "magnet:?xt=urn:btih:abc" {
		t.Errorf("a redirect handed back = %v, to %q", err, client.RedirectTo(err))
	}
}

// A request asks for what its operation is documented to answer: JSON alone
// unless that is something else, which is then asked for first with JSON
// after it. A server may choose its answer by the header, and one that tests
// for "application/json" alone must not find it alone on a call for a stream.
func TestAccept(t *testing.T) {
	t.Parallel()

	for documented, want := range map[string]string{
		"":                  "application/json",
		"application/json":  "application/json",
		"text/event-stream": "text/event-stream, application/json;q=0.9",
		"image/*":           "image/*, application/json;q=0.9",
	} {
		c, got := serve(t, arr, client.APIKey("secret"), answer(http.StatusOK, `{}`))
		req, err := c.NewRequest(t.Context(), client.RequestOptions{Accept: documented, ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodGet, Path: "/x"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := req.Execute(t.Context()); err != nil {
			t.Fatal(err)
		}

		if r, _ := got.last(t); r.Header.Get("Accept") != want {
			t.Errorf("an operation documented to answer %q asked for %q, want %q", documented, r.Header.Get("Accept"), want)
		}
	}

	// an Accept among the options is the caller's own, and is the whole header
	c, got := serve(t, arr, client.APIKey("secret"), answer(http.StatusOK, `{}`))
	req, err := c.NewRequest(t.Context(), client.RequestOptions{Accept: "image/*", ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodGet, Path: "/x", OptionsObject: accepting("*/*")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := req.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if r, _ := got.last(t); !slices.Equal(r.Header.Values("Accept"), []string{"*/*"}) {
		t.Errorf("an Accept option asked for %q, want it alone", r.Header.Values("Accept"))
	}
}

// How a credential travels is the authorizer's, and one that sends nothing
// sends nothing.
func TestAuthorizers(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		authorizer client.Authorizer
		header     string
		want       string
	}{
		"a key":            {client.APIKey("k1"), "X-Api-Key", "k1"},
		"a bearer token":   {client.Bearer("t1"), "Authorization", "Bearer t1"},
		"no token":         {client.Bearer(""), "Authorization", ""},
		"a way of its own": {client.AuthorizerFunc(func(r *http.Request) { r.Header.Set("X-Arr-Token", "own") }), "X-Arr-Token", "own"},
	} {
		c, got := serve(t, client.Service{}, tc.authorizer, answer(http.StatusOK, "{}"))
		if _, err := execute(t, c, get("/x")); err != nil {
			t.Fatal(err)
		}
		if r, _ := got.last(t); r.Header.Get(tc.header) != tc.want {
			t.Errorf("%s: %s = %q, want %q", name, tc.header, r.Header.Get(tc.header), tc.want)
		}
	}
}

// A status the operation does not document is an error that carries it, what
// the server said, and what the service knows of it, with the response.
func TestStatusError(t *testing.T) {
	t.Parallel()

	c, _ := serve(t, arr, client.APIKey("k"), answer(http.StatusBadRequest, "failed: Title: must not be empty, Year: must be a year"))
	resp, err := execute(t, c, get("/movie"))
	if resp == nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("the response beside the error = %+v", resp)
	}
	if want := "GET /movie: HTTP 400 (expected 200): Title: must not be empty; Year: must be a year"; err == nil || err.Error() != want {
		t.Errorf("error = %v, want %s", err, want)
	}
	if got := client.Messages(err); !slices.Equal(got, []string{"Title: must not be empty", "Year: must be a year"}) {
		t.Errorf("Messages = %q", got)
	}
	if client.StatusCode(err) != http.StatusBadRequest || httpc.StatusCode(fmt.Errorf("wrapped: %w", err)) != http.StatusBadRequest {
		t.Errorf("StatusCode = %d, httpc's through a wrap = %d", client.StatusCode(err), httpc.StatusCode(fmt.Errorf("wrapped: %w", err)))
	}
	if se, ok := errors.AsType[*client.StatusError](err); !ok || se.Tries != 0 || se.Path != "/movie" {
		t.Errorf("the status error = %+v", se)
	}
	if again, _ := io.ReadAll(resp.Body); !strings.HasPrefix(string(again), "failed: ") {
		t.Errorf("the body beside the error = %q", again)
	}

	// what is not one of the service's error shapes is shown as it came
	c, _ = serve(t, arr, client.APIKey("k"), answer(http.StatusInternalServerError, " it broke "))
	_, err = execute(t, c, get("/x"))
	if err == nil || err.Error() != "GET /x: HTTP 500 (expected 200): it broke" || client.Messages(err) != nil {
		t.Errorf("an error of no known shape = %v, messages %q", err, client.Messages(err))
	}
	if client.Messages(errors.New("other")) != nil || client.StatusCode(errors.New("other")) != 0 {
		t.Error("another error has messages or a status")
	}

	// the note is the service's, and knows whether a credential was sent
	for name, tc := range map[string]struct {
		authorizer client.Authorizer
		status     int
		body, note string
		is         func(error) bool
	}{
		"a key refused":         {client.APIKey("k"), http.StatusUnauthorized, "", "(the key was refused)", client.IsUnauthorized},
		"no key sent":           {client.Bearer(""), http.StatusUnauthorized, "", "(no key was sent)", client.IsUnauthorized},
		"a path it lacks":       {client.APIKey("k"), http.StatusNotFound, "Not Found", "(the server has no such call)", client.IsNotFound},
		"a thing that is gone":  {client.APIKey("k"), http.StatusNotFound, `{"message": "no"}`, "", client.IsNotFound},
		"a thing not permitted": {client.APIKey("k"), http.StatusForbidden, "", "", client.IsForbidden},
		"a malformed ask":       {client.APIKey("k"), http.StatusBadRequest, "", "", client.IsBadRequest},
		"a refused value":       {client.APIKey("k"), http.StatusUnprocessableEntity, "", "", client.IsBadRequest},
		"a clash":               {client.APIKey("k"), http.StatusConflict, "", "", client.IsConflict},
		"too many":              {client.APIKey("k"), http.StatusTooManyRequests, "", "", client.IsTooManyRequests},
		"its own failure":       {client.APIKey("k"), http.StatusBadGateway, "", "", client.IsServerError},
	} {
		c, _ := serve(t, arr, tc.authorizer, answer(tc.status, tc.body))
		resp, err := execute(t, c, get("/x"))
		// "(expected 200)" is there for all of them, and "(tried 3 times)" for the ones a read asks again; a note is one pair of brackets more
		if err == nil {
			t.Fatalf("%s: no error", name)
		}
		brackets := strings.Count(strings.Replace(err.Error(), "(tried", "", 1), "(")
		if !tc.is(err) || (brackets == 2) != (tc.note != "") || !strings.Contains(err.Error(), tc.note) {
			t.Errorf("%s: error = %v, want the note %q", name, err, tc.note)
		}
		if client.WasNotFound(resp.Response) != (tc.status == http.StatusNotFound) {
			t.Errorf("%s: WasNotFound = %t", name, client.WasNotFound(resp.Response))
		}
	}
	if client.WasNotFound(nil) {
		t.Error("no response was not found")
	}
	for _, is := range []func(error) bool{client.IsNotFound, client.IsBadRequest, client.IsConflict, client.IsTooManyRequests, client.IsServerError} {
		if is(errors.New("other")) {
			t.Error("another error is a status")
		}
	}
}

// A read is asked again for a gateway's answer and says how often it was
// sent; a write is sent once, since it may have been made.
func TestRetries(t *testing.T) {
	t.Parallel()

	flaky := func() http.HandlerFunc {
		var mu sync.Mutex
		n := 0

		return func(w http.ResponseWriter, _ *http.Request) {
			mu.Lock()
			n++
			first := n == 1
			mu.Unlock()
			if first {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = io.WriteString(w, `{"ok": true}`)
		}
	}

	c, got := serve(t, arr, client.APIKey("k"), flaky())
	if _, err := execute(t, c, get("/x")); err != nil || got.count() != 2 {
		t.Errorf("a read after a 502 = %v, sent %d times", err, got.count())
	}

	c, got = serve(t, arr, client.APIKey("k"), flaky())
	if _, err := execute(t, c, client.RequestOptions{ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodPost, Path: "/x"}); client.StatusCode(err) != http.StatusBadGateway || got.count() != 1 {
		t.Errorf("a write after a 502 = %v, sent %d times", err, got.count())
	}

	c, got = serve(t, arr, client.APIKey("k"), answer(http.StatusServiceUnavailable, "busy"))
	_, err := execute(t, c, get("/x"))
	if se, ok := errors.AsType[*client.StatusError](err); !ok || se.Tries != 3 || got.count() != 3 || !strings.Contains(err.Error(), "(tried 3 times)") {
		t.Errorf("a read that keeps failing = %v, sent %d times", err, got.count())
	}
}

// A redirect is refused with the service's advice unless the service follows
// them, and then the credentials do not leave the server's host.
func TestRedirects(t *testing.T) {
	t.Parallel()

	elsewhere, got := serve(t, arr, client.APIKey("k"), answer(http.StatusOK, "{}"))
	redirect := func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.BaseURL+"/landed", http.StatusFound)
	}

	c, _ := serve(t, arr, client.APIKey("k"), redirect)
	if _, err := execute(t, c, get("/x")); err == nil || !strings.Contains(err.Error(), "set the url to the address Arr answers on, with its URL base") || got.count() != 0 {
		t.Errorf("a redirect on a service that refuses them = %v (the target saw %d requests)", err, got.count())
	}
	c, _ = serve(t, client.Service{}, client.APIKey("k"), redirect)
	if _, err := execute(t, c, get("/x")); err == nil || !strings.Contains(err.Error(), "set the server url to the address the server itself answers on") {
		t.Errorf("a redirect on a server of no kind = %v", err)
	}

	following := arr
	following.FollowRedirects = true
	own := client.AuthorizerFunc(func(r *http.Request) {
		r.Header.Set("X-Arr-Token", "t")
		r.Header.Set("X-Api-Key", "k")
	})
	c, _ = serve(t, following, own, redirect)
	if _, err := execute(t, c, get("/x")); err != nil {
		t.Fatal(err)
	}
	// httptest servers share a host and differ in port, which is the same machine: the credentials stay
	if r, _ := got.last(t); r.URL.Path != "/landed" || r.Header.Get("X-Arr-Token") != "t" {
		t.Errorf("the redirect's target saw %s with headers %v", r.URL, r.Header)
	}
}

// A redirect an operation documents as its answer is handed back as it came,
// whatever the service does with the rest: a login sends its caller on, and
// what it says is where, and the cookie it set.
func TestRedirectThatIsTheAnswer(t *testing.T) {
	t.Parallel()

	login := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/landed" {
			t.Error("the redirect was followed")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "s1"}) //nolint:gosec // a test server's cookie, over plain http
		w.Header().Set("Content-Type", "text/html")
		http.Redirect(w, r, "/landed", http.StatusFound)
	}
	for name, service := range map[string]client.Service{"a service that refuses redirects": arr, "one that follows them": {FollowRedirects: true}} {
		for _, stream := range []bool{false, true} {
			c, got := serve(t, service, client.APIKey("k"), login)
			resp, err := execute(t, c, client.RequestOptions{ExpectedStatusCodes: []int{http.StatusFound}, HTTPMethod: http.MethodPost, Path: "/login", StreamResponse: stream})
			if err != nil {
				t.Fatalf("%s (stream %t): %v", name, stream, err)
			}
			if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/landed" || len(resp.Cookies()) != 1 || got.count() != 1 {
				t.Errorf("%s (stream %t): the answer = %d to %q with cookies %v after %d requests", name, stream, resp.StatusCode, resp.Header.Get("Location"), resp.Cookies(), got.count())
			}
			_ = resp.Body.Close()
		}
	}
}

// A redirect an operation documents beside its answer is on the way to that
// answer: it is followed, on a service that refuses every other redirect too,
// and the credentials go with it while it stays on the server's host.
func TestRedirectOnTheWayToTheAnswer(t *testing.T) {
	t.Parallel()

	moved := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/landed" {
			http.Redirect(w, r, "/landed", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, `{"Name": "there"}`)
	}
	for _, stream := range []bool{false, true} {
		c, got := serve(t, arr, client.APIKey("k"), moved)
		resp, err := execute(t, c, client.RequestOptions{ExpectedStatusCodes: []int{http.StatusOK, http.StatusFound}, HTTPMethod: http.MethodGet, Path: "/audio", StreamResponse: stream})
		if err != nil {
			t.Fatalf("stream %t: %v", stream, err)
		}
		var model struct{ Name string }
		if resp.StatusCode != http.StatusOK || resp.Unmarshal(&model) != nil || model.Name != "there" || got.count() != 2 {
			t.Errorf("stream %t: the answer = %d %+v after %d requests", stream, resp.StatusCode, model, got.count())
		}
		if r, _ := got.last(t); r.URL.Path != "/landed" || r.Header.Get("X-Api-Key") != "k" {
			t.Errorf("stream %t: where it landed saw %s with key %q", stream, r.URL.Path, r.Header.Get("X-Api-Key"))
		}

		// the same redirect on an operation that documents none is still refused
		c, _ = serve(t, arr, client.APIKey("k"), moved)
		if _, err := execute(t, c, client.RequestOptions{ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodGet, Path: "/audio", StreamResponse: stream}); err == nil || !strings.Contains(err.Error(), "set the url to the address Arr answers on") {
			t.Errorf("stream %t: an undocumented redirect = %v", stream, err)
		}
	}
}

// How long a server has to start answering is the service's to say, apart
// from how long the whole request has.
func TestHeaderWait(t *testing.T) {
	t.Parallel()

	impatient := arr
	impatient.Timeout, impatient.HeaderWait = 30*time.Second, 100*time.Millisecond
	c, _ := serve(t, impatient, client.APIKey("k"), func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(500 * time.Millisecond)
		_, _ = io.WriteString(w, "{}")
	})
	started := time.Now()
	if _, err := execute(t, c, get("/slow")); err == nil || !strings.Contains(err.Error(), "timeout awaiting response headers") || time.Since(started) > 10*time.Second {
		t.Errorf("a server slower to start than the service allows = %v after %s", err, time.Since(started))
	}

	// and one that sets no wait of its own gives the server the whole of the request's time
	patient := arr
	patient.Timeout = 10 * time.Second
	c, _ = serve(t, patient, client.APIKey("k"), func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = io.WriteString(w, "{}")
	})
	if _, err := execute(t, c, get("/slow")); err != nil {
		t.Errorf("a slow start within the request's time = %v", err)
	}
}

// A web page where the API was expected, and an answer longer than the
// client holds, are errors that say what to do, with the response.
func TestAnswersThatAreNotTheAPI(t *testing.T) {
	t.Parallel()

	c, _ := serve(t, arr, client.APIKey("k"), answer(http.StatusOK, "<!DOCTYPE html><html><body>sign in</body></html>"))
	resp, err := execute(t, c, get("/x"))
	if err == nil || err.Error() != "GET /x: answered with a web page, not Arr's API: check the server url and its URL base" || resp == nil || client.StatusCode(err) != 0 {
		t.Errorf("a web page = %v", err)
	}

	small := arr
	small.MaxResponse = 1 << 20
	c, _ = serve(t, small, client.APIKey("k"), answer(http.StatusOK, `"`+strings.Repeat("x", 2<<20)+`"`))
	if _, err := execute(t, c, get("/x")); err == nil || !strings.Contains(err.Error(), "GET /x: the answer is over 1 MiB, more than this client holds") {
		t.Errorf("an answer too large = %v", err)
	}

	// a server that is not there says so without the key the url might carry
	c, _ = serve(t, arr, client.AuthorizerFunc(func(r *http.Request) { r.URL.RawQuery = "apikey=abc" }), answer(http.StatusOK, "{}"))
	c.BaseURL = "http://127.0.0.1:1"
	if _, err := execute(t, c, get("/x")); err == nil || strings.Contains(err.Error(), "abc") || !strings.Contains(err.Error(), "GET /x: ") {
		t.Errorf("a server that is not there = %v", err)
	}
}

// A file's answer is handed back unread, and a refusal of one is read; raw
// bytes go as the type the caller names, with their length when it is known.
func TestStreamsAndBodies(t *testing.T) {
	t.Parallel()

	c, got := serve(t, arr, client.APIKey("k"), answer(http.StatusOK, "file bytes"))
	opts := client.RequestOptions{ContentType: "image/*", ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodPost, Path: "/image", StreamResponse: true}
	req, err := c.NewRequest(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := req.SetBody(strings.NewReader("raw"), ""); err == nil || !strings.Contains(err.Error(), "name the body's content type (the operation takes image/*)") {
		t.Errorf("SetBody with a range of types = %v", err)
	}
	if err := req.SetBody(nil, "image/png"); err != nil {
		t.Errorf("SetBody with no body = %v", err)
	}
	if err := req.SetBody(strings.NewReader("raw"), "image/png"); err != nil {
		t.Fatal(err)
	}
	resp, err := req.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	streamed, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if r, body := got.last(t); string(streamed) != "file bytes" || body != "raw" || r.Header.Get("Content-Type") != "image/png" || r.ContentLength != 3 {
		t.Errorf("streamed %q after sending %q as %q, length %d", streamed, body, r.Header.Get("Content-Type"), r.ContentLength)
	}

	// a reader that knows its length says so, and one that does not is sent as it comes
	for name, tc := range map[string]struct {
		body io.Reader
		want int64
	}{"bytes": {bytes.NewReader([]byte("12345")), 5}, "a buffer": {bytes.NewBufferString("1234"), 4}, "a pipe": {io.MultiReader(strings.NewReader("12")), -1}} {
		sized, sizedErr := c.NewRequest(t.Context(), client.RequestOptions{ContentType: "text/plain", ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodPut, Path: "/text"})
		if sizedErr != nil {
			t.Fatal(sizedErr)
		}
		if err := sized.SetBody(tc.body, ""); err != nil || sized.ContentLength != tc.want || sized.Header.Get("Content-Type") != "text/plain" {
			t.Errorf("%s: SetBody = %v, length %d, type %q", name, err, sized.ContentLength, sized.Header.Get("Content-Type"))
		}
	}

	// a stream that is refused is read, and is a status error like any other
	c, _ = serve(t, arr, client.APIKey("k"), answer(http.StatusNotFound, "failed: no such file"))
	resp, err = execute(t, c, client.RequestOptions{ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodGet, Path: "/file", StreamResponse: true})
	if !client.IsNotFound(err) || !slices.Equal(client.Messages(err), []string{"no such file"}) || resp == nil {
		t.Errorf("a refused stream = %v", err)
	}

	// a streamed answer that is JSON after all can still be decoded
	c, _ = serve(t, arr, client.APIKey("k"), answer(http.StatusOK, `{"Name": "late"}`))
	resp, err = execute(t, c, client.RequestOptions{ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodGet, Path: "/file", StreamResponse: true})
	var model struct{ Name string }
	if err != nil || resp.Unmarshal(&model) != nil || model.Name != "late" {
		t.Errorf("a stream decoded = %+v, %v", model, err)
	}

	// and one that is not JSON says so, with the start of what it was
	c, _ = serve(t, arr, client.APIKey("k"), answer(http.StatusOK, "plain text"))
	resp, err = execute(t, c, client.RequestOptions{ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodGet, Path: "/file", StreamResponse: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Unmarshal(&model); err == nil || !strings.Contains(err.Error(), "GET /file: the answer is not what this client reads there") || !strings.HasSuffix(err.Error(), ": plain text") {
		t.Errorf("a stream that is not JSON, decoded = %v", err)
	}
}

// tracer is a logger that keeps what it is told.
type tracer struct {
	sync.Mutex

	lines []string
}

func (l *tracer) Debugf(format string, args ...any) { l.Tracef(format, args...) }

func (l *tracer) Tracef(format string, args ...any) {
	l.Lock()
	defer l.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

// What the application decides: a logger, whose trace shows the exchange and
// none of the credentials, a cookie jar, and a transport of its own.
func TestOptions(t *testing.T) {
	t.Parallel()

	log := &tracer{}
	own := client.AuthorizerFunc(func(r *http.Request) {
		r.Header.Set("X-Api-Key", "key-in-a-header")
		r.Header.Set("X-Arr-Token", "token-of-its-own")
	})
	c, _ := serve(t, arr, own, answer(http.StatusOK, `{"ok": true}`), client.WithLog(log))
	if _, err := execute(t, c, get("/traced")); err != nil {
		t.Fatal(err)
	}
	trace := strings.Join(log.lines, "\n")
	if !strings.Contains(trace, "/traced") || strings.Contains(trace, "key-in-a-header") || strings.Contains(trace, "token-of-its-own") {
		t.Errorf("the trace shows a credential, or not the request:\n%s", trace)
	}

	// a session the server gives is kept and sent back, and counts as a credential
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	c, got := serve(t, arr, client.Bearer(""), func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("session"); err != nil {
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "s1"}) //nolint:gosec // a test server's cookie, over plain http //nolint:gosec // a test server's cookie, over plain http
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}, client.WithCookies(jar))
	if _, err := execute(t, c, get("/login")); err == nil || !strings.Contains(err.Error(), "(no key was sent)") {
		t.Errorf("a 401 with no credential = %v", err)
	}
	if _, err := execute(t, c, get("/again")); err == nil || !strings.Contains(err.Error(), "(the key was refused)") {
		t.Errorf("a 401 with a session = %v", err)
	}
	if r, _ := got.last(t); r.Header.Get("Cookie") != "session=s1" {
		t.Errorf("the second request's cookie = %q", r.Header.Get("Cookie"))
	}

	// a transport of the caller's own carries the requests
	carried := 0
	base := roundTripper(func(r *http.Request) (*http.Response, error) {
		carried++
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
	})
	c, err = arr.New("https://nowhere.invalid", client.APIKey("k"), client.WithTransport(base))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := execute(t, c, get("/x")); err != nil || carried != 1 {
		t.Errorf("a request through the caller's transport = %v, carried %d", err, carried)
	}

	// and the http client can be replaced whole, as a generated test does
	srv := httptest.NewServer(answer(http.StatusOK, `{"ok": true}`))
	t.Cleanup(srv.Close)
	c, err = arr.New(srv.URL, client.APIKey("k"))
	if err != nil {
		t.Fatal(err)
	}
	c.HTTPClient = srv.Client()
	if _, err := execute(t, c, get("/x")); err != nil {
		t.Errorf("a request through a replaced http client = %v", err)
	}

	// the client put in its place has no redirect rule of its own, so the service's still holds
	moved := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, srv.URL+"/landed", http.StatusFound) }))
	t.Cleanup(moved.Close)
	c, err = arr.New(moved.URL, client.APIKey("k"))
	if err != nil {
		t.Fatal(err)
	}
	c.HTTPClient = moved.Client()
	if _, err := execute(t, c, get("/x")); err == nil || !strings.Contains(err.Error(), "set the url to the address Arr answers on") {
		t.Errorf("a redirect through a replaced http client = %v", err)
	}
}

// A program built on a service's package sends its own name where it gives one, and the service's where it gives none.
func TestWithUserAgent(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ given, want string }{{"exporter/2.0.0", "exporter/2.0.0"}, {"", "arr-test/1.2.3"}} {
		c, got := serve(t, arr, client.APIKey("k"), func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) }, client.WithUserAgent(tc.given))
		for _, as := range []*client.Client{c, c.As(client.APIKey("other"))} {
			if _, err := execute(t, as, get("/x")); err != nil {
				t.Fatal(err)
			}

			if r, _ := got.last(t); r.Header.Get("User-Agent") != tc.want {
				t.Errorf("WithUserAgent(%q) sent %q, want %q", tc.given, r.Header.Get("User-Agent"), tc.want)
			}
		}
	}
}

// A Proxmox token is sent as its server reads one, and neither the token nor the secret inside it is repeated in an error.
func TestProxmoxTokens(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		server string
		token  client.Authorizer
		sent   string
	}{
		{"Proxmox VE", client.PVEToken("root@pam!mcp=token-hidden-part"), "PVEAPIToken=root@pam!mcp=token-hidden-part"},
		{"Proxmox Backup Server", client.PBSToken("root@pam!mcp:token-hidden-part"), "PBSAPIToken=root@pam!mcp:token-hidden-part"},
	} {
		c, got := serve(t, arr, tc.token, answer(http.StatusForbidden, `{"message": "`+tc.sent+` may not, nor token-hidden-part alone"}`))
		_, err := execute(t, c, get("/nodes"))
		if r, _ := got.last(t); r.Header.Get("Authorization") != tc.sent {
			t.Errorf("%s: the token was sent as %q, want %q", tc.server, r.Header.Get("Authorization"), tc.sent)
		}
		if err == nil || !client.IsForbidden(err) || strings.Contains(err.Error(), "token-hidden-part") || strings.Count(err.Error(), "***") != 2 {
			t.Errorf("%s: a refusal that repeats the token = %v", tc.server, err)
		}
	}
}

// named is a logger and a retry rule as options, taken by the client's own names for them: what a program writes to give either.
func named(log client.Logger, retry client.Retry) []client.Option {
	return []client.Option{client.WithLog(log), client.WithRetry(retry)}
}

// A program gives a logger and a retry rule by the client's names for them, and both are used.
func TestLoggerAndRetryByName(t *testing.T) {
	t.Parallel()

	log := &tracer{}
	c, got := serve(t, arr, client.APIKey("k"), answer(http.StatusServiceUnavailable, "busy"), named(log, client.Retry{Tries: 2, Wait: func(int) time.Duration { return 0 }})...)
	if _, err := execute(t, c, get("/busy")); err == nil || got.count() != 2 {
		t.Errorf("a rule of two tries: %v after %d requests", err, got.count())
	}
	if trace := strings.Join(log.lines, "\n"); !strings.Contains(trace, "/busy") {
		t.Errorf("the logger was told nothing of the request:\n%s", trace)
	}
}

// A server on another machine is reached over https unless the caller allows plain http, and a redirect does not get round that.
func TestPlainHTTP(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"http://nas:8989", "http://192.168.1.10/arr", "http://localhost.example.com", "HTTP://nas:8989"} {
		_, err := arr.New(address, client.APIKey("k"))
		if !errors.Is(err, client.ErrPlainHTTP) || !strings.Contains(err.Error(), "use https") || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(address)) {
			t.Errorf("New(%q) = %v, want it refused as plain http, naming the url", address, err)
		}
		if _, err := arr.New(address, client.APIKey("k"), client.WithPlainHTTP()); err != nil {
			t.Errorf("New(%q) with plain http allowed = %v", address, err)
		}
	}

	// this machine's own addresses, and https anywhere, need no asking
	for _, address := range []string{"http://localhost:8989", "http://127.0.0.1:8989", "http://127.8.9.1", "http://[::1]:8989", "http://arr.localhost", "https://nas:8989"} {
		if _, err := arr.New(address, client.APIKey("k")); err != nil {
			t.Errorf("New(%q) = %v", address, err)
		}
	}

	following := client.Service{FollowRedirects: true}
	for to, allowed := range map[string]bool{"http://other/x": false, "http://127.0.0.1:1/x": true, "https://other/x": true} {
		carried := 0
		base := roundTripper(func(r *http.Request) (*http.Response, error) {
			carried++
			if carried == 1 {
				return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{to}}, Body: http.NoBody, Request: r}, nil
			}

			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
		})

		c, err := following.New("https://nas", client.APIKey("k"), client.WithTransport(base))
		if err != nil {
			t.Fatal(err)
		}

		_, err = execute(t, c, get("/x"))
		if followed := err == nil && carried == 2; followed != allowed || !allowed && (!errors.Is(err, client.ErrPlainHTTP) || carried != 1) {
			t.Errorf("a redirect to %s = %v after %d requests, want followed %v", to, err, carried, allowed)
		}
	}

	// with plain http allowed a redirect down to it is followed, as before
	carried := 0
	base := roundTripper(func(r *http.Request) (*http.Response, error) {
		carried++
		if carried == 1 {
			return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"http://other/x"}}, Body: http.NoBody, Request: r}, nil
		}

		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
	})

	c, err := following.New("https://nas", client.APIKey("k"), client.WithTransport(base), client.WithPlainHTTP())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := execute(t, c, get("/x")); err != nil || carried != 2 {
		t.Errorf("a redirect to plain http, allowed = %v after %d requests", err, carried)
	}
}

// Plain http can be allowed for the servers named and no other: a server is named by its host and port, and a redirect is held to the same list.
func TestPlainHTTPFor(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		named, server string
		allowed       bool
	}{
		{"http://nas:8989", "http://nas:8989", true},
		{"http://nas:8989/arr/", "http://NAS:8989", true},
		{"nas:8989", "http://nas:8989/arr", true},
		{"HTTP://Nas:8989", "http://nas:8989", true},
		{"http://nas", "http://nas:80", true},
		{"nas", "http://nas", true},
		{"ws://nas:8989", "http://nas:8989", true},
		{"http://[fd00::1]:8989", "http://[fd00::1]:8989", true},
		{"http://nas:8989", "http://nas:9090", false},
		{"http://nas:8989", "http://nas", false},
		{"http://nas:8989", "http://other:8989", false},
		{"http://nas:8989", "http://nas.example.com:8989", false},
	} {
		_, err := arr.New(tc.server, client.APIKey("k"), client.WithPlainHTTPFor("http://first:1", tc.named))
		if tc.allowed && err != nil || !tc.allowed && !errors.Is(err, client.ErrPlainHTTP) {
			t.Errorf("New(%q) with plain http allowed for %q = %v, want allowed %t", tc.server, tc.named, err, tc.allowed)
		}
	}

	// naming a server allows nothing over https or on this machine that was not allowed already, and takes nothing away
	for _, server := range []string{"https://other", "http://localhost:8989"} {
		if _, err := arr.New(server, client.APIKey("k"), client.WithPlainHTTPFor("nas:8989")); err != nil {
			t.Errorf("New(%q) with plain http allowed for another = %v", server, err)
		}
	}

	// what is named has to be a plain http address, and one with a password in it is not repeated
	for _, named := range []string{"https://nas:8989", "", "ftp://nas", "http://", "http://admin:hunter22@nas:8989", "nas:port"} {
		_, err := arr.New("https://nas", client.APIKey("k"), client.WithPlainHTTPFor(named))
		if err == nil || errors.Is(err, client.ErrPlainHTTP) || !strings.Contains(err.Error(), "not a plain http address") || strings.Contains(err.Error(), "hunter22") {
			t.Errorf("plain http allowed for %q = %v, want New to refuse the name", named, err)
		}
	}

	following := client.Service{FollowRedirects: true}
	for to, allowed := range map[string]bool{"http://nas:8989/x": true, "http://nas:9090/x": false, "http://other:8989/x": false, "https://other/x": true} {
		carried := 0
		base := roundTripper(func(r *http.Request) (*http.Response, error) {
			carried++
			if carried == 1 {
				return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{to}}, Body: http.NoBody, Request: r}, nil
			}

			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
		})

		c, err := following.New("https://nas", client.APIKey("k"), client.WithTransport(base), client.WithPlainHTTPFor("http://nas:8989"))
		if err != nil {
			t.Fatal(err)
		}

		_, err = execute(t, c, get("/x"))
		if followed := err == nil && carried == 2; followed != allowed || !allowed && (!errors.Is(err, client.ErrPlainHTTP) || carried != 1) {
			t.Errorf("a redirect to %s = %v after %d requests, want followed %v", to, err, carried, allowed)
		}
	}
}

// A program asks the client's own rule of an address it reaches itself: whether it is plain on another machine, and whether it is one named.
func TestOverNetwork(t *testing.T) {
	t.Parallel()

	for address, over := range map[string]bool{
		"http://nas:8989": true, "ws://nas:8123/api/websocket": true, "http://192.168.1.10": true, "http://localhost.example.com": true,
		"https://nas:8989": false, "wss://nas:8123": false, "http://localhost:8989": false, "ws://127.0.0.1:6052": false, "ws://[::1]:6052": false, "http://ha.localhost": false,
	} {
		u, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		if got := client.OverNetwork(u); got != over {
			t.Errorf("OverNetwork(%s) = %t", address, got)
		}
	}

	socket, err := url.Parse("ws://nas:8123/api/websocket")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		named []string
		want  bool
	}{
		{[]string{"http://nas:8123"}, true},
		{[]string{"http://other:8123", "nas:8123"}, true},
		{[]string{"http://nas:8124", "http://nas"}, false},
		{[]string{"https://nas:8123", "not an address at all"}, false},
		{nil, false},
	} {
		if got := client.PlainHTTPFor(socket, tc.named...); got != tc.want {
			t.Errorf("PlainHTTPFor(%s, %q) = %t", socket, tc.named, got)
		}
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestParameterForms(t *testing.T) {
	t.Parallel()

	if got := client.EscapePath("addons/core mqtt/a%b?"); got != "addons/core%20mqtt/a%25b%3F" {
		t.Errorf("EscapePath = %q", got)
	}
	if got := client.CSV([]int{1, 2, 3}); got != "1,2,3" {
		t.Errorf("CSV = %q", got)
	}
	if got := client.DeepObject("o", map[string]string{"k": "v", "a": "b"}); len(got) != 2 || got[0] != [2]string{"o[a]", "b"} || got[1] != [2]string{"o[k]", "v"} {
		t.Errorf("DeepObject = %v", got)
	}
	if got := client.JSONObject(map[string]string{"k": "v"}); got != `{"k":"v"}` {
		t.Errorf("JSONObject = %q", got)
	}
	if got := client.JSONObject(map[string]func(){"k": nil}); got != "" {
		t.Errorf("JSONObject of what is not JSON = %q", got)
	}
}

// A date is read in any of its layouts, null and "" are zero, and one no
// layout reads is an error naming it and the layouts.
func TestParseTime(t *testing.T) {
	t.Parallel()

	layouts := []string{"2006-01-02T15:04:05.0000000Z07:00", time.RFC3339}
	for data, want := range map[string]string{`null`: "0001-01-01T00:00:00Z", `""`: "0001-01-01T00:00:00Z", `"2024-03-04T05:06:07.0000000Z"`: "2024-03-04T05:06:07Z", `"2024-03-04T05:06:07Z"`: "2024-03-04T05:06:07Z"} {
		got, err := client.ParseTime([]byte(data), layouts)
		if err != nil || got.Format(time.RFC3339) != want {
			t.Errorf("ParseTime(%s) = %v, %v, want %s", data, got, err, want)
		}
	}
	if _, err := client.ParseTime([]byte(`"04/03/2024"`), layouts); err == nil || !strings.Contains(err.Error(), `a date no layout reads: "04/03/2024" (layouts 2006-01-02T15:04:05.0000000Z07:00, 2006-01-02T15:04:05Z07:00)`) {
		t.Errorf("a date in no layout = %v", err)
	}
	var unread *client.UnreadDateError
	if _, err := client.ParseTime([]byte(`"04/03/2024"`), layouts); !errors.As(err, &unread) || unread.Text != "04/03/2024" {
		t.Errorf("a date in no layout is not an UnreadDateError with its text: %v", err)
	}
	for data, want := range map[string]int64{`null`: 0, `0`: 0, `""`: 0, `1709528767`: 1709528767, `"1709528767"`: 1709528767} {
		if got, err := client.ParseUnix([]byte(data)); err != nil || got != want {
			t.Errorf("ParseUnix(%s) = %d, %v, want %d", data, got, err, want)
		}
	}
	if _, err := client.ParseUnix([]byte(`"2024-03-04"`)); err == nil || !strings.Contains(err.Error(), "a date that is not a whole number of seconds or milliseconds") {
		t.Errorf("an epoch that is a date string = %v", err)
	}
	if _, err := client.ParseTime([]byte(`7`), layouts); err == nil || !strings.Contains(err.Error(), "a date that is not a string: 7") {
		t.Errorf("a number = %v", err)
	}
}

// A file is copied out with the body closed whatever happens, the writer's
// failure told from the server's, and read whole only up to a size.
func TestFileHelpers(t *testing.T) {
	t.Parallel()

	body := &closing{Reader: strings.NewReader("file bytes")}
	var out bytes.Buffer
	if n, err := client.Copy(&out, body); err != nil || n != 10 || out.String() != "file bytes" || !body.closed {
		t.Errorf("Copy = %d, %v, %q, closed %t", n, err, out.String(), body.closed)
	}

	body = &closing{Reader: strings.NewReader("file bytes")}
	var writeErr *client.WriteError
	if _, err := client.Copy(failing{}, body); !errors.As(err, &writeErr) || !strings.Contains(err.Error(), "writing the file: disk full") || !body.closed {
		t.Errorf("Copy to a failing writer = %v, closed %t", err, body.closed)
	}

	body = &closing{Reader: iotest.ErrReader(errors.New("connection reset"))}
	if _, err := client.Copy(&out, body); err == nil || !strings.Contains(err.Error(), "reading the file from the server: connection reset") || !body.closed {
		t.Errorf("Copy from a broken server = %v, closed %t", err, body.closed)
	}

	body = &closing{Reader: strings.NewReader("file bytes")}
	if data, err := client.ReadAtMost(body, 10); err != nil || string(data) != "file bytes" || !body.closed {
		t.Errorf("ReadAtMost at the size = %q, %v, closed %t", data, err, body.closed)
	}
	body = &closing{Reader: strings.NewReader("file bytes")}
	var tooLarge *client.TooLargeError
	if _, err := client.ReadAtMost(body, 9); !errors.As(err, &tooLarge) || tooLarge.Max != 9 || !strings.Contains(err.Error(), "the file is over 9 bytes") || !body.closed {
		t.Errorf("ReadAtMost over the size = %v, closed %t", err, body.closed)
	}
	if _, err := client.ReadAtMost(&closing{Reader: strings.NewReader("x")}, 0); err == nil || !strings.Contains(err.Error(), "more than 0 bytes") {
		t.Errorf("ReadAtMost of nothing = %v", err)
	}

	body = &closing{Reader: strings.NewReader("naïve export")}
	if start, total, err := client.ReadStart(body, 3); err != nil || string(start) != "na" || total != 13 || !body.closed {
		t.Errorf("ReadStart through a character = %q of %d, %v, closed %t", start, total, err, body.closed)
	}
	if start, total, err := client.ReadStart(&closing{Reader: strings.NewReader("short")}, 10); err != nil || string(start) != "short" || total != 5 {
		t.Errorf("ReadStart of all of it = %q of %d, %v", start, total, err)
	}

	for header, want := range map[string]string{`attachment; filename="backup.zip"`: "backup.zip", `attachment; filename*=UTF-8''na%C3%AFve.txt`: "naïve.txt", `inline`: "", ``: "", `garbage;;`: ""} {
		h := http.Header{}
		if header != "" {
			h.Set("Content-Disposition", header)
		}
		if got := client.Filename(h); got != want {
			t.Errorf("Filename(%q) = %q, want %q", header, got, want)
		}
	}
}

// closing is a body that remembers being closed.
type closing struct {
	io.Reader
	closed bool
}

func (c *closing) Close() error { c.closed = true; return nil }

// failing is a writer with no room.
type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// Every request sent is recorded when asked, answered or not.
func TestCalls(t *testing.T) {
	t.Parallel()

	var calls client.Calls
	c, _ := serve(t, arr, client.APIKey("k"), answer(http.StatusOK, `{}`), client.WithCalls(&calls))
	if _, err := execute(t, c, get("/api/v3/items")); err != nil {
		t.Fatal(err)
	}
	_, _ = execute(t, c, get("/api/v3/gone"))
	if got := calls.Seen(); len(got) != 2 || got[0] != (client.Call{Method: http.MethodGet, Path: "/api/v3/items"}) || got[1].Path != "/api/v3/gone" || got[0].Operation != "" {
		t.Errorf("Seen = %+v", got)
	}
}

// A secret the authorizer holds, or one named, is never repeated by an error: not in a status error's body or messages, not in the
// path of a refused request, not in a decode failure's preview.
func TestSecrets(t *testing.T) {
	t.Parallel()

	c, _ := serve(t, arr, client.APIKey("key-one"), answer(http.StatusForbidden, `{"message": "key-one and pass-two are not allowed"}`), client.WithSecrets("pass-two"))
	_, err := execute(t, c, get("/api/v3/items/key-one"))
	if err == nil || strings.Contains(err.Error(), "key-one") || strings.Contains(err.Error(), "pass-two") || !strings.Contains(err.Error(), "***") || !client.IsForbidden(err) {
		t.Errorf("a refusal = %v", err)
	}
	for _, m := range client.Messages(err) {
		if strings.Contains(m, "key-one") {
			t.Errorf("a message repeats the key: %q", m)
		}
	}

	c, _ = serve(t, arr, client.Bearer("token-two"), answer(http.StatusOK, `not json token-two`))
	resp, err := execute(t, c, get("/api/v3/items"))
	if err != nil {
		t.Fatal(err)
	}
	var into map[string]any
	if err := resp.Unmarshal(&into); err == nil || strings.Contains(err.Error(), "token-two") {
		t.Errorf("a decode failure = %v", err)
	}
}

// A service that says in the body whether a call worked has the failing values returned as an OutcomeError under a 200, with the
// server's own words and the service's; any other value, and an answer with no outcome, are answers.
func TestOutcome(t *testing.T) {
	t.Parallel()

	svc := client.Service{Name: "Dns", Outcome: &client.Outcome{Field: "status", Failures: map[string]string{"error": "the server refused the call", "invalid-token": "the token is not known"}, Message: "errorMessage"}}
	c, _ := serve(t, svc, client.Bearer("secret-1"), answer(http.StatusOK, `{"status": "invalid-token", "errorMessage": "token secret-1 expired"}`))
	resp, err := execute(t, c, get("/api/zones"))
	if resp == nil || client.OutcomeValue(err) != "invalid-token" || err.Error() != `GET /api/zones: the server answered invalid-token "the token is not known": token *** expired` {
		t.Errorf("a refused outcome = %v", err)
	}
	for _, body := range []string{`{"status": "ok", "response": {}}`, `{"other": 1}`, `[1, 2]`} {
		answered, _ := serve(t, svc, client.Bearer("t"), answer(http.StatusOK, body))
		if _, err := execute(t, answered, get("/api/zones")); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	if client.OutcomeValue(errors.New("other")) != "" {
		t.Error("another error has an outcome")
	}

	// the other fields named are kept, and said unless they only repeat the message
	svc.Outcome.Details = []string{"innerErrorMessage", "server", "missing"}
	c, _ = serve(t, svc, client.Bearer("t"), answer(http.StatusOK, `{"status": "error", "errorMessage": "No such zone.", "innerErrorMessage": "No such zone.", "server": "ns2.cluster.test"}`))
	_, err = execute(t, c, get("/api/zones/get"))
	refused, ok := errors.AsType[*client.OutcomeError](err)
	if !ok || refused.Details["server"] != "ns2.cluster.test" || refused.Details["innerErrorMessage"] != "No such zone." || len(refused.Details) != 2 {
		t.Fatalf("the details = %v", err)
	}
	if want := `GET /api/zones/get: the server answered error "the server refused the call": No such zone. (server: ns2.cluster.test)`; err.Error() != want {
		t.Errorf("%q, want %q", err, want)
	}

	// a service may word its refusals its own way, and they are still refusals
	svc.Outcome.Describe = func(e *client.OutcomeError) string {
		return strings.TrimPrefix(e.Path, "/api/") + ": " + e.Message + " (" + e.Details["server"] + ")"
	}
	c, _ = serve(t, svc, client.Bearer("t"), answer(http.StatusOK, `{"status": "error", "errorMessage": "No such zone.", "server": "ns2.cluster.test"}`))
	_, err = execute(t, c, get("/api/zones/get"))
	if client.OutcomeValue(err) != "error" || err.Error() != "zones/get: No such zone. (ns2.cluster.test)" {
		t.Errorf("a refusal the service words = %q", err)
	}
}

// A read refused for now is asked again with the service's tries, and answers once the server does; a write, or a refusal the service does
// not name, is not asked again.
func TestOutcomeAgain(t *testing.T) {
	t.Parallel()

	busy := `{"status": "error", "errorMessage": "Operation is not valid due to the current state of the object."}`
	svc := client.Service{Name: "Dns", Outcome: &client.Outcome{Field: "status", Failures: map[string]string{"error": "the server refused the call"}, Message: "errorMessage", Again: func(e *client.OutcomeError) bool {
		return strings.Contains(e.Message, "current state of the object")
	}}}
	// busy twice, then whole
	twice := func() http.HandlerFunc {
		var n atomic.Int32

		return func(w http.ResponseWriter, _ *http.Request) {
			if n.Add(1) <= 2 {
				_, _ = io.WriteString(w, busy)

				return
			}
			_, _ = io.WriteString(w, `{"status": "ok"}`)
		}
	}

	c, got := serve(t, svc, client.Bearer("t"), twice())
	if _, err := execute(t, c, get("/api/zones/records/get")); err != nil || len(got.requests) != 3 {
		t.Errorf("a read refused twice = %v after %d requests, want an answer after 3", err, len(got.requests))
	}

	post := get("/api/zones/records/add")
	post.HTTPMethod = http.MethodPost
	c, got = serve(t, svc, client.Bearer("t"), twice())
	if _, err := execute(t, c, post); client.OutcomeValue(err) != "error" || len(got.requests) != 1 {
		t.Errorf("a write refused = %v after %d requests, want the refusal after 1", err, len(got.requests))
	}

	c, got = serve(t, svc, client.Bearer("t"), answer(http.StatusOK, busy))
	if _, err := execute(t, c, get("/api/zones/records/get")); client.OutcomeValue(err) != "error" || len(got.requests) != httpc.DefaultTries {
		t.Errorf("a read refused every time = %v after %d requests, want the refusal after %d", err, len(got.requests), httpc.DefaultTries)
	}

	c, got = serve(t, svc, client.Bearer("t"), answer(http.StatusOK, `{"status": "error", "errorMessage": "No such zone."}`))
	if _, err := execute(t, c, get("/api/zones/get")); client.OutcomeValue(err) != "error" || len(got.requests) != 1 {
		t.Errorf("a refusal not named = %v after %d requests, want it after 1", err, len(got.requests))
	}
}

// upload is the options of an operation that takes an upload, as a generated one is.
type upload struct {
	note string
	file client.File
}

func (upload) ToHeaders() *client.Headers   { return &client.Headers{} }
func (upload) ToQuery() *client.QueryParams { return &client.QueryParams{} }

func (u upload) ToMultipart() *client.Parts {
	out := client.Parts{}
	if u.note != "" {
		out.Append("note", u.note)
	}
	if u.file.Content != nil {
		out.AppendFile("attachment", u.file)
	}

	return &out
}

// An upload goes as a multipart body the server reads back: text and files under their names, a file by the name and type it was given
// or the option's name and plain bytes, with the body's length when the file knows its own. Nothing set sends no body.
func TestUpload(t *testing.T) {
	t.Parallel()

	c, got := serve(t, arr, client.Bearer("t"), func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	send := func(u upload) (r *http.Request, body string) {
		t.Helper()

		if _, err := execute(t, c, client.RequestOptions{ExpectedStatusCodes: []int{http.StatusOK}, HTTPMethod: http.MethodPost, Path: "/assets", OptionsObject: u}); err != nil {
			t.Fatal(err)
		}
		got.Lock()
		defer got.Unlock()

		return got.requests[len(got.requests)-1], got.bodies[len(got.bodies)-1]
	}
	read := func(r *http.Request, body string) *multipart.Form {
		t.Helper()

		kind, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || kind != "multipart/form-data" {
			t.Fatalf("an upload went as %q: %v", r.Header.Get("Content-Type"), err)
		}
		form, err := multipart.NewReader(strings.NewReader(body), params["boundary"]).ReadForm(1 << 20)
		if err != nil {
			t.Fatal(err)
		}

		return form
	}
	content := func(f *multipart.FileHeader) string {
		t.Helper()

		file, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(file)
		if err != nil || file.Close() != nil {
			t.Fatal(err)
		}

		return string(b)
	}

	r, body := send(upload{note: "the minutes", file: client.File{Name: `notes "v2".txt`, Content: strings.NewReader("hello"), ContentType: "text/plain"}})
	form := read(r, body)
	if f := form.File["attachment"]; len(f) != 1 || f[0].Filename != `notes "v2".txt` || f[0].Header.Get("Content-Type") != "text/plain" || content(f[0]) != "hello" {
		t.Errorf("the file went as %+v", f)
	}
	if !slices.Equal(form.Value["note"], []string{"the minutes"}) || r.ContentLength != int64(len(body)) {
		t.Errorf("note = %q, length %d of %d", form.Value["note"], r.ContentLength, len(body))
	}

	// no name or type given, from a reader that does not know its length
	r, body = send(upload{file: client.File{Content: iotest.OneByteReader(strings.NewReader("bytes"))}})
	form = read(r, body)
	if f := form.File["attachment"]; len(f) != 1 || f[0].Filename != "attachment" || f[0].Header.Get("Content-Type") != "application/octet-stream" || content(f[0]) != "bytes" || r.ContentLength != -1 {
		t.Errorf("a bare file went as %+v, length %d", f, r.ContentLength)
	}

	// text alone
	r, body = send(upload{note: "only this"})
	if form = read(r, body); !slices.Equal(form.Value["note"], []string{"only this"}) || len(form.File) != 0 {
		t.Errorf("text alone went as %+v", form)
	}

	if r, body = send(upload{}); body != "" || r.Header.Get("Content-Type") != "" {
		t.Errorf("nothing set sent %q as %q", body, r.Header.Get("Content-Type"))
	}
}

// Text alone is held, so an upload of it turned away before it was acted on can be sent again; a file is read once, and cannot.
func TestUploadHeld(t *testing.T) {
	t.Parallel()

	c, _ := serve(t, arr, client.Bearer("t"), func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	for name, tc := range map[string]struct {
		options upload
		held    bool
	}{
		"text alone":  {upload{note: "kept"}, true},
		"with a file": {upload{note: "kept", file: client.File{Content: strings.NewReader("once")}}, false},
	} {
		req, err := c.NewRequest(t.Context(), client.RequestOptions{HTTPMethod: http.MethodPost, Path: "/login", OptionsObject: tc.options})
		if err != nil {
			t.Fatal(err)
		}
		if (req.GetBody != nil) != tc.held {
			t.Errorf("%s: held %t, want %t", name, req.GetBody != nil, tc.held)
		}
		if !tc.held {
			continue
		}

		first, _ := io.ReadAll(req.Body)
		again, err := req.GetBody()
		if err != nil {
			t.Fatal(err)
		}
		second, _ := io.ReadAll(again)
		if !bytes.Equal(first, second) || !bytes.Contains(second, []byte("kept")) {
			t.Errorf("%s: sent %q, then %q", name, first, second)
		}
	}
}

// A list's total is read from the header a server gives it in, and is 0 when there is none or it is no count.
func TestHeaderTotal(t *testing.T) {
	t.Parallel()

	for value, want := range map[string]int{"137": 137, "": 0, "many": 0, "-1": 0} {
		resp := &http.Response{Header: http.Header{}}
		resp.Header.Set("X-Total-Count", value)
		if got := client.HeaderTotal(resp, "x-total-count"); got != want {
			t.Errorf("a total of %q = %d, want %d", value, got, want)
		}
	}
	if got := client.HeaderTotal(nil, "X-Total-Count"); got != 0 {
		t.Errorf("no response = %d, want 0", got)
	}
}

// A download a service that answers 200 to everything refuses comes back as the refusal; a real file comes back whole, JSON or not.
func TestOutcomeFile(t *testing.T) {
	t.Parallel()

	svc := client.Service{Name: "Dns", Outcome: &client.Outcome{Field: "status", Failures: map[string]string{"error": "the server refused the call"}, Message: "errorMessage"}}
	sent := func(contentType, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", contentType)
			_, _ = io.WriteString(w, body)
		}
	}
	download := get("/api/zones/export")
	download.StreamResponse = true

	refusal := `{"server": "ns1", "status": "error", "errorMessage": "No such zone was found: missing.com"}`
	for _, tc := range []struct{ name, contentType, body, refused string }{
		{"a refusal", "application/json; charset=utf-8", refusal, "No such zone was found: missing.com"},
		{"a zone file", "text/plain", "$ORIGIN example.com.\n", ""},
		{"a file of JSON", "application/json", `{"status": "ok", "zones": []}`, ""},
		{"a refusal's words as text", "text/plain", refusal, ""},
		{"JSON too big to be a refusal", "application/json", `{"status": "error", "pad": "` + strings.Repeat("a", 70<<10) + `"}`, ""},
	} {
		c, _ := serve(t, svc, client.Bearer("t"), sent(tc.contentType, tc.body))
		resp, err := execute(t, c, download)
		if tc.refused != "" {
			if client.OutcomeValue(err) != "error" || !strings.Contains(err.Error(), tc.refused) || resp == nil {
				t.Errorf("%s = %v, want the refusal", tc.name, err)
			}

			continue
		}
		if err != nil {
			t.Errorf("%s = %v, want the file", tc.name, err)

			continue
		}
		got, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if string(got) != tc.body {
			t.Errorf("%s came back as %d bytes, want the %d sent", tc.name, len(got), len(tc.body))
		}
	}
}

// A server with a certificate of its own is spoken to when its fingerprint is the one given, and refused when it is not.
func TestWithTLS(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(answer(http.StatusOK, `{"Name": "a"}`))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(srv.Certificate().Raw)

	for fingerprint, ok := range map[string]bool{httpc.Fingerprint(sum[:]): true, httpc.Fingerprint(make([]byte, sha256.Size)): false} {
		config, err := httpc.Certificate{Fingerprint: fingerprint}.TLS()
		if err != nil {
			t.Fatal(err)
		}
		c, err := client.Service{Name: "Proxmox"}.New(srv.URL, client.PBSToken("root@pam!m:secret"), client.WithTLS(config), noWait)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := execute(t, c, get("/version")); (err == nil) != ok {
			t.Errorf("fingerprint %s: %v, want spoken to %t", fingerprint, err, ok)
		}
	}
}
