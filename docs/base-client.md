# The base client

Generated code sends every request through the `client` package, after go-azure-sdk's `sdk/client`. It is built on [go-kt](https://github.com/katbyte/go-kt)'s `httpc`: a read is asked again for a dropped connection or a gateway's answer and a write is sent once, an answer is read whole up to a limit, and every exchange is traced to a logger when one is handed in, with the credentials hidden.

## What a call asks for

A call asks for what its operation is documented to answer. One that answers JSON, or nothing, sends `Accept: application/json`. One that answers a file or an event stream asks for that type first and JSON after it, because some servers choose their answer by the header. Where the choice is the caller's, call by call, a workaround gives the operation an `Accept` option.

## What is one service's own

What is common to every service is in the package. What is one service's own about being talked to is a `client.Service`, which the repository writes by hand in a file beside the generated ones and names in its config (`ClientService`). The file has no generated header, so `generate` never writes or removes it.

```go
// sdk/radarr/service.go
package radarr

// service is what is Radarr's own about being talked to.
var service = client.Service{
	Name:           "Radarr",
	UserAgent:      "radarr-mcp/" + version.Version,
	Example:        "nas:7878",
	RedirectAdvice: "set the server url to the address Radarr itself answers on, with its URL base if it has one",
	Messages:       errorMessages, // what Radarr said went wrong, read out of its error body
	Note:           note,          // what a 401 means here, and a 404 that is not JSON
}
```

| A service says | Without it |
|---|---|
| `Name`, `UserAgent`, `Example` | "the server", Go's user agent, no example address beside a refused url |
| `SecretHeaders`, `SecretNames` | `Authorization` and `X-Api-Key` are hidden from a trace, and what httpc hides unasked |
| `FollowRedirects`, `RedirectAdvice`, `WebPageAdvice` | a redirect no operation documents is refused |
| `Timeout`, `HeaderWait`, `MaxResponse` | two minutes for a request, all of it for the server to start answering, 64 MiB held |
| `Retry` | httpc's rule: a read, three times, for a dropped connection or a 502, 503 or 504 |
| `Messages`, `Note` | an error shows the start of what the server sent |
| `SendDateAs` | every date parameter goes out in the service's first layout |
| `Outcome` | a 200 is an answer, whatever its body says |
| `AnswerIn` | an answer is read as it is, not from inside a wrapper such as Proxmox's `data` |
| `BareAnswers` | an answer without the `AnswerIn` wrapper is an error |

## New and the credential

The generated `New(baseURL, token, opts...)` wraps the token in the authorizer `Auth` names (`client.APIKey` for a key in `X-Api-Key`, `client.Bearer` for a bearer token, `client.PBSToken` and `client.PVEToken` for a Proxmox API token) and passes the options on. `client.WithLog`, `WithTransport`, `WithTLS`, `WithRetry`, `WithCookies`, `WithUserAgent`, `WithPlainHTTP` and `WithPlainHTTPFor` are what the application using the package decides. `client.WithUserAgent("pbs-exporter/1.2.0")` sends a program's own name in place of the package's, so the server's log says who called. `client.WithTLS(config)` with `httpc.Certificate{Fingerprint: "AB:CD:…"}.TLS()` trusts a server with a certificate of its own, as Proxmox has. A service that calls its credential something else says so with `Credential` (`"API key"` makes it `New(baseURL, apiKey, opts...)`), and words New's documentation with `NewDoc`. One that takes its credential in a way of its own writes the authorizer in the same file and gives its config a `Client` source whose `New` uses it.

A program acting as another account for some calls makes a client for it with `c.Client.As(authorizer)`, which shares the connection.

A server url that is plain `http` is refused, since the credential would cross the network unhidden. A server on this machine (`localhost`, `127.0.0.1`, `::1`) is let through, `client.WithPlainHTTP()` allows any other, and `client.WithPlainHTTPFor("http://nas:8989")` allows only the servers it names, by host and port. The refusal is `client.ErrPlainHTTP` to `errors.Is`, so a program can add the name of its own switch. A redirect from `https` down to plain `http` is refused the same way. A program that opens a connection of its own, such as a websocket, keeps the same rule with `client.OverNetwork(u)` and `client.PlainHTTPFor(u, addresses...)`.

A value the client must never repeat is kept out of every error it makes: the credential, and any more named with `client.WithSecrets`, read `***` wherever they would appear. A value shorter than six characters is left as it is. The generated `TestNew` proves it on a refusal that echoes the token.

## Redirects

What happens to a redirect is the document's to say, operation by operation:

| The operation documents | A redirect is |
|---|---|
| no redirect | refused with the service's advice, or followed if the service sets `FollowRedirects` |
| a redirect and no 2xx (a login that sends its caller on) | the answer: handed back unfollowed |
| a redirect beside a 2xx | on the way to the answer: followed, the credentials staying on the server's host |

A call made with `client.HandBackRedirects(ctx)` follows none, for a download that may send its caller to a `magnet:` link: the redirect is its error, and `client.RedirectTo(err)` says where it points.

## Errors

An error for an undocumented status is a `*client.StatusError`, with the server's words kept apart as `Messages`. `client.StatusCode` and `Messages` read one out of an error, and `IsNotFound`, `IsUnauthorized`, `IsForbidden`, `IsBadRequest` (400 or 422), `IsConflict`, `IsTooManyRequests` and `IsServerError` say which it is. The types package of a grouped layout offers each under its own name. `client.ErrorBody[T](err)` reads the whole body as a type of the caller's own, and `client.MessagesIn("error", "message")` is a `Messages` for a server that says what went wrong in members of those names, in each record of a list, or in short plain text.

