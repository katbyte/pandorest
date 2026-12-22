package csharp_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/katbyte/pandorest/csharp"
)

// tree is a small source: a class split over two files, a class deriving from it through another, a type inside a type, two types of one
// name, and a file that is not C#.
var tree = fstest.MapFS{
	"Web/Service.cs": {Data: []byte(`namespace App.Web {
    public partial class Service : Base, IDisposable {
        private readonly List<Zone> _zones;
        public string Name { get; set; }
        public class Options { public int Port; }
    }
}`)},
	"Web/Service.Routes.cs": {Data: []byte(`namespace App.Web {
    public partial class Service {
        private bool _done;
        public void Configure(WebApp app, int retries = 3, params string[] names) {
            app.MapPost("/api/zones", ListZones);
            _done = true;
            Helper.Log(names);
            if (retries > 0) { return; }
        }
        public abstract void Stop();
        private void ListZones(Utf8JsonWriter writer) { writer.WriteString("kind", ZoneKind.Primary); }
    }
}`)},
	"Base.cs": {Data: []byte(`namespace App {
    public class Base : Root { protected DateTime _started; }
    public class Root { public Dictionary<string, Zone> Index { get; } }
    public class Leaf : Service { }
    public struct Zone { public string Name; }
}`)},
	"Other/Zone.cs":  {Data: []byte(`namespace App.Other { public class Options { } }`)},
	"Broken.cs":      {Data: []byte(`namespace App { public class { `)},
	"notes/Read.txt": {Data: []byte(`not source`)},
}

// A source read whole knows each type by its name, a class split over files as one, what a class derives from, and the type of a member
// it has from a class above it, with the part that declares it.
func TestSource(t *testing.T) {
	t.Parallel()

	src, err := csharp.Load(tree)
	if err != nil {
		t.Fatal(err)
	}
	if u := src.Unreadable(); len(u) != 1 || u["Broken.cs"] == nil {
		t.Errorf("unreadable = %v", u)
	}

	service, leaf, base, root := src.Type("Service"), src.Type("Leaf"), src.Type("Base"), src.Type("App.Root?")
	if service == nil || leaf == nil || base == nil || root == nil || src.Type("Options") != nil || src.Type("Missing") != nil || len(src.Types("Options")) != 2 {
		t.Fatalf("types = %v %v %v %v, Options %v", service, leaf, base, root, src.Types("Options"))
	}

	// the split class is one type of two parts, each in its own file, the first read standing for the whole
	parts := src.Parts(service)
	if len(parts) != 2 || src.File(parts[0]) != "Web/Service.Routes.cs" || src.File(parts[1]) != "Web/Service.cs" || parts[0] != service || src.Whole(parts[1]) != service || len(src.Parts(base)) != 1 {
		t.Errorf("parts of Service = %v", parts)
	}
	if inner := src.Types("Options"); !slices.ContainsFunc(inner, func(o *csharp.Type) bool { return src.Whole(src.Outer(o)) == service }) || src.Outer(service) != nil {
		t.Error("no Options is inside Service")
	}

	if bases := src.Bases(leaf); !slices.Equal(bases, []*csharp.Type{leaf, service, base, root}) {
		t.Errorf("bases of Leaf = %v", bases)
	}
	if !src.Derives(leaf, root) || !src.Derives(service, service) || src.Derives(root, leaf) {
		t.Error("Leaf derives from Root, a type from itself, and Root not from Leaf")
	}

	for name, want := range map[string]struct{ typ, file string }{
		"_done":    {"bool", "Web/Service.Routes.cs"},
		"Name":     {"string", "Web/Service.cs"},
		"_started": {"DateTime", "Base.cs"},
		"Index":    {"Dictionary<string, Zone>", "Base.cs"},
		"Missing":  {"", ""},
	} {
		if typ, in := src.MemberType(leaf, name); typ != want.typ || src.File(in) != want.file {
			t.Errorf("member %s of Leaf = %q in %q, want %q in %q", name, typ, src.File(in), want.typ, want.file)
		}
	}

	if found := src.Methods("Configure"); len(found) != 1 || found[0].In != parts[0] || len(src.Methods("Missing")) != 0 || len(src.AllMethods()) != 3 {
		t.Errorf("methods = %v of %d", found, len(src.AllMethods()))
	}
}

