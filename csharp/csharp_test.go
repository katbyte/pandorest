package csharp_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/katbyte/pandorest/csharp"
)

// Each kind of word is read as written: strings of every form with their escapes undone, characters, numbers, operators with a > always
// alone, names written with @, and what a comment or a directive holds is left out.
func TestTokenize(t *testing.T) {
	t.Parallel()

	src := "// a comment\n/* and\nanother */ var @class = @\"a \"\"b\"\"\" + \"c\\n\\u0041\" + $\"{x} {{y}}\" + \"\"\"\n    raw \"text\"\n    \"\"\" + 'q' + '\\'' + 0x1F + 1_000UL + 1.5e-3m;\n" +
		"#region r\nList<List<int>> a; a >>= 1;\n#if DEBUG\nkept;\n#else\nleft;\n#endif\n#if false\nleft;\n#elif X\nkept2;\n#endif"
	toks, err := csharp.Tokenize(src)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tok := range toks {
		text := tok.Text
		if tok.Kind == csharp.TokenString {
			text = "s:" + text
		}
		if tok.Interpolated {
			text = "$" + text
		}
		if tok.Kind == csharp.TokenChar {
			text = "c:" + text
		}
		got = append(got, text)
	}
	want := []string{
		"var", "@class", "=", `s:a "b"`, "+", "s:c\nA", "+", "$s:{x} {{y}}", "+", `s:raw "text"`, "+", "c:q", "+", "c:'", "+", "0x1F", "+", "1_000UL", "+", "1.5e-3m", ";",
		"List", "<", "List", "<", "int", ">", ">", "a", ";", "a", ">", ">=", "1", ";", "kept", ";", "kept2", ";",
	}
	if !slices.Equal(got, want) {
		t.Errorf("tokens =\n%q\nwant\n%q", got, want)
	}
	if toks[0].Line != 3 || toks[len(toks)-1].Line != 16 {
		t.Errorf("lines = %d to %d, want 3 to 16", toks[0].Line, toks[len(toks)-1].Line)
	}

	for src, want := range map[string]string{
		`"open`:         "line 1: a string is not closed",
		"/* open":       "line 1: a comment is not closed",
		"'a":            "line 1: a character is not closed",
		"`":             "line 1: \"`\" is not C#",
		"#if A\nx;":     "line 2: an #if is not closed",
		"#endif":        "line 1: #endif with no #if",
		"\"a\nb\"":      "line 1: a string is not closed",
		"@ 1":           "line 1: an @ not starting a name",
		`$"{"a"} b" x`:  "",
		"$x":            "line 1: a $ not starting a string",
		"\"\"\"\nopen":  "line 1: a string is not closed",
		"#pragma x\nx;": "",
	} {
		_, err := csharp.Tokenize(src)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("%q = %q, want %q", src, got, want)
		}
	}
}

