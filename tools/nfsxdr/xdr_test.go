package nfsxdr

import (
	"fmt"
	"strings"
	"testing"
)

// shape describes a type as the parser made it, compactly enough to
// compare with: a named type by its name and its body, then kind, bound
// and members.
func shape(t *Type) string {
	var body string
	switch t.Kind {
	case KindVoid:
		body = "void"
	case KindInt:
		if t.Unsigned {
			body = "unsigned int"
		} else {
			body = "int"
		}
	case KindBool:
		body = "bool"
	case KindEnum:
		var b strings.Builder
		for i, n := range t.Names {
			fmt.Fprintf(&b, "%s=%d ", n, t.Values[i])
		}
		body = "enum " + strings.TrimSpace(b.String())
	case KindHyper:
		body = "hyper"
	case KindFloat, KindDouble:
		body = t.Kind.String()
	case KindFixedOpaque:
		body = fmt.Sprintf("opaque[%d]", t.Fixed)
	case KindVarOpaque:
		body = fmt.Sprintf("string<%d>", t.Max)
	case KindFixedArray:
		body = fmt.Sprintf("%s[%d]", shape(t.Elem), t.Fixed)
	case KindVarArray:
		body = fmt.Sprintf("%s<%d>", shape(t.Elem), t.Max)
	case KindOptional:
		body = shape(t.Elem) + "*"
	case KindStruct:
		var b strings.Builder
		for _, m := range t.Members {
			fmt.Fprintf(&b, "%s %s; ", m.Name, shape(m.Type))
		}
		body = "struct {" + strings.TrimSpace(b.String()) + "}"
	case KindUnion:
		var b strings.Builder
		fmt.Fprintf(&b, "union (%s %s) {", shape(t.Disc.Type), t.Disc.Name)
		for _, a := range t.Arms {
			for _, v := range a.Values {
				fmt.Fprintf(&b, " %d:", v)
			}
			fmt.Fprintf(&b, " %s %s;", a.Decl.Name, shape(a.Decl.Type))
		}
		if t.Default != nil {
			fmt.Fprintf(&b, " default: %s %s;", t.Default.Name, shape(t.Default.Type))
		}
		body = b.String() + " }"
	default:
		body = fmt.Sprintf("kind %d", t.Kind)
	}
	if t.Name == "" {
		return body
	}
	return t.Name + ":" + body
}

