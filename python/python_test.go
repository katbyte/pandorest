package python

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// show writes an expression out as it was read, so a test can say what it wants in a line: a constant in <>, a formatted string with an f before
// it, and anything read only to be stepped over as ? with what it holds.
func show(e *Expr) string {
	if e == nil {
		return "nil"
	}

	all := func(list []*Expr) string {
		shown := make([]string, 0, len(list))
		for _, item := range list {
			shown = append(shown, show(item))
		}

		return strings.Join(shown, ", ")
	}

	switch e.Kind {
	case ExprName:
		return e.Name
	case ExprAttribute:
		return show(e.Of) + "." + e.Name
	case ExprSubscript:
		return show(e.Of) + "[" + all(e.Parts) + "]"
	case ExprCall:
		arguments := make([]string, 0, len(e.Parts)+len(e.Keywords))
		for _, part := range e.Parts {
			arguments = append(arguments, show(part))
		}
		for _, k := range e.Keywords {
			arguments = append(arguments, cmpOr(k.Name+"=", "=", "**")+show(k.Value))
		}

		return show(e.Of) + "(" + strings.Join(arguments, ", ") + ")"
	case ExprOr:
		return show(e.Parts[0]) + " | " + show(e.Parts[1])
	case ExprTuple:
		return "(" + all(e.Parts) + ")"
	case ExprText:
		return strconv.Quote(e.Text)
	case ExprConstant:
		return "<" + e.Written + ">"
	case ExprList:
		return "[" + all(e.Inside) + "]"
	case ExprSet:
		return "set{" + all(e.Inside) + "}"
	case ExprDict:
		return "{" + all(e.Inside) + "}"
	case ExprPair:
		return show(e.Parts[0]) + ": " + show(e.Parts[1])
	case ExprSpread:
		return "**" + show(e.Of)
	case ExprFormatted:
		return "f" + strconv.Quote(e.Text)
	default:
		return "?(" + all(e.Inside) + ")"
	}
}

// shown writes each of a list of expressions out with this before it.
func shown(before string, list []*Expr) string {
	var out strings.Builder
	for _, e := range list {
		out.WriteString(before + show(e))
	}

	return out.String()
}

// cmpOr is the other text when the first is the one that means nothing was given.
func cmpOr(text, nothing, other string) string {
	if text == nothing {
		return other
	}

	return text
}

// signature writes a function's parameters out as they were read, each marked by how it is given (pos for by position alone, kw for by name
// alone, * and ** for what is left over), then what it returns.
func signature(s *Stmt) string {
	params := make([]string, 0, len(s.Params))
	for _, p := range s.Params {
		param := []string{"", "pos ", "kw ", "*", "**"}[p.Kind] + p.Name
		if p.Annotation != nil {
			param += ": " + show(p.Annotation)
		}
		if p.Default != nil {
			param += " = " + show(p.Default)
		}
		params = append(params, param)
	}
	out := "(" + strings.Join(params, ", ") + ")"
	if s.Returns != nil {
		out += " -> " + show(s.Returns)
	}

	return out
}

// outline writes statements out a line each, with the line of the file each starts on, and what each holds indented under it.
func outline(statements []*Stmt, indent string) []string {
	var out []string
	for _, s := range statements {
		row := fmt.Sprintf("%s%d ", indent, s.Line)
		switch s.Kind {
		case StmtClass:
			keywords := make([]string, 0, len(s.Keywords))
			for _, k := range s.Keywords {
				keywords = append(keywords, " <- "+cmpOr(k.Name+"=", "=", "**")+show(k.Value))
			}
			row += "class " + s.Name + shown(" <- ", s.Bases) + strings.Join(keywords, "")
		case StmtDef:
			row += "def " + s.Name + signature(s)
		case StmtAssign:
			row += fmt.Sprintf("%s =%d %s", cmpOr(s.Name, "", "?"), s.Targets, show(s.Value))
		case StmtAnnotated:
			row += s.Name + ": " + show(s.Annotation)
			if s.Value != nil {
				row += " = " + show(s.Value)
			}
		case StmtBlock:
			row += "block"
		default:
			row += "other"
		}
		out = append(out, row+shown(" @", s.Decorators))

		out = append(out, outline(s.Body, indent+"  ")...)
		for i, held := range [][]*Stmt{s.Handlers, s.Else, s.Final} {
			if len(held) > 0 {
				out = append(out, indent+" "+[]string{"except", "else", "finally"}[i])
				out = append(out, outline(held, indent+"  ")...)
			}
		}
	}

	return out
}