// A file's types are read with what they hold: fields and constants with their values, properties, methods with their parameters and
// bodies, constructors, operators, nested types and enums, in a namespace of either form.
func TestParseDeclarations(t *testing.T) {
	t.Parallel()

	f, err := csharp.Parse(`using System;
using Alias = System.Text;
[assembly: Thing]
namespace Shop.Api
{
    public sealed partial class OrdersApi<T> : ApiBase<T>, IDisposable where T : class, new()
    {
        const int Most = 10, Least = 1;
        private readonly Dictionary<string, int> _counts = new();
        static readonly string[] Names = { "a", "b" };
        public int Count { get; private set; } = 3;
        public string Name => _name;
        public int this[int i] { get => i; }
        public event EventHandler Changed;

        public OrdersApi(int most) : base(most) { }
        ~OrdersApi() { }

        [HttpGet]
        public async Task<IReadOnlyList<Order>> ListOrdersAsync(HttpContext context, int page = 1, params string[] fields)
        {
            return null;
        }

        public T Find<TKey>(TKey key) where TKey : notnull => default;
        void IDisposable.Dispose() { }
        public static OrdersApi<T> operator +(OrdersApi<T> a, OrdersApi<T> b) => a;
        public static implicit operator int(OrdersApi<T> a) => 0;
        private static (int, string) Pair() => (1, "a");

        enum Status : byte { Open = 1, Closed, Both = Open | Closed }
        record Line(int Count, string Name);
        delegate void Handler(int x);
    }
}
namespace Shop.Other;
struct Point { public int X; }
`)
	if err != nil {
		t.Fatal(err)
	}

	types := f.AllTypes()
	names := make([]string, 0, len(types))
	for _, ty := range types {
		names = append(names, ty.Namespace+"."+ty.Name+":"+ty.Kind)
	}
	if want := []string{"Shop.Api.OrdersApi:class", "Shop.Api.Status:enum", "Shop.Api.Line:record", "Shop.Other.Point:struct"}; !slices.Equal(names, want) {
		t.Fatalf("types = %q, want %q", names, want)
	}

	api := types[0]
	if !slices.Equal(api.Bases, []string{"ApiBase<T>", "IDisposable"}) || !slices.Equal(api.Modifiers, []string{"public", "sealed", "partial"}) {
		t.Errorf("OrdersApi = %q %q", api.Bases, api.Modifiers)
	}

	fields := make([]string, 0, len(api.Fields))
	for _, fl := range api.Fields {
		fields = append(fields, fl.Type+" "+fl.Name)
	}
	if want := []string{"int Most", "int Least", "Dictionary<string, int> _counts", "string[] Names"}; !slices.Equal(fields, want) {
		t.Errorf("fields = %q, want %q", fields, want)
	}
	if v := api.Fields[0].Value; v == nil || v.Text != "10" || api.Fields[3].Value.Kind != csharp.ExprCollection || len(api.Fields[3].Value.Items) != 2 {
		t.Errorf("field values = %+v, %+v", api.Fields[0].Value, api.Fields[3].Value)
	}

	props := make([]string, 0, len(api.Properties))
	for _, pr := range api.Properties {
		props = append(props, pr.Type+" "+pr.Name)
	}
	if want := []string{"int Count", "string Name", "int this"}; !slices.Equal(props, want) {
		t.Errorf("properties = %q, want %q", props, want)
	}
	if c := api.Properties[0]; len(c.Accessors) != 2 || c.Accessors[1].Name != "set" || c.Value == nil || c.Value.Text != "3" || api.Properties[1].Arrow == nil {
		t.Errorf("Count = %+v", c)
	}

	methods := make([]string, 0, len(api.Methods))
	for _, m := range api.Methods {
		methods = append(methods, m.Returns+" "+m.Name)
	}
	if want := []string{" OrdersApi", " OrdersApi", "Task<IReadOnlyList<Order>> ListOrdersAsync", "T Find", "void IDisposable.Dispose", "OrdersApi<T> operator +", "int operator int", "(int, string) Pair"}; !slices.Equal(methods, want) {
		t.Errorf("methods = %q, want %q", methods, want)
	}
	list := api.Method("ListOrdersAsync")
	if len(list.Params) != 3 || list.Params[1].Default == nil || list.Params[2].Modifier != "params" || list.Params[2].Type != "string[]" || len(list.Body) != 1 {
		t.Errorf("ListOrdersAsync = %+v", list)
	}
	if find := api.Method("Find"); !slices.Equal(find.TypeParams, []string{"TKey"}) || find.Arrow == nil {
		t.Errorf("Find = %+v", find)
	}
	if api.Method("Missing") != nil {
		t.Error("a method the type lacks was found")
	}

	status := types[1]
	members := make([]string, 0, len(status.Members))
	for _, m := range status.Members {
		value := ""
		if m.Value != nil {
			value = "=" + m.Value.Op + m.Value.Text
		}
		members = append(members, m.Name+value)
	}
	if want := []string{"Open=1", "Closed", "Both=|"}; !slices.Equal(members, want) {
		t.Errorf("Status = %q, want %q", members, want)
	}
	if line := types[2].Methods; len(line) != 1 || !line[0].Constructor || len(line[0].Params) != 2 {
		t.Errorf("Line's primary constructor = %+v", line)
	}
}