// TestParse reads documents of the RPC language and checks what the
// parser makes of a type or a constant in each, or the error it meets.
func TestParse(t *testing.T) {
	tests := []struct {
		description string
		src         string
		typeName    string // the type to look at, if any
		constName   string // the constant to look at, if any
		// expected is the type's shape, or the constant's value as
		// text; with wantErr, text the error holds.
		expected string
		wantErr  bool
	}{
		{
			description: "an enum's members, each with its value",
			src:         "enum e { A = 0, B = 5, C = 6 };",
			typeName:    "e",
			expected:    "e:enum A=0 B=5 C=6",
		},
		{
			description: "an enum member without a value, which the language does not allow",
			src:         "enum e { A, B = 5 };",
			typeName:    "e",
			expected:    `expected "=", found ","`,
			wantErr:     true,
		},
		{
			description: "a hexadecimal constant",
			src:         "const H = 0x10;",
			constName:   "H",
			expected:    "16",
		},
		{
			description: "an octal constant",
			src:         "const O = 010;",
			constName:   "O",
			expected:    "8",
		},
		{
			description: "a negative constant",
			src:         "const N = -3;",
			constName:   "N",
			expected:    "-3",
		},
		{
			description: "a constant naming another",
			src:         "const A = 3; const B = A;",
			constName:   "B",
			expected:    "3",
		},
		{
			description: "arithmetic in a constant, which the language does not allow",
			src:         "const A = 3; const B = A * 2;",
			constName:   "B",
			expected:    `expected ";", found "*"`,
			wantErr:     true,
		},
		{
			description: "a 64-bit constant",
			src:         "const BIG = 0x100000000;",
			constName:   "BIG",
			expected:    "4294967296",
		},
		{
			description: "a constant defined twice with the same value",
			src:         "const A = 1; const A = 1;",
			constName:   "A",
			expected:    "1",
		},
		{
			description: "a typedef chain keeps the last name",
			src:         "typedef unsigned int uint32_t; typedef uint32_t cookie;",
			typeName:    "cookie",
			expected:    "cookie:unsigned int",
		},
		{
			description: "a typedef of a struct is its own named type",
			src:         "struct s { int x; }; typedef struct s t;",
			typeName:    "t",
			expected:    "t:struct {x int;}",
		},
		{
			description: "a type used before it is defined",
			src:         "struct a { b *x; }; struct b { int y; };",
			typeName:    "a",
			expected:    "a:struct {x b:struct {y int;}*;}",
		},
		{
			description: "long is an int",
			src:         "struct s { long x; unsigned long y; };",
			typeName:    "s",
			expected:    "s:struct {x int; y unsigned int;}",
		},
		{
			description: "a bare unsigned is an unsigned int",
			src:         "struct s { unsigned x; };",
			typeName:    "s",
			expected:    "s:struct {x unsigned int;}",
		},
		{
			description: "the declarations a struct can hold",
			src:         "const N = 2; struct s { string a<255>; string b<>; opaque c[8]; int d[N]; int e<>; int f<3>; bool g; float h; double i; };",
			typeName:    "s",
			expected:    "s:struct {a string<255>; b string<-1>; c opaque[8]; d int[2]; e int<-1>; f int<3>; g bool; h float; i double;}",
		},
		{
			description: "a union with several values on an arm and a default",
			src:         "union u switch (int which) { case 1: void; case 2: case 3: hyper h; default: int other; };",
			typeName:    "u",
			expected:    "u:union (int which) { 1:  void; 2: 3: h hyper; default: other int; }",
		},
		{
			description: "a union on a bool, by the constants XDR defines",
			src:         "union f switch (bool on) { case TRUE: int yes; case FALSE: void; };",
			typeName:    "f",
			expected:    "f:union (bool on) { 1: yes int; 0:  void; }",
		},
		{
			description: "an enum's member in a union's case",
			src:         "enum e { A = 4, B = 5 }; union u switch (e which) { case A: int a; default: void; };",
			typeName:    "u",
			expected:    "u:union (e:enum A=4 B=5 which) { 4: a int; default:  void; }",
		},
		{
			description: "a program block is left to the generator",
			src:         "program P { version V { void PROC(void) = 1; } = 1; } = 100003; struct after { int x; };",
			typeName:    "after",
			expected:    "after:struct {x int;}",
		},
		{
			description: "a line passed through to a generator is ignored",
			src:         "%#include <rpc/auth_sys.h>\nstruct s { int x; };",
			typeName:    "s",
			expected:    "s:struct {x int;}",
		},
		{
			description: "a generator's directive is ignored",
			src:         "pragma header nlm4;\n\nstruct s { int x; };",
			typeName:    "s",
			expected:    "s:struct {x int;}",
		},
		{
			description: "comments of both kinds",
			src:         "/* a file comment */\nstruct s { /* within */ int x; // to the line's end\n};",
			typeName:    "s",
			expected:    "s:struct {x int;}",
		},
		{
			description: "identifiers with digits and underscores",
			src:         "struct s4_1 { int nfs4_u; };",
			typeName:    "s4_1",
			expected:    "s4_1:struct {nfs4_u int;}",
		},
		{
			description: "an identifier that begins a keyword",
			src:         "struct cases { int constants; };",
			typeName:    "cases",
			expected:    "cases:struct {constants int;}",
		},
		{
			description: "a type never defined",
			src:         "struct a { c *x; };",
			typeName:    "a",
			expected:    "no definition of type c",
			wantErr:     true,
		},
		{
			description: "a member of a type never defined",
			src:         "struct a { nosuch x; };",
			typeName:    "a",
			expected:    "no definition of type nosuch",
			wantErr:     true,
		},
		{
			description: "a type defined twice",
			src:         "struct a { int x; }; struct a { int y; };",
			typeName:    "a",
			expected:    "type a defined twice",
			wantErr:     true,
		},
		{
			description: "a constant defined twice, differently",
			src:         "const A = 1; const A = 2;",
			expected:    "const A defined twice, as 1 and 2",
			wantErr:     true,
		},
		{
			description: "a bound that is not a constant",
			src:         "struct s { opaque x[NOPE]; };",
			typeName:    "s",
			expected:    "NOPE is not defined",
			wantErr:     true,
		},
		{
			description: "not a definition",
			src:         "hello world;",
			expected:    `expected a definition, found "hello"`,
			wantErr:     true,
		},
		{
			description: "a struct left open",
			src:         "struct s { int x;",
			typeName:    "s",
			expected:    "expected a type, found the end of the definitions",
			wantErr:     true,
		},
		{
			description: "a struct without members",
			src:         "struct s { };",
			typeName:    "s",
			expected:    "struct s has no members",
			wantErr:     true,
		},
		{
			description: "a member that is void",
			src:         "struct s { void; };",
			typeName:    "s",
			expected:    "struct s: a member cannot be void",
			wantErr:     true,
		},
		{
			description: "a member without a name",
			src:         "struct s { int; };",
			typeName:    "s",
			expected:    `expected a member's name, found ";"`,
			wantErr:     true,
		},
		{
			description: "two enum members with one value",
			src:         "enum e { A = 1, B = 1 };",
			typeName:    "e",
			expected:    "e: two members with the value 1",
			wantErr:     true,
		},
		{
			description: "a union with two arms for one value",
			src:         "union u switch (int a) { case 1: int x; case 1: int y; };",
			typeName:    "u",
			expected:    "union u: two arms for the value 1",
			wantErr:     true,
		},
		{
			description: "a union with two default arms",
			src:         "union u switch (int a) { case 1: int x; default: int y; default: int z; };",
			typeName:    "u",
			expected:    "union u: two default arms",
			wantErr:     true,
		},
		{
			description: "a union without cases",
			src:         "union u switch (int a) { };",
			typeName:    "u",
			expected:    "union u has no cases",
			wantErr:     true,
		},
		{
			description: "a negative fixed size",
			src:         "struct s { opaque x[-4]; };",
			typeName:    "s",
			expected:    "an array's size cannot be negative: -4",
			wantErr:     true,
		},
		{
			description: "a negative bound",
			src:         "struct s { string x<-1>; };",
			typeName:    "s",
			expected:    "an array's bound cannot be negative: -1",
			wantErr:     true,
		},
		{
			description: "a program block left open",
			src:         "program P { version V { void PROC(void) = 1; } = 1;",
			expected:    "program is not closed",
			wantErr:     true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			s := NewSpec("test")
			err := s.Parse(tt.src)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parsed without error, expected one holding %q", tt.expected)
				}
				if !strings.Contains(err.Error(), tt.expected) {
					t.Fatalf("error %q, expected it to hold %q", err, tt.expected)
				}
				return
			}
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if tt.constName != "" {
				v, ok := s.Consts[tt.constName]
				if !ok {
					t.Fatalf("no constant %s", tt.constName)
				}
				if got := fmt.Sprint(v); got != tt.expected {
					t.Fatalf("constant %s = %s, expected %s", tt.constName, got, tt.expected)
				}
				return
			}
			typ, err := s.Lookup(tt.typeName)
			if err != nil {
				t.Fatal(err)
			}
			if got := shape(typ); got != tt.expected {
				t.Fatalf("shape %s, expected %s", got, tt.expected)
			}
		})
	}
}