// What a type as written names, holds and gives: its plain name, a collection's element, a list of types split, and .NET's own members.
func TestTypeNames(t *testing.T) {
	t.Parallel()

	for typ, want := range map[string]string{"Record?": "Record", "List<int>": "List", "Net.Dns": "Dns", "Zone[]": "Zone", "int": "int"} {
		if got := csharp.TypeName(typ); got != want {
			t.Errorf("TypeName(%s) = %q, want %q", typ, got, want)
		}
	}
	for typ, want := range map[string]string{"Zone[]": "Zone", "List<Zone>?": "Zone", "IReadOnlyCollection<List<int>>": "List<int>", "Dictionary<string, List<int>>": "List<int>", "Dictionary<string, (int, int)>": "(int, int)", "Zone": "", "": ""} {
		if got := csharp.ElementOf(typ); got != want {
			t.Errorf("ElementOf(%s) = %q, want %q", typ, got, want)
		}
	}
	if got := csharp.TypeArgs("string, List<int, int>, (a, b)"); !slices.Equal(got, []string{"string", "List<int, int>", "(a, b)"}) {
		t.Errorf("TypeArgs = %q", got)
	}

	for _, tc := range []struct{ typ, member, want string }{
		{"List<Zone>", "Count", "int"},
		{"Zone[]", "Length", "int"},
		{"string", "Length", "int"},
		{"Zone", "Count", ""},
		{"KeyValuePair<string, Zone>", "Key", "string"},
		{"KeyValuePair<string, Zone>", "Value", "Zone"},
		{"KeyValuePair", "Key", ""},
		{"(int, string name)", "Item1", "int"},
		{"(int, string name)", "Item2", "string"},
		{"(int, string)", "Item3", ""},
		{"DateTime?", "UtcNow", "DateTime"},
		{"Uri", "Host", "string"},
		{"Zone", "ToString", "string"},
		{"Zone", "Missing", ""},
	} {
		if got := csharp.BuiltIn(tc.typ, tc.member); got != tc.want {
			t.Errorf("BuiltIn(%s, %s) = %q, want %q", tc.typ, tc.member, got, tc.want)
		}
	}
}

// What a method and its statements say without running them: how many arguments it takes, what a call calls and on what, and whether
// statements mention, assign or return.
func TestMethodFacts(t *testing.T) {
	t.Parallel()

	src, err := csharp.Load(tree)
	if err != nil {
		t.Fatal(err)
	}
	configure, stop := src.Methods("Configure")[0].Method, src.Methods("Stop")[0].Method
	if configure.Abstract() || !stop.Abstract() {
		t.Error("Configure has a body and Stop none")
	}
	for n, want := range map[int]bool{0: false, 1: true, 2: true, 3: true, 9: true} {
		if configure.Takes(n) != want {
			t.Errorf("Configure takes %d = %t", n, !want)
		}
	}
	if !stop.Takes(0) || stop.Takes(1) {
		t.Error("Stop takes no arguments")
	}

	calls := csharp.Calls(configure.Body)
	if len(calls) != 2 {
		t.Fatalf("calls = %d", len(calls))
	}
	name, on := csharp.Callee(calls[0])
	if name != "MapPost" || csharp.NameOf(on) != "app" || csharp.LastName("_webService.MapPost") != "MapPost" || csharp.LastName("MapPost") != "MapPost" {
		t.Errorf("the first call = %s on %s", name, csharp.NameOf(on))
	}
	if name, on := csharp.Callee(nil); name != "" || on != nil {
		t.Error("no call has a callee")
	}

	body := configure.Body
	if !csharp.Mentions(body, "ListZones") || csharp.Mentions(body, "Missing") || !csharp.Assigns(body, "_done", "true") || csharp.Assigns(body, "_done", "false") || !csharp.Returns(body) || csharp.Returns(src.Methods("ListZones")[0].Method.Body) {
		t.Error("Configure mentions ListZones, sets _done true and returns")
	}

	// the two arguments of MapPost, and of the writer's call
	args := calls[0].Args
	write := csharp.Calls(src.Methods("ListZones")[0].Method.Body)[0]
	for want, got := range map[string]string{
		`"/api/zones"`:     csharp.Constant(args[0].Value, nil),
		"":                 csharp.Constant(args[1].Value, nil),
		"known":            csharp.Constant(args[1].Value, map[string]string{"ListZones": "known"}),
		"ZoneKind.Primary": csharp.Constant(write.Args[1].Value, nil),
	} {
		if got != want {
			t.Errorf("a constant = %q, want %q", got, want)
		}
	}
	if csharp.Constant(nil, nil) != "" {
		t.Error("nothing has a constant")
	}
}
