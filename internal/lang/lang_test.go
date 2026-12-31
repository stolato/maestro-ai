package lang

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Every text of the app, on any system, has a translation with the same values, and none is left over.
func TestEverythingTranslated(t *testing.T) {
	files, _ := filepath.Glob("../*/*.go")
	consts, used := map[string]ast.Expr{}, map[string]bool{}
	var calls []ast.Expr
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ValueSpec:
				if len(n.Values) == 1 {
					consts[n.Names[0].Name] = n.Values[0]
				}
			case *ast.CallExpr:
				if s, ok := n.Fun.(*ast.SelectorExpr); ok && (s.Sel.Name == "T" || s.Sel.Name == "Error") && len(n.Args) == 1 {
					if x, ok := s.X.(*ast.Ident); ok && x.Name == "lang" {
						calls = append(calls, n.Args[0])
					}
				}
			}
			return true
		})
	}
	var text func(ast.Expr) string
	text = func(e ast.Expr) string {
		switch e := e.(type) {
		case *ast.BasicLit:
			s, _ := strconv.Unquote(e.Value)
			return s
		case *ast.BinaryExpr:
			return text(e.X) + text(e.Y)
		case *ast.Ident:
			if v := consts[e.Name]; v != nil {
				return text(v)
			}
		}
		t.Errorf("%s: only a fixed text can be translated", fset.Position(e.Pos()))
		return ""
	}
	verbs := regexp.MustCompile(`%[a-z]`)
	for _, e := range calls {
		pt := text(e)
		used[pt] = true
		if en, ok := english[pt]; !ok {
			t.Errorf("%s: no translation of %q", fset.Position(e.Pos()), pt)
		} else if !slices.Equal(verbs.FindAllString(pt, -1), verbs.FindAllString(en, -1)) {
			t.Errorf("other values in %q", en)
		}
	}
	if len(calls) < 100 {
		t.Errorf("only %d texts found", len(calls))
	}
	for pt := range english {
		if !used[pt] {
			t.Errorf("not used: %q", pt)
		}
	}
}

func TestSet(t *testing.T) {
	defer Set("")
	const err = Error("o projeto mudou")
	for code, want := range map[string]string{"en": "the project changed", "pt-BR": "o projeto mudou", "xx": "o projeto mudou"} {
		if Set(code); err.Error() != want || T("sem tradução") != "sem tradução" {
			t.Errorf("%s: %q", code, err.Error())
		}
	}
}
