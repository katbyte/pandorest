# Configuring a service

Everything about a service is in its `config.Service`. Only the first four fields are required. Each field's doc comment in `config/config.go` is the reference; this page is the same material with examples.

## Documents and versions

Documents are named by version. `<dir>/<service>-openapi-<version>.json` imports into `<dir>/<service>-<version>/` beside it. The highest version present is the one imported and generated from.

The version is the release the document was taken from. For Emby and Jellyfin that is the document's own `info.version`. For Sonarr, Radarr and Prowlarr, whose documents say `3.0.0` or `1.0.0` whatever the release, it is not, so name the file by the release. The generated package declares both: `APIVersion` is the document's own and `DocumentVersion` the file's.

A service can generate a package for every version it vendors by saying where each goes in `Outputs`. Each package is independent, so a caller can be on one version and import the next beside it for what it needs. `-version` runs a command on one of them.

A JSON-RPC service (`Document: config.JSONRPCDocument`) vendors `<service>-methods-<version>.json` instead: the server's own list of its methods, as TrueNAS answers `core.get_methods`. A schema in it may carry a `format` as an OpenAPI one does, so `"format": "date-time"` makes a field a date with no workaround.

A Proxmox service (`Document: config.ProxmoxDocument`) vendors `<service>-apidoc-<version>.json`: the `apidoc.js` Proxmox Backup Server or Proxmox VE publishes, as it is or the tree of paths inside it. Its calls sit under `/api2/json`, so the service sets `PathPrefix` to that and `Naming` to `config.PathNaming`, `AnswerIn` to `data`, since every answer comes wrapped in one, and `Auth` to `PBSToken` or `PVEToken`. Proxmox VE writes a yes or no as 1 or 0, so its service sets `Flags` too. Its whole numbers are `int64`, since it gives none a size and a datastore's bytes do not fit an `int` on a 32-bit machine. A value it describes once for a run of keys, `net[n]` for `net0`, `net1`, is read as that run. A call it describes as one record for each kind of a thing, such as a storage's type, takes one record that holds every kind's values.

A Swagger 2.0 service (`Document: config.SwaggerDocument`) vendors `<service>-swagger-<version>.json`, the document as the server publishes it, as Forgejo does. Its calls sit under the document's `basePath`, so a service that names its calls by path sets `PathPrefix` to that. A list sent joined by spaces, tabs or pipes is refused, since pandorest cannot send one.

To refresh a document, vendor the new one beside the old, import it into its own definitions directory, read `diff -old <old dir> -new <new dir>`, and delete the old pair once the new one is in.

A repository that vendors its dependencies takes a new pandorest in this order: `go get` it, regenerate with `-mod=mod` (`go run -mod=mod ./sdk/pandorest generate`), then `go mod tidy` and `go mod vendor`. The other way round, the stale `vendor/` and the generated files' old imports each stop the other from building.

## The fields

