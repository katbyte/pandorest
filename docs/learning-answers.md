# Learning what a server answers

Some documents say what a call takes but not what it answers, so the answer comes out as `any`. Home Assistant's source never says, and ESPHome's answers are mostly a loose dictionary. Pandorest can learn those answers from a real server: a live run notes the shape of every answer it hears, and the import types each untyped answer from what was seen.

Only the shape is kept, never the values: which fields a record has, what kind of value each holds, and whether it was ever null or missing. The shapes are kept in a file beside the document, checked in, so regenerating needs no server and the file only changes when an answer does.

## Turning it on

```go
LearnAnswers: true,
AnswerRules: shapes.Rules{
	Keyed:        []string{"get_services", "get_services{}"},
	AnythingEnds: map[string][]string{"call_service": {".response"}},
	Records:      map[string][]string{"Area": {"config/area_registry/list []", "config/area_registry/create"}},
},
```

The file is `<name>-answers-<version>.json` beside the document (`AnswersPath`). Without `LearnAnswers` nothing changes.

## Noting answers

Give the sweep `Notes` and save them after the run:

```go
notes := cfg.AnswerNotes()
s := sweep.Sweep{Definitions: defs, Client: c, Notes: notes /* ... */}
s.Run(t)
if err := notes.Save(cfg.Path(cfg.AnswersPath(cfg.Version))); err != nil {
	t.Fatal(err)
}
```

The sweep notes every read it calls, whether or not the model reads the answer. An answer the server calls something other than JSON or text, such as a download, is noted as a file whatever is in it. A live suite with a connection of its own notes what it hears with `notes.Note("config/area_registry/list", answer)`, or `NoteFile` for an answer that is no JSON. `Save` merges into what the file already holds, and saves nothing after an answer it could not read or after `Fail`.

## What the import does

An answer is untyped when the document says nothing of what it holds: anything, a record of anything, or a list of those. Each such answer that was seen is typed from its shape:

```diff
-	Answer any
+	Answer []Area

+type Area struct {
+	Name    string  `json:"name"`
+	FloorId FloorID `json:"floor_id"`
+	Picture string  `json:"picture"`
```

- A field seen as null and as text is text that may be null.
- A field seen only as null, or a list seen only empty, borrows the kind the field of that name has everywhere else it was seen (`picture` above).
- A number seen only as 0 is one that may have a fraction, since 0 does not say. Seen once as a whole number, it is whole.
- A place seen as several kinds, or never as anything, stays `any`.
- A JSON-RPC answer is named for its method (`ConfigAreaRegistryListResult`), unless the document names it. An OpenAPI one is named as any other.
- An answer the document types is left as it says, whatever was seen, unless `LearnFields` is set.

## Fields a document leaves out

A document may describe a record and still leave out fields the server sends. With `LearnFields: true` beside `LearnAnswers`, each such record gains the fields that were seen, never required, in place of a workaround for each:

```diff
 type GetNodesAnswer struct {
 	// Number of available CPUs.
 	Maxcpu int `json:"maxcpu,omitempty"`
+
+	// Not in the document: a real server was seen to send it.
+	Maxdisk int `json:"maxdisk,omitempty"`
```

A field the document has is left as it says. A record that is a choice of others, or built from others, gains none. JSON-RPC records gain none either.

## Tests of your own

- A test that imports in a scratch copy of the repository copies the answers file beside the document. Without it the import warns that nothing is learned, and the copy comes out untyped.
- A test that reads the document itself, to check each workaround still finds its bug, reads it with `importer.LoadDocument`. It reads a JSON-RPC document with the answers in, as the import does; read without them, a workaround can look out of date.

## Rules

A place is the method answered, or its verb and path (`GET /api/states/{entity_id}`), then the way down: `.name` into a field, `[]` into a list's items and `{}` into the values of a record kept by key. The sweep's survey writes places the same way. An end is a group of methods by how it starts (`config/entity_registry/`) and how the place ends (`.options{}`), `""` being the answer itself.

| Rule | Says |
| --- | --- |
| `Keyed`, `KeyedEnds` | a record kept by key whatever its keys look like: one entry per domain, an entity's attributes |
| `FieldEnds` | a record of fields though a name in it reads like a key (a dot in it) |
| `AnythingEnds` | a place that holds whatever it is given, so no kind is noted however alike the ones seen were |
| `Records` | a record several places answer, by the name its type takes, so a field set in one answer and empty in another is the same field in both. Here a space comes before the way down (`config/area_registry/list []`), since a path has braces of its own. In an OpenAPI document, a name the document already has is that model, so an answer reuses it (`images` as `[]MediaCover`). A record joined with a place inside it holds itself, as a folder holds folders; a list of methods cannot say that, and its import fails |
| `KeyedAfter` | how many names make a record a list kept by key; 40 unless set |
| `NotField` | what a name no field has looks like; unless set, one with a dot, space, colon, slash or dash, one starting with a digit, or a 32-character id. A server whose keys have capitals and whose fields do not adds `A-Z`. For a Proxmox document `cfg.AnswerNotes()` leaves the dash out, since its fields have them (`shapes.DashedNotField`) |
| `Dates` | the layouts a text is a date in; RFC 3339 unless set |

A `Records` place whose method was never answered fails the import, so a record is not half joined.

## What it cannot do

It types only what it saw. A field never sent stays missing, and one only ever seen as null stays `any` unless a field of its name is typed elsewhere. A JSON-RPC query asked for one record or a count is not noted, since its method answers a list when asked plainly.