// A method's body is read into its statements: declarations, conditions, loops, switches, tries and the rest, each with those inside it.
func TestParseStatements(t *testing.T) {
	t.Parallel()

	f, err := csharp.Parse(`class A {
    void Handle(HttpContext context) {
        string name = request.GetQueryOrForm("name", null), other;
        if (name is not null) { Write(name); } else if (x) Write(1); else { Write(2); }
        switch (kind) {
            case Kind.A:
            case "b" when ok:
                Write(2);
                break;
            case Kind k:
                goto default;
            default:
                return;
        }
        foreach (var (key, value) in map) Write(key);
        foreach (Zone zone in zones) { continue; }
        for (int i = 0, j = 1; i < n; i++, j--) ;
        for (;;) { break; }
        while (more) more = Next();
        do { } while (false);
        try { Risky(); } catch (IOException ex) when (ex.HResult == 1) { throw; } catch { } finally { Done(); }
        using (var stream = Open()) { }
        using var reader = new StreamReader(s);
        await using var conn = Connect();
        lock (_lock) { }
        checked { }
        retry:
        const int most = 3;
        int Local(int x) => x * 2;
        static async Task<int> Other() { return await Task.FromResult(1); }
        yield return 1;
        yield break;
        throw new Exception("no");
    }
}`)
	if err != nil {
		t.Fatal(err)
	}

	body := f.Types[0].Method("Handle").Body
	kinds := []csharp.StmtKind{csharp.StmtDeclare, csharp.StmtIf, csharp.StmtSwitch, csharp.StmtForeach, csharp.StmtForeach, csharp.StmtFor, csharp.StmtFor, csharp.StmtWhile, csharp.StmtDo, csharp.StmtTry, csharp.StmtUsing, csharp.StmtDeclare, csharp.StmtDeclare, csharp.StmtLock, csharp.StmtBlock, csharp.StmtLabel, csharp.StmtDeclare, csharp.StmtFunction, csharp.StmtFunction, csharp.StmtYield, csharp.StmtBreak, csharp.StmtThrow}
	if len(body) != len(kinds) {
		t.Fatalf("%d statements, want %d", len(body), len(kinds))
	}
	for i, s := range body {
		if s.Kind != kinds[i] {
			t.Errorf("statement %d (line %d) is %d, want %d", i, s.Line, s.Kind, kinds[i])
		}
	}

	if d := body[0]; d.Type != "string" || len(d.Vars) != 2 || d.Vars[0].Name != "name" || csharp.NameOf(d.Vars[0].Value) != "request.GetQueryOrForm" || d.Vars[1].Value != nil {
		t.Errorf("the declaration = %+v", d)
	}
	if s := body[1]; s.Expr.Kind != csharp.ExprIs || len(s.Body) != 1 || len(s.Else) != 1 || s.Else[0].Kind != csharp.StmtIf || len(s.Else[0].Else) != 1 {
		t.Errorf("the if = %+v", s)
	}

	cases := body[2].Cases
	if len(cases) != 3 || len(cases[0].Labels) != 2 || csharp.NameOf(cases[0].Labels[0].Value) != "Kind.A" || cases[0].Labels[1].When == nil || len(cases[0].Body) != 2 {
		t.Fatalf("the switch = %+v", cases)
	}
	if l := cases[1].Labels[0]; l.Value != nil || len(l.Pattern) != 2 || !cases[2].Labels[0].Default || cases[1].Body[0].Kind != csharp.StmtGoto {
		t.Errorf("a type pattern = %+v, default = %+v", l, cases[2])
	}

	if s := body[3]; s.Type != "var" || len(s.Vars) != 2 || s.Vars[1].Name != "value" || body[4].Vars[0].Name != "zone" || body[4].Type != "Zone" {
		t.Errorf("the foreaches = %+v, %+v", s, body[4])
	}
	if s := body[5]; len(s.Init) != 1 || len(s.Init[0].Vars) != 2 || s.Expr == nil || len(s.Step) != 2 || body[6].Expr != nil {
		t.Errorf("the fors = %+v, %+v", s, body[6])
	}
	if s := body[9]; len(s.Catches) != 2 || s.Catches[0].Type != "IOException" || s.Catches[0].Name != "ex" || s.Catches[0].When == nil || len(s.Finally) != 1 {
		t.Errorf("the try = %+v", s)
	}
	if s := body[11]; !slices.Equal(s.Modifiers, []string{"using"}) || !slices.Equal(body[12].Modifiers, []string{"await", "using"}) || body[16].Modifiers[0] != "const" {
		t.Errorf("modifiers = %q, %q, %q", s.Modifiers, body[12].Modifiers, body[16].Modifiers)
	}
	if fn := body[18].Func; fn.Name != "Other" || fn.Returns != "Task<int>" || !slices.Equal(fn.Modifiers, []string{"static", "async"}) || len(fn.Body) != 1 {
		t.Errorf("the local function = %+v", fn)
	}
	if s := body[15]; s.Label != "retry" || body[19].Expr == nil || !slices.Equal(body[20].Modifiers, []string{"yield"}) {
		t.Errorf("label and yields = %+v %+v %+v", s, body[19], body[20])
	}
}

