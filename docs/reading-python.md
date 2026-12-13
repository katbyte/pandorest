# Reading Python source

Some servers publish no document of their API, or one that leaves things out, and the only full account is their Python source. Package `python` reads that source far enough for a repository to write its own document from it. Nothing is run, and it needs only Go.

It reads classes with their bases, keyword arguments, fields and decorators, the functions a module or class holds with their parameters and what they return, and the values given to names. A function's body and anything else is stepped over, read only far enough to know where it ends. Source that is not Python as far as it is read is an error naming the line.

```go
module, err := python.Parse(src)               // a file's statements
for _, class := range python.Classes(module) { // every class, however deep, in the order Python's ast.walk meets them
	for _, field := range class.Body {
		if field.Kind == python.StmtAnnotated { // name: annotation = value
			for _, e := range python.Walk(field.Annotation) {
				if python.NameOf(e) == "Secret" { /* ... */ }
			}
		}
	}
}

e, err := python.ParseExpr(`list["PoolEntry"] | None`) // one expression written as text
```

An expression is an `Expr` of a `Kind`: a name, an attribute, a call with its `Parts` and `Keywords`, a subscript, a list, set or dictionary, a string's text, a formatted string as written, or a constant with whether Python counts it as true. What only a running program could work out, such as a sum or a comprehension, is `ExprOther`, with what it holds in `Inside` so `Walk` still meets it.

For what `Parse` steps over, such as a call inside a function, `Tokenize` hands the file over as each statement's words. `Closing` finds the bracket that ends a call and `ParseTokens` reads the words between.

What the API is, a class that is a model or a function that is a command, stays with the repository: truenas-mcp and home-assistant-mcp each write that part over this reader.