| Field | Says |
|---|---|
| `Name` | the `-service` name, and the prefix of the document and definitions names |
| `Package`, `Output` | the generated package's name and directory, for a service generated from its highest version alone |
| `Outputs` | each document's version to its package directory (`"4.10.0.40": "sdk/emby/4.10.0.40"`). Every version listed must be vendored and every document listed. `Output` is then unused |
| `Document` | an OpenAPI document (the default), `config.SwaggerDocument`, `config.JSONRPCDocument` or `config.ProxmoxDocument`. For JSON-RPC each method is a call with its arguments in order, grouped by its namespace, and the generated `New` takes a `client.Caller` the repository writes over its connection. `Auth` then says nothing |
| `MethodSeparator`, `Ungrouped` | for JSON-RPC: what stands between a method's group and its name, `.` unless set (Home Assistant's is `/`), and the group a method with no group in its name is put in, its name left as the server says it (`get_states` in `core` is `c.Core.GetStates`). Without `Ungrouped` such a method is a group of its own |
| `IgnoreSpacing` | for JSON-RPC: two records that differ only in how the document spaces them are one (Home Assistant's list indents one record two ways); off, the second is numbered (`Device2`) |
| `ReadRole`, `Reads`, `NotReads` | for JSON-RPC: the role a method must allow to count as a read (TrueNAS's `READONLY_ADMIN`), the methods that are reads without it, and those that are not with it. Each name is held to the document |
| `TypedUnions` | a value that is one of several records becomes a type of its own that hands the record over as the member asked for, told apart by the field the records name themselves by; off, it is raw JSON. A record that only lists which record each value of a field means (a `discriminator` mapping with no `oneOf`) is such a choice too, where off it keeps its own fields |
| `MixedUnions` | the same for a value that is text, a number, true or false, a list or a map beside or instead of records (`AsString`, `AsList`), each kind once; off, it is raw JSON, or `any` from a JSON-RPC list |
| `Tuples` | a list of set length (`prefixItems`) is a record, one field per item, read from and written as the list; off, it is a list of anything |
| `Grouped`, `Packages`, `Module`, `ClientPackage` | the grouped layout (see [generated code](generated-code.md)): a package per tag, named for the tag unless `Packages` says otherwise (`"Package": "packages"`). The packages import one another under `Module`, read from `go.mod` when unset |
| `Auth` | the name of the base client's authorizer. The generated `New(baseURL, token)` calls `client.<Auth>(token)`: `APIKey` or `Bearer` on pandorest's own |
| `ClientService` | the name of a `client.Service` written by hand in the generated package, which the generated `New` makes its client from |
| `AnswerIn` | the member a server wraps every answer in (`data` on Proxmox): the generated `New` reads through it, and the generated tests answer inside it |
| `ClientImport` | the import path of a base client of the repository's own, in place of pandorest's |
| `Dir` | where the documents and definitions live; `api-defs` unless set |
| `Naming` | `PathNaming` names a method after its HTTP method and path; `OperationIDNaming` after its operationId |
| `PathPrefix`, `Words` | for path naming: a prefix left out of names (`/api/v3`), and the spelling of run-together segments (`episodefile` as `EpisodeFile`) |
| `TagSuffix` | trimmed from tags to make group names (`Service` on Emby) |
| `Paging`, `Pagings` | the query parameters and answer properties that make an operation a list, and whether it pages by start index or page number. A list gets `Complete` and `Each`. `Limit` may be empty where the server fixes the page size (TMDB), and `Items` where each answer names its list differently (Dockhand). `Pagings` are further shapes for a service whose lists do not all page alike. A service whose pages count from 0 says `FirstPage: new(0)` beside `ByPage`. One that gives the total in a response header names it in `TotalHeader` (Forgejo's `X-Total-Count`); its list may then be the whole answer, and a `Total` named beside it is the answer's own, which a `Window` reads on a list that sends no header |
| `KeepNull` | fields, as `Schema.property`, or every field of a record but its lists as `Schema.*`, held as pointers because their zero is not their absence: a number whose null is not 0 (season 0 is the specials), a string the server clears only when sent empty, a number in a record a request sends whose 0 has to go out (an elevation of 0), or a list with nulls among its items, held as `[]*string` |
| `ExtraKeys` | a record the document says takes keys beyond its named fields keeps them in `Extra`, read and written with the rest (a Home Assistant device trigger's `type`). Off, such a record holds its named fields alone |
| `FormFields` | a form body's fields are options sent in the body, a list joined by commas, so a password stays out of the web address. Off, a form body is the caller's raw bytes |
| `UploadFields` | a multipart body's parts are options, a file a `client.File`, and the client builds the body. Off, a multipart body is the caller's raw bytes. A body that names no file and takes parts it does not name, or that has a list of files, stays raw bytes either way |
| `LearnAnswers`, `AnswerRules` | an answer the document leaves untyped is typed from what a real server was seen to answer, kept in `<name>-answers-<version>.json` beside the document. The rules say which records are kept by key, which places hold anything, and which records several places answer. Off, such an answer stays `any`. See [Learning what a server answers](learning-answers.md) |
| `LearnFields` | with `LearnAnswers`, a record the document does describe also gains the fields a real server was seen to send that it leaves out, each never required. It is in [Learning what a server answers](learning-answers.md) |
| `SendNull` | in a record a request sends, a field the document says may be null is a `client.Nullable`, which is left out, null or a value, for a server that clears a value on null (Home Assistant). Off, such a field is held like any other and null cannot be sent |
| `WrittenWhole` | settings schemas read and written back whole, whose empty strings and zeros are sent rather than left out |
| `Settings` | the record a server keeps one of a thing's settings in, as the *arr keep an indexer's (`Field`). The package gets `FieldNamed`, `FieldText`, `FieldNumber` and `FieldNumbers` to read one by name, ignoring case and underscores, and `SetFields` to set them by name, each value made what its setting holds |
| `SendRequired` | a property the document requires is always sent |
| `SendEmptyLists` | in a record a request sends, a list the document requires is sent as `[]` when it holds nothing, for a server that refuses the record without it (UniFi Network). A list that may be null is left alone. Off, an empty list is left out, or sent as null with `SendRequired` |
| `PreferJSON` | a response that lists JSON beside another type answers JSON, not a file |
| `TextAnswers` | an answer labelled `text/plain` is short text read whole into a string and closed, not a file left open for the caller (Audiobookshelf answers `OK` to most writes). One declared `format: binary`, or by the `File` workaround, stays a file |
| `ExpectSameShape` | a status outside 2xx that answers the success shape is expected, not an error |
| `Dates`, `Days` | how the server writes a date-time and a date. `Send` is the layout a date goes out in (`config.Dates{Send: "2006-01-02T15:04:05.0000000Z07:00"}`), `Read` any others it is read in. Set, every such field and parameter is the package's `Time` or `Day`, left out when zero. A date no layout reads fails the decode naming it, or with `KeepUnread` is read as zero with its text kept. `client.DateObjectMillis` (`"$date"`) is the layout of a date written as `{"$date": milliseconds}`. A parameter wanting another layout is named in the service's own file with `SendDateAs` |
| `IDs`, `Plain` | the kinds of id the package tells apart, each a named type over int or string (`type SeriesID int`), so the compiler refuses a series id where an episode id goes. See [ids](#ids) |
| `InlineSingleOptions` | an operation with one query or header parameter takes it as an argument in place of the options struct |
| `Flags` | every yes or no in a record or an answer is a `client.Flag`, which reads `1` and `0` as well as `true` and `false`, for a server that writes them so (Proxmox VE). It works as a `bool` and is written as `true` or `false`. An option stays a plain `*bool` and is sent as `1` or `0`, since such a server refuses `true` in a query |
| `Int64` | every whole number the document gives no size is an `int64`, where it would be an `int`: for a server whose sizes and counts pass two billion, which an `int` cannot hold on a 32-bit machine. A Proxmox document's are so without it. A number the document sizes is as it says, and the options a list pages by stay an `int` |
| `OptionsByName` | each options struct gets `Names()` and `With(name, text)`, which set an option by the name it is sent as, from text, for a caller that holds names and text rather than Go fields |
| `Windows` | each list gets a `<Name>Window(ctx, ..., offset, limit)` beside its pagers: those results and the list's total, loading only the pages they are on |
| `OptionsFrom` | operations whose options can be made from another's, as `{"GetUsersByUserIdItems": "GetItems"}`: the other's options get `ForGetUsersByUserIdItems()`, copying every option the two share |
| `CopiesTo` | records that copy into a smaller one, as `{"LibraryItemExpanded": "LibraryItemMinified"}`: the bigger gets `ToLibraryItemMinified()`, copying every field they share and the records in them |
| `IsRead` | a service of calls gets `IsRead(method)` beside `Operations`: whether a call changes nothing, by its method's name |
| `Credential`, `NewDoc` | the generated `New` in the service's words: what its credential is called (`API key` names the parameter `apiKey` and words the refusal of an empty one), and its documentation |
| `Client` | the source of `client.go` in place of the default, for a service that wants a `New` of another shape. It declares no imports and may use the standard packages generated code does |
| `Notes` | a paragraph for the generated package's documentation |

A name the config gets wrong fails the import rather than doing nothing: a `KeepNull` field that is not a boolean, a string, a number that is nullable or sent, or a list of them, a `WrittenWhole` schema that is not there, a `Settings` record without a name, type, value and choices, a `Words` entry that is not its key's letters.

## Ids

A kind names the models it is the id of (`Of`). From those its base type and every bare path `{id}` are inferred: on any method of a path whose operations answer or take such a model, and on the paths under it. `Names` are the parameters and fields that always mean the kind. `In` names the places inference cannot settle, `Except` the places of a name that are something else there, and `Joined` the parameters that take several as one comma-joined string. A foreign id is a kind by `Base`.

`Shape` is a regular expression every value of the kind matches over its text (Emby's `^[0-9a-f]{32}$`). A method refuses a path parameter or an option without it before any request is sent, naming the value, where a server might answer a malformed id with a bare 500. `Example` is a value of the shape the generated tests send, required with it.

`Plain` names the id-looking parameters and fields left as they are on purpose. The import logs what each kind reached and the names no kind or `Plain` covers, which is the list the setting is written from. `importer.VerifyIDs` is the test a repository's file passes.

`int(id)` and `SeriesID(n)` convert one value, `client.IDs` and `client.StringIDs` a list.