// Expressions are read with C#'s precedence, telling generic arguments from comparisons and casts from brackets as C# does.
func TestParseExpr(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{
		`a + b * c`:                              "(a + (b * c))",
		`a < b && c > d`:                         "((a < b) && (c > d))",
		`F<int>(x)`:                              "F<int>(x)",
		`a.B<List<int>>()`:                       "a.B<List<int>>()",
		`x = y ?? throw new E()`:                 "(x = (y ?? throw new E()))",
		`a ? b : c ? d : e`:                      "(a ? b : (c ? d : e))",
		`(int)x + 1`:                             "((int)x + 1)",
		`(a) - 1`:                                "(a - 1)",
		`(Kind)Enum.Parse(t)`:                    "(Kind)Enum.Parse(t)",
		`x is not null and > 3`:                  "(x is not null and > 3)",
		`o as Zone`:                              "(o as Zone)",
		`a?.B?[0]!.C`:                            "a?.B?[0].C",
		`i++ - --j`:                              "(i++ - --j)",
		`a >> 2 << 1`:                            "((a >> 2) << 1)",
		`list[^1..]`:                             "list[(^1 ..)]",
		`k switch { 1 => "a", _ when b => "c" }`: "k switch { 1 => \"a\", _ when b => \"c\" }",
		`x => x * 2`:                             "(x) => (x * 2)",
		`(int a, b) => { return a; }`:            "(int a, b) => { 1 }",
		`async delegate (object s) { }`:          "(object s) => { 0 }",
		`new Dictionary<string, int> { ["a"] = 1 }`: "new Dictionary<string, int>() { ([\"a\"] = 1) }",
		`new int[3]`:                              "new int[](3)",
		`new[] { 1, 2 }`:                          "new []() { 1, 2 }",
		`new() { A = 1, B = { 2 } }`:              "new () { (A = 1), (B = {2}) }",
		`stackalloc byte[n]`:                      "new byte[](n)",
		`F(name: x, out var y, ref z, out int w)`: "F(name: x, out var y, ref z, out int w)",
		`(1, "a")`:                                "(1, \"a\")",
		`[1, ..rest]`:                             "[1, ..rest]",
		`typeof(Dictionary<,>)`:                   "typeof(Dictionary<,>)",
		`p with { X = 1 }`:                        "p with { (X = 1) }",
		`await Task.Delay(1)`:                     "await Task.Delay(1)",
		`$"{a}" + 'c' + default`:                  "(($\"{a}\" + 'c') + default)",
		`a.b::c`:                                  "a.b::c",
	} {
		e, err := csharp.ParseExpr(text)
		if err != nil {
			t.Errorf("%s: %v", text, err)

			continue
		}
		if got := show(e); got != want {
			t.Errorf("%s = %s, want %s", text, got, want)
		}
	}

	for text, want := range map[string]string{
		`a +`:        "line 1: an expression wanted, at the end",
		`F(a b)`:     `line 1: "," or ")" wanted, not "b"`,
		`a b`:        `line 1: the end wanted, not "b"`,
		`k switch {`: "line 1: a switch arm wanted, at the end",
		`new 1`:      `line 1: a type wanted, not "1"`,
	} {
		if _, err := csharp.ParseExpr(text); err == nil || err.Error() != want {
			t.Errorf("%s = %v, want %q", text, err, want)
		}
	}
}

