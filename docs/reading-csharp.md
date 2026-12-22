# Reading C# source

Some servers publish no document of their API, and the only full account is their C# source. Package `csharp` reads that source far enough for a repository to write its own document from it. Nothing is run, and it needs only Go.

It reads a whole file: the types it declares with their fields, properties, methods and enum values, and each method's body as statements and expressions. Of an `#if` and its `#else`, the first branch not written `#if false` is kept. Source it cannot read is an error naming the line.

```go
file, err := csharp.Parse(src)
for _, t := range file.AllTypes() { // every type, nested ones too
	m := t.Method("ListZones")
	if m == nil {
		continue
	}

	for _, call := range csharp.Calls(m.Body) { // every call in order, those inside lambdas too
		switch csharp.NameOf(call) {
		case "request.GetQueryOrForm": // a parameter, named by its first argument
		case "jsonWriter.WriteNumber": // a field of the answer
		}
	}
}

e, err := csharp.ParseExpr(`request.GetQueryOrForm("zonesPerPage", int.Parse, 10)`) // one expression written as text
```

A statement is a `Stmt` of a `Kind`, such as an if, a switch or a foreach, holding the statements under it, so `Walk` can follow an answer through its branches and loops. An expression is an `Expr`: a name, a member, a call with its arguments, a lambda with its body, `new`, a cast, a switch expression and the rest. A pattern after `is` or `case` is kept as its words, and as an expression too where it reads as one, such as `case RecordType.A`.

## A whole source tree

`csharp.Load(dir)` reads every `.cs` file under a directory into a `Source`, for the questions one file cannot answer. A file it cannot read is noted in `Unreadable()` and the rest are read.

```go
src, err := csharp.Load(os.DirFS("vendor/Server"))

service := src.Type("WebService")                // the one type of that name, nil for none or several
for _, part := range src.Parts(service) {}       // a class split over files, each part in its own File
bases := src.Bases(service)                      // itself and every class it derives from, nearest first
typ, in := src.MemberType(service, "_zones")     // a field or property, through the bases, and the part declaring it
for _, found := range src.Methods("ListZones") {} // every method of a name, with the type it is in
```

Beside it are the small facts a reader keeps needing:

- **Type names as written:** `TypeName` (`List` of `List<int>`), `ElementOf` (what a list, array or dictionary holds), `TypeArgs`, and `BuiltIn` for .NET's own members, such as a list's `Count` or a pair's `Key`.
- **Methods and calls:** `m.Abstract()`, `m.Takes(n)`, `Callee(call)` for a call's name and what it is called on, and `LastName`.
- **Statements:** `Mentions`, `Assigns` and `Returns`, and `Constant` for a value known without running the code.

What the API is, which call is a route and which writes the answer, stays with the repository that reads it.
