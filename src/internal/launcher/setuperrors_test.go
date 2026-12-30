package launcher

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// technical are the errors of internal/setup that are in English on purpose: they are for the command line and the log.
var technical = []string{
	"not a folder of ours",
	"%w (close the game; if it is closed, run this as administrator)",
	`%s is missing: run "Verify integrity of game files" in Steam to restore the game`,
	"one-click setup is only available on Windows",
	"cannot copy the program to %s (if a RE-Nascido server or panel is running from there, stop it first): %w",
	`%w. If it is installed somewhere unusual: RE-Nascido setup --game "<game folder>"`,
	"shortcuts: %w",
	"only available on Windows",
	"Re:Verse is running - close the game, then uninstall again",
	"achievement blocker: %w",
	"not available on this OS",
	"the pieces of the look are broken",
	"texts of the game in a form we do not know",
}

// Every other error of internal/setup is read by the player, so each piece of it must be in answers.
func TestSetupErrorsTranslated(t *testing.T) {
	skip := map[string]bool{}
	for _, s := range technical {
		skip[s] = true
	}
	var known []string
	for _, a := range answers {
		if a[1] == "" || a[2] == "" {
			t.Errorf("%q is missing a language", a[0])
		}
		known = append(known, a[0], "")
	}
	drop := strings.NewReplacer(known...)
	verb := regexp.MustCompile(`%[a-z]`)
	letter := regexp.MustCompile(`\pL`)
	files, _ := filepath.Glob("../setup/*.go")
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		set := token.NewFileSet()
		tree, err := parser.ParseFile(set, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(tree, func(x ast.Node) bool {
			call, ok := x.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			fn, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || fn.Sel.Name != "New" && fn.Sel.Name != "Errorf" {
				return true
			}
			if pkg, ok := fn.X.(*ast.Ident); !ok || pkg.Name != "errors" && pkg.Name != "fmt" {
				return true
			}
			ast.Inspect(call.Args[0], func(x ast.Node) bool {
				lit, ok := x.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				s, _ := strconv.Unquote(lit.Value)
				if skip[s] {
					return true
				}
				n++
				if left := drop.Replace(verb.ReplaceAllString(s, "")); letter.MatchString(left) {
					t.Errorf("%s: no translation for %q in %q", set.Position(lit.Pos()), left, s)
				}
				return true
			})
			return true
		})
	}
	if n < 20 {
		t.Errorf("only %d errors found", n)
	}
}
