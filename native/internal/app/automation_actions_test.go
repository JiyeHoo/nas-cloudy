package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"testing"
)

// The commands the MCP server learns from hello are the ones
// automationAction carries out: a command added to one and not the other
// would be offered and refused, or work unannounced.
func TestAutomationActionsListed(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "automation.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	handled := []string{"play_files"} // carried out by the socket itself
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "automationAction" {
			continue
		}
		// The cases of its outer switch, not those inside one case.
		for _, s := range fn.Body.List {
			sw, ok := s.(*ast.SwitchStmt)
			if !ok {
				continue
			}
			for _, c := range sw.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					if lit, ok := e.(*ast.BasicLit); ok {
						name, _ := strconv.Unquote(lit.Value)
						handled = append(handled, name)
					}
				}
			}
		}
	}
	var listed []string
	for _, a := range automationActions {
		if a.About == "" || slices.Contains(listed, a.Name) {
			t.Errorf("%q is listed twice or without a description", a.Name)
		}
		listed = append(listed, a.Name)
	}
	slices.Sort(handled)
	slices.Sort(listed)
	if !slices.Equal(handled, listed) {
		t.Fatalf("automationAction handles %v\nautomationActions lists %v", handled, listed)
	}
}