A service that answers 200 to everything and says in the body whether the call worked declares `Outcome` in its own file. Such a call returns a `*client.OutcomeError` with the answer still decoded, and `client.OutcomeValue(err)` is the value to branch on. Its `Details` names other fields of a refusal to keep, such as a cause or which server answered, read from the error's `Details`. Its `Describe` words the error the service's own way, for users who already know its words. Its `Again` names the refusals of a read worth asking again, such as one the server gives while busy changing what is read; the read is sent again with the service's `Retry` tries and waits, and a write never is. A download whose answer is a small JSON refusal returns that error, not the refusal as the file.

## Calls

A JSON-RPC package has no base client. Its `New` takes a `client.Caller`, which the repository writes over its connection: `Call(ctx, method, params, into)` sends the method and its arguments and decodes the answer. A refusal is a `*client.CallError` carrying the server's code, message, error number and name, reason and whatever more it attached. `client.CallErrorOf` reads it out of an error, `client.IsRefusedCall` tells a refusal from a connection that failed, and `client.CallParams` trims the arguments a method leaves off the end.

A method whose answer is a file, or that takes files beside its arguments, needs more of the connection: `client.Downloader` runs the method and writes the file to a writer, and `client.Uploader` sends the files with the call and decodes what the method answers. How the file travels is the connection's own. A connection that offers neither fails such a call with `client.ErrCannotCarryFiles`.

## A value the server hides

A server that shows a secret only to some callers sends the rest a placeholder, `********`, in its place whatever the field's type, so a number or a record arrives as text and the whole answer fails to read. A field the `NamedTypes` workaround holds as `client.Secret[T]` reads either: `Value` is the value and `Hidden` says the placeholder came. Written back, a hidden value goes out as the placeholder it came as. Printed, by itself or inside a record, it shows `***`, so a record logged by mistake gives nothing away.

## An answer read raw

A JSON answer is read whole, then let go once it is decoded into `Answer`, so a large one is not held twice. Text is short, and kept. A caller that also reads `HttpResponse.Body` passes `client.KeepAnswers(ctx)`, as the sweep does; without it, that read fails and says so. One that wants only a few fields of a big answer passes `client.AnswerInto(ctx, &own)`, which reads the answer into its own record and leaves `Answer` empty. `client.Record(c.GetMovie(ctx, id))` is the record a call answered, or its error, and `client.ReadStart(body, n)` the start of a file answer and its whole length.

## A long list

A list of big records at the top of an answer, or in a field of the record that is the answer, is counted before it is read and made that size, so it is not copied over and over as it grows. Ten thousand sparse Emby items read in a quarter of the memory and half the time.

A very big list can be read as it arrives, so its text is never held whole. Pass `client.ListInto(ctx, &items)` to fill your own slice, or `client.EachItem(ctx, func(item T) error {…})` to handle one item at a time and keep none. For a list inside a record, name where it sits: `client.ListInto(ctx, &items, "Items")`. The rest of the answer is still read into `Answer`, with the list left empty. A 105 MB list of 20,000 records peaks at 197 MB rather than 374 MB, at twice the time, so use it only where a list is big. It is for a list answered at once, not one read page by page, and not with `KeepAnswers`.

A JSON-RPC connection decodes its own answers, so it asks for the same: `client.ReadAnswer(data, into)` in place of `json.Unmarshal`, or `client.ReadWhatFits`. An answer comes inside an envelope, and reading the envelope's `result` as a `json.RawMessage` copies it whole. `client.Member(frame, "result")` hands over that part of the frame uncopied; decode the envelope's other fields first, which refuses a frame that is not JSON.

## A value of the wrong kind

One value the model types wrongly (a record where it has text) fails the whole answer. A client made with `client.WithMisfits(report)` reads the answer without that value instead and tells `report` which places it left out, to log. A JSON-RPC connection does the same by decoding with `client.ReadWhatFits(data, into)` in place of `json.Unmarshal`. Leave both off in a sweep, so the model gets fixed.

## A field sent as null

A server that clears a value when it is sent null needs a field that can say so. A service that sets `SendNull` holds such fields as `client.Nullable[T]`: the zero is left out, `client.Null[T]()` is null and `client.NullableOf(v)` is a value, its zero included; `client.NullIfZero(v)` is null for the zero and a value otherwise. Read back, `Get()` hands over the value and whether there is one, `Value()` the value or the zero, and `IsNull()` says the server sent null.

## A base client of the repository's own

A repository can keep a base client of its own and name it in `ClientImport`. Generated code calls `New(baseURL, authorizer, ...Option)`, `RequestOptions`, `NewRequest`, `Marshal`, `SetBody`, `Execute`, `Response.Unmarshal`, `Headers` and `QueryParams` with `Append`, `File` and `Parts` with `Append` and `AppendFile`, `HeaderTotal`, `HeaderCount`, `Page`, `WindowByNumber` and `WindowByIndex`, `SetNumber`, `SetBool`, `SetWhole`, `SetTexts` and `SetWholes`, `Flag`, `OneOrZero`, `Integer`, `Decimal`, `Numbered`, `MarshalNumbered` and `UnmarshalNumbered`, `CSV`, `JSONObject`, `DeepObject`, `DefaultPageSize` and `StatusCode`. Its tests set `HTTPClient` and read `BaseURL`.