// show writes an expression back out, every operation in brackets, so a test sees how it was grouped.
func show(e *csharp.Expr) string { //nolint:gocyclo,cyclop // one case per kind of expression
	if e == nil {
		return ""
	}
	args := func(as []csharp.Arg) string {
		out := make([]string, 0, len(as))
		for _, a := range as {
			s := show(a.Value)
			if a.Modifier != "" {
				s = a.Modifier + " " + s
			}
			if a.Name != "" {
				s = a.Name + ": " + s
			}
			out = append(out, s)
		}

		return strings.Join(out, ", ")
	}
	items := func(es []*csharp.Expr) string {
		out := make([]string, 0, len(es))
		for _, i := range es {
			out = append(out, show(i))
		}

		return strings.Join(out, ", ")
	}
	typeArgs := ""
	if len(e.TypeArgs) > 0 {
		typeArgs = "<" + strings.Join(e.TypeArgs, ", ") + ">"
	}

	switch e.Kind {
	case csharp.ExprName, csharp.ExprNumber, csharp.ExprLiteral:
		return e.Text + typeArgs
	case csharp.ExprString:
		if e.Interpolated {
			return `$"` + e.Text + `"`
		}

		return `"` + e.Text + `"`
	case csharp.ExprChar:
		return "'" + e.Text + "'"
	case csharp.ExprMember:
		return show(e.X) + e.Op + e.Text + typeArgs
	case csharp.ExprCall:
		return show(e.X) + typeArgs + "(" + args(e.Args) + ")"
	case csharp.ExprIndex:
		open := "["
		if e.Op == "?[" {
			open = "?["
		}

		return show(e.X) + open + args(e.Args) + "]"
	case csharp.ExprNew:
		s := "new " + e.Type + "(" + args(e.Args) + ")"
		if e.Items != nil {
			s += " { " + items(e.Items) + " }"
		}

		return s
	case csharp.ExprLambda:
		var params []string
		for _, p := range e.Params {
			params = append(params, strings.TrimSpace(p.Type+" "+p.Name))
		}
		if e.X != nil {
			return "(" + strings.Join(params, ", ") + ") => " + show(e.X)
		}

		return "(" + strings.Join(params, ", ") + ") => { " + strconv.Itoa(len(e.Body)) + " }"
	case csharp.ExprUnary:
		if e.Postfix {
			return show(e.X) + e.Op
		}
		if e.Op == "await" || e.Op == "throw" {
			return e.Op + " " + show(e.X)
		}

		return e.Op + show(e.X)
	case csharp.ExprBinary:
		if e.Y == nil {
			return "(" + show(e.X) + " " + e.Op + ")"
		}

		return "(" + show(e.X) + " " + e.Op + " " + show(e.Y) + ")"
	case csharp.ExprConditional:
		return "(" + show(e.X) + " ? " + show(e.Y) + " : " + show(e.Z) + ")"
	case csharp.ExprIs:
		var words []string
		for _, t := range e.Pattern {
			words = append(words, t.Text)
		}

		return "(" + show(e.X) + " is " + strings.Join(words, " ") + ")"
	case csharp.ExprAs:
		return "(" + show(e.X) + " as " + e.Type + ")"
	case csharp.ExprCast:
		return "(" + e.Type + ")" + show(e.X)
	case csharp.ExprSwitch:
		var arms []string
		for _, a := range e.Arms {
			var words []string
			for _, t := range a.Pattern {
				words = append(words, t.Text)
			}
			arm := strings.Join(words, " ")
			if a.When != nil {
				arm += " when " + show(a.When)
			}
			arms = append(arms, arm+" => "+show(a.Value))
		}

		return show(e.X) + " switch { " + strings.Join(arms, ", ") + " }"
	case csharp.ExprTuple:
		return "(" + items(e.Items) + ")"
	case csharp.ExprCollection:
		if e.Line > 0 && len(e.Items) == 1 && e.Items[0].Kind == csharp.ExprNumber && e.X == nil {
			return "{" + items(e.Items) + "}"
		}

		return "[" + items(e.Items) + "]"
	case csharp.ExprDeclaration:
		return e.Type + " " + e.Text
	case csharp.ExprWith:
		return show(e.X) + " with { " + items(e.Items) + " }"
	}

	return "?"
}