// The order classes are met in decides which of two declarations of one method wins, so it is the order Python's own walk meets them in: all
// those of one depth before any deeper, where an elif, an except and a case are each a level deeper than the block they belong to. The order
// wanted is what Python printed for the same source.
func TestClasses(t *testing.T) {
	t.Parallel()

	module, err := Parse(`
class A:
    class B:
        class C: pass
if x:
    class D: pass
elif y:
    class E: pass
try:
    pass
except Exception:
    class F: pass
finally:
    class G: pass
for i in z:
    pass
else:
    class I: pass
match v:
    case 1:
        class J: pass
class H: pass
`)
	if err != nil {
		t.Fatal(err)
	}

	classes := Classes(module)
	met := make([]string, 0, len(classes))
	for _, class := range classes {
		met = append(met, class.Name)
	}
	if want := []string{"A", "H", "B", "D", "G", "I", "C", "E", "F", "J"}; !slices.Equal(met, want) {
		t.Errorf("the classes are met in the order %v; Python meets them in the order %v", met, want)
	}
}

// A file that is not Python as far as it is read is an error that says where, not a reading that leaves something out.
func TestNotPython(t *testing.T) {
	t.Parallel()

	for src, want := range map[string]string{
		"x = 1\ny = \"never ends\n":            "line 2: a string that runs off the end of its line",
		"x = (1,\n2\n":                         "a bracket that is never closed",
		"x = 1\n  y = 2\n":                     "line 2: indented where no block was started",
		"class A:\n    x: = 3\n":               "line 2",
		"@decorated\nx = 1\n":                  "line 2: decorators with no class or function after them",
		"class A:\n    x: f\"{y\n":             "line 2",
		"x = 1 ? 2\n":                          "line 1: '?' is not Python",
		"class A:\nx = 1\n":                    "line 1: a block with nothing in it",
		"class A(Base):\n    x: list[int\n]\n": "",
	} {
		_, err := Parse(src)
		switch {
		case want == "" && err != nil:
			t.Errorf("reading %q: %v", src, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("reading %q fails with %v; want %q", src, err, want)
		}
	}

	if _, err := ParseExpr("a\nb"); err == nil {
		t.Error("two statements were read as one expression")
	}
}

// A file is read for its classes, functions and the values given to names, however the rest of it is written: strings that hold quotes, braces
// and values of their own, lines carried on to the next, names Python keeps for itself only at the start of a statement, and code that is only
// stepped over.
func TestParse(t *testing.T) {
	t.Parallel()

	module, err := Parse(`"""A docstring with "quotes", a brace { and a ''' inside."""
from typing import Annotated, Generic, TypeAlias

width = 10
banner = f"{'}'} {width:{width}.{width}} {{literal}} {settings["name"]!r:>10} \N{BULLET}"
raw = rb'\'' + b"\x00"
handler = lambda x=1, *a, **k: x
left = right = Secret[str]
first, second = pair
Password: TypeAlias = Annotated[Secret[str], Field(description="a password")]
Later = "list[Credentials]"


class Credentials(Base, mixins.Keyed, Generic[T], metaclass=Meta):
    """What a login takes."""
    type: Literal["password"] = "password"
    match: int = 0
    case: str
    pass_: Annotated[Secret[str], Field(alias="pass")]
    api_key: Secret[str] = Field(default="", alias="apiKey")
    keys: list[Secret[str]] = \
        []

    def check(self):
        match self.type:
            case "password" if self.pass_:
                return {"a": 1, **self.extra}
        return [k for k in self.keys if k]


@single_argument_args("credentials")
@final
class LoginArgs(Credentials): pass

if DEBUG:
    level = 1
elif QUIET:
    level = 2
else:
    level = 3
try:
    import fast
except ImportError:
    fast = None
else:
    quick = True
finally:
    done = True
`)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		`1 other`,
		`2 other`,
		`4 width =1 <10>`,
		`5 banner =1 f"{'}'} {width:{width}.{width}} {{literal}} {settings[\"name\"]!r:>10} \\N{BULLET}"`,
		`6 raw =1 ?(<>, <>)`,
		`7 handler =1 ?(x)`,
		`8 left =2 Secret[str]`,
		`9 ? =1 pair`,
		`10 Password: TypeAlias = Annotated[(Secret[str], Field(description="a password"))]`,
		`11 Later =1 "list[Credentials]"`,
		`14 class Credentials <- Base <- mixins.Keyed <- Generic[T] <- metaclass=Meta`,
		`  15 other`,
		`  16 type: Literal["password"] = "password"`,
		`  17 match: int = <0>`,
		`  18 case: str`,
		`  19 pass_: Annotated[(Secret[str], Field(alias="pass"))]`,
		`  20 api_key: Secret[str] = Field(default="", alias="apiKey")`,
		`  21 keys: list[Secret[str]] = []`,
		`  24 def check(self)`,
		`    25 block`,
		`      26 block`,
		`        27 other`,
		`    28 other`,
		`33 class LoginArgs <- Credentials @single_argument_args("credentials") @final`,
		`  33 other`,
		`35 block`,
		`  36 other`,
		` else`,
		`  37 block`,
		`    38 other`,
		`   else`,
		`    40 other`,
		`41 block`,
		`  42 other`,
		` except`,
		`  43 block`,
		`    44 other`,
		` else`,
		`  46 other`,
		` finally`,
		`  48 other`,
	}
	if got := outline(module, ""); !slices.Equal(got, want) {
		t.Errorf("the file was read as\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A function's parameters are read with how each is given, its annotation and its default, and a class's keyword arguments beside its bases:
// ESPHome's Device Builder declares what a command takes as the parameters of the function that runs it.
func TestSignatures(t *testing.T) {
	t.Parallel()

	module, err := Parse(`@api_command("devices/update_config")
async def update_config(self, *, configuration: str, content: str, expected: str | None = None, **kwargs: Any) -> None: ...

def mixed(a, b=2, /, c: int = 3, *args: str, d, e=lambda x=1: x, **kw) -> tuple[str, ...]:
    def inner(x: int) -> int: return x

def generic[T](
    first: T,
    second: list[T] = [],
):
    pass

class Options(TypedDict, *more, total=False, **extra):
    def none(): pass
`)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		`2 def update_config(self, kw configuration: str, kw content: str, kw expected: str | <None> = <None>, **kwargs: Any) -> <None> @api_command("devices/update_config")`,
		`  2 other`,
		`4 def mixed(pos a, pos b = <2>, c: int = <3>, *args: str, kw d, kw e = ?(x), **kw) -> tuple[(str, <>)]`,
		`  5 def inner(x: int) -> int`,
		`    5 other`,
		`7 def generic(first: T, second: list[T] = [])`,
		`  11 other`,
		`13 class Options <- TypedDict <- total=<False> <- **extra`,
		`  14 def none()`,
		`    14 other`,
	}
	if got := outline(module, ""); !slices.Equal(got, want) {
		t.Errorf("the file was read as\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	for _, src := range []string{"def f:\n    pass\n", "def f(1): pass\n", "def f(a b): pass\n", "def f(**): pass\n"} {
		if _, err := Parse(src); err == nil {
			t.Errorf("%q was read as Python", src)
		}
	}
}

// An expression is read into what an API is written with: names, calls, subscripts, the lists and dictionaries a schema is spelled out in, and
// strings joined as Python joins them. What only a running program could work out is kept as something stepped over.
func TestParseExpr(t *testing.T) {
	t.Parallel()

	for src, want := range map[string]string{
		`list[Wrapped[str]] | None`:           `list[Wrapped[str]] | <None>`,
		`x.y(1, *rest, key=a.b, **more)[0].z`: `x.y(<1>, ?(rest), key=a.b, **more)[<0>].z`,
		`dict[str, int]`:                      `dict[(str, int)]`,
		`a, b`:                                `(a, b)`,
		`(a,)`:                                `(a)`,
		`()`:                                  `()`,
		`[1, "a", NAME]`:                      `[<1>, "a", NAME]`,
		`{"a", "b"}`:                          `set{"a", "b"}`,
		`{"a": 1, **more, KEY: [2.5]}`:        `{"a": <1>, **more, KEY: [<2.5>]}`,
		`{}`:                                  `{}`,
		`{vol.Required("type"): "x", vol.Optional(ID): str}`: `{vol.Required("type"): "x", vol.Optional(ID): str}`,
		`"a" 'b' """c"""`:            `"abc"`,
		`r"\d" "\t\\"`:               `"\\d\t\\"`,
		`f"{DOMAIN}/list"`:           `f"{DOMAIN}/list"`,
		`"api/" f"{DOMAIN}" "/{id}"`: `f"api/{DOMAIN}/{{id}}"`,
		`t"{name}"`:                  `?()`,
		`[k for k in keys if k]`:     `?(?(k, k, keys, k))`,
		`a if b else c`:              `?(a, b, c)`,
		`lambda x=1, *a: x`:          `?(x)`,
		`x[1:2]`:                     `x[?(<1>, <2>)]`,
		`-1`:                         `?(<1>)`,
		`not a and b`:                `?(?(a), b)`,
	} {
		e, err := ParseExpr(src)
		if err != nil {
			t.Errorf("reading %s: %v", src, err)

			continue
		}
		if got := show(e); got != want {
			t.Errorf("%s was read as %s, want %s", src, got, want)
		}
	}

	for src, truthy := range map[string]bool{`1`: true, `0`: false, `0.0`: false, `0x0`: false, `0xE`: true, `0e5`: false, `1e3`: true, `0b0`: false, `1_000`: true, `True`: true, `False`: false, `None`: false, `...`: true, `b""`: false, `b"x"`: true} {
		e, err := ParseExpr(src)
		if err != nil {
			t.Errorf("reading %s: %v", src, err)

			continue
		}
		if e.Kind != ExprConstant || e.Truthy != truthy {
			t.Errorf("%s was read as %s that counts as %t, want a constant that counts as %t", src, show(e), e.Truthy, truthy)
		}
	}

	if name := NameOf(&Expr{Kind: ExprText, Text: "x"}); name != "" {
		t.Errorf("a string was named %q", name)
	}
	for src, want := range map[string]string{`websocket_api.websocket_command`: "websocket_command", `callback`: "callback", `f()`: ""} {
		e, err := ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		if got := NameOf(e); got != want {
			t.Errorf("%s is named %q, want %q", src, got, want)
		}
	}
}

// Walk meets everything an expression holds, itself first and each depth before the next, as Python's own walk does.
func TestWalk(t *testing.T) {
	t.Parallel()

	e, err := ParseExpr(`f(a.b, k=[c, d])[e]`)
	if err != nil {
		t.Fatal(err)
	}

	walked := Walk(e)
	met := make([]string, 0, len(walked))
	for _, inner := range walked {
		met = append(met, show(inner))
	}
	if want := []string{`f(a.b, k=[c, d])[e]`, `f(a.b, k=[c, d])`, `e`, `f`, `a.b`, `[c, d]`, `a`, `c`, `d`}; !slices.Equal(met, want) {
		t.Errorf("met %q, want %q", met, want)
	}

	if all := Walk(nil); len(all) != 0 {
		t.Errorf("nothing was walked as %d expressions", len(all))
	}
}

// Tokenize hands a file over as its statements' words, for a search that Parse steps over: a call inside a function, found by name and read
// from its bracket to the one that closes it.
func TestTokenize(t *testing.T) {
	t.Parallel()

	lines, err := Tokenize("def setup(server):\n    server.http.register(  # the one view\n        View(\"/api\", name=f\"{DOMAIN}:x\"),\n    )\n\treturn 0x1F; r'\\d'\n")
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, l := range lines {
		words := make([]string, 0, len(l.Tokens))
		for _, w := range l.Tokens {
			words = append(words, w.Text)
		}
		got = append(got, fmt.Sprintf("%d +%d %s", l.Number, l.Indent, strings.Join(words, " ")))
	}
	want := []string{
		`1 +0 def setup ( server ) :`,
		`2 +4 server . http . register ( View ( "/api" , name = f"{DOMAIN}:x" ) , )`,
		`5 +8 return 0x1F ; r'\d'`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("the lines are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	words := lines[1].Tokens
	at := slices.IndexFunc(words, func(w Token) bool { return w.Kind == TokenName && w.Text == "View" })
	if at < 0 || words[at].Line != 3 || words[at+2].Kind != TokenString || words[at+1].Kind != TokenOperator || lines[2].Tokens[1].Kind != TokenNumber {
		t.Fatalf("View was not found on line 3 as a name with a bracket and a string after it: %+v", words)
	}

	call, err := ParseTokens(words[at:at+1+Closing(words[at+1:])+1], lines[1].Number)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := show(call), `View("/api", name=f"{DOMAIN}:x")`; got != want {
		t.Errorf("the call was read as %s, want %s", got, want)
	}

	if _, err := ParseTokens(nil, 7); err == nil || !strings.Contains(err.Error(), "line 7") {
		t.Errorf("reading no tokens fails with %v, want an error naming line 7", err)
	}
}
