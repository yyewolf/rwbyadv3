// Package rulebook pins the game's rules in golden files. Each package
// writes its rules — tuning numbers, the tables its formulas produce,
// seeded replays of its systems — into a Book, and Check compares the book
// with the package's testdata/<name>.golden. A changed rule fails the test
// with a diff until the golden is rewritten with
//
//	go test ./... -update
//
// so every rule change shows up in review as a golden diff.
package rulebook

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the rulebook golden files")

// Book is a growing list of rules, one per line.
type Book struct {
	lines []string
}

// New starts an empty book.
func New() *Book { return &Book{} }

// Section starts a titled group of rules.
func (b *Book) Section(title string) {
	if len(b.lines) > 0 {
		b.lines = append(b.lines, "")
	}
	b.lines = append(b.lines, "## "+title)
}

// Rule records one named value.
func (b *Book) Rule(key string, v any) {
	b.lines = append(b.lines, key+": "+Format(v))
}

// Linef records one free-form line.
func (b *Book) Linef(format string, a ...any) {
	b.lines = append(b.lines, fmt.Sprintf(format, a...))
}

// Lines records a block of text line by line, without its final newline:
// a lootkit.Explain tree pinned under a section.
func (b *Book) Lines(text string) {
	b.lines = append(b.lines, strings.Split(strings.TrimSuffix(text, "\n"), "\n")...)
}

// String renders the book, newline-terminated.
func (b *Book) String() string { return strings.Join(b.lines, "\n") + "\n" }

// Format renders a value the way the golden files spell it: floats in
// their shortest exact form, maps with their keys sorted.
func Format(v any) string {
	switch x := v.(type) {
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	case string:
		return x
	case map[string]int:
		return sortedMap(x)
	case map[string]float64:
		return sortedMap(x)
	case map[string]string:
		return sortedMap(x)
	}
	return fmt.Sprint(v)
}

func sortedMap[V any](m map[string]V) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + Format(m[k])
	}
	return "{" + strings.Join(parts, " ") + "}"
}

// Check compares the book with testdata/<name>.golden, or rewrites the
// golden under -update.
func Check(t testing.TB, name string, b *Book) {
	t.Helper()
	CheckString(t, name, b.String())
}

// CheckString is Check for an already rendered text.
func CheckString(t testing.TB, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("rulebook %s: %v (run go test -update to create it)", path, err)
	}
	if string(want) == got {
		return
	}
	t.Errorf("rulebook %s changed: a game rule moved. If intended, rerun with -update and review the diff:\n%s",
		path, Diff(string(want), got))
}

// Diff is a line diff of a and b: removed lines with -, added ones with +,
// and a line of context either side.
func Diff(a, b string) string {
	x := strings.Split(strings.TrimSuffix(a, "\n"), "\n")
	y := strings.Split(strings.TrimSuffix(b, "\n"), "\n")
	// Strip the shared head and tail so the LCS table stays small.
	pre := 0
	for pre < len(x) && pre < len(y) && x[pre] == y[pre] {
		pre++
	}
	suf := 0
	for suf < len(x)-pre && suf < len(y)-pre && x[len(x)-1-suf] == y[len(y)-1-suf] {
		suf++
	}
	mx, my := x[pre:len(x)-suf], y[pre:len(y)-suf]
	lcs := make([][]int, len(mx)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(my)+1)
	}
	for i := len(mx) - 1; i >= 0; i-- {
		for j := len(my) - 1; j >= 0; j-- {
			if mx[i] == my[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out []string
	if pre > 0 {
		out = append(out, "  "+x[pre-1])
	}
	i, j := 0, 0
	for i < len(mx) || j < len(my) {
		switch {
		case i < len(mx) && j < len(my) && mx[i] == my[j]:
			out = append(out, "  "+mx[i])
			i, j = i+1, j+1
		case i < len(mx) && (j == len(my) || lcs[i+1][j] >= lcs[i][j+1]):
			out = append(out, "- "+mx[i])
			i++
		default:
			out = append(out, "+ "+my[j])
			j++
		}
	}
	if suf > 0 {
		out = append(out, "  "+x[len(x)-suf])
	}
	const limit = 200
	if len(out) > limit {
		out = append(out[:limit], fmt.Sprintf("… %d more lines", len(out)-limit))
	}
	return strings.Join(out, "\n")
}

// Consts records every top-level constant the package in dir declares
// outside its tests, as written in the source: a new tuning number shows up
// in the golden without anyone listing it.
func (b *Book) Consts(t testing.TB, dir string) {
	t.Helper()
	fset := token.NewFileSet()
	matches, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(matches)
	for _, path := range matches {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			// An iota block repeats its last expression implicitly.
			var last []ast.Expr
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				if len(vs.Values) > 0 {
					last = vs.Values
				}
				for i, name := range vs.Names {
					if name.Name == "_" {
						continue
					}
					v := ""
					if i < len(last) {
						var sb strings.Builder
						printer.Fprint(&sb, fset, last[i])
						v = sb.String()
					}
					b.Linef("%s %s = %s", filepath.Base(path), name.Name, v)
				}
			}
		}
	}
}