// The helpers find what a repository follows: the dotted name a call is made through, every call in order, lambdas' too, and the
// expressions each statement holds.
func TestWalk(t *testing.T) {
	t.Parallel()

	f, err := csharp.Parse(`class A { void M() {
    int page = request.GetQueryOrForm("page", int.Parse, 1);
    zones.Where(delegate (Zone z) { return Allowed(z.Name); });
    if (request.TryGetQueryOrForm("n", int.Parse, out int n)) { writer.WriteNumber("n", n); }
    Make().Then();
} }`)
	if err != nil {
		t.Fatal(err)
	}

	calls := csharp.Calls(f.Types[0].Method("M").Body)
	names := make([]string, 0, len(calls))
	for _, call := range calls {
		names = append(names, csharp.NameOf(call))
	}
	if want := []string{"request.GetQueryOrForm", "zones.Where", "Allowed", "request.TryGetQueryOrForm", "writer.WriteNumber", "", "Make"}; !slices.Equal(names, want) {
		t.Errorf("calls = %q, want %q", names, want)
	}

	var visited []int
	csharp.Walk(f.Types[0].Method("M").Body, func(s *csharp.Stmt) bool {
		visited = append(visited, s.Line)

		return s.Kind != csharp.StmtIf
	})
	if !slices.Equal(visited, []int{2, 3, 4, 5}) {
		t.Errorf("walked lines %v, want the if's body left out", visited)
	}
	if csharp.NameOf(nil) != "" {
		t.Error("nil has a name")
	}
}

// A file that is not C# fails naming the line.
func TestParseRefuses(t *testing.T) {
	t.Parallel()

	for src, want := range map[string]string{
		`class A { void M() { x = ; } }`:               "line 1: an expression wanted, not \";\"",
		`class A { void M() { if x { } } }`:            `line 1: "(" wanted, not "x"`,
		`class A { void M() {`:                         `line 1: "}" wanted, at the end`,
		`class A { int }`:                              `line 1: a member's name wanted, not "}"`,
		`namespace N { foo }`:                          `line 1: a type's declaration wanted, not "foo"`,
		`class { }`:                                    `line 1: a type's name wanted, not "{"`,
		`enum E { 1 }`:                                 "line 1: an enum member wanted, not \"1\"",
		`class A { void M() { switch (x) { y; } } }`:   `line 1: case or default wanted, not "y"`,
		"class A {\n void M() { \"open } }":            "line 2: a string is not closed",
		`class A { void M(int) { } }`:                  `line 1: a parameter's name wanted, not ")"`,
		`class A { int P { go; } }`:                    `line 1: get, set or init wanted, not "go"`,
		`class A { void M() { foreach (x y z) { } } }`: `line 1: "in" wanted, not "z"`,
	} {
		if _, err := csharp.Parse(src); err == nil || err.Error() != want {
			t.Errorf("%s = %v, want %q", src, err, want)
		}
	}
}
