// Package quality implements the store quality gates: deterministic
// static checks that encode the wall and past failure modes.
package quality

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Limits (ratchet only tighter).
const (
	MaxFunctionLength = 50
	MaxCyclomatic     = 7
)

// bannedImports enforce the deterministic store wall: no wall clock, no
// RNG, no IO, no network, no printing, no concurrency.
var bannedImports = map[string]string{
	"time":      "virtual time only; the simulator owns time",
	"math/rand": "the simulator owns the single seeded RNG",
	"os":        "no files or env; the simulator models disks",
	"net":       "no sockets; the simulator is the network",
	"fmt":       "no printing; the trace is the log",
	"sync":      "no goroutines; the store is a single-threaded step machine",
}

// CheckStore runs all quality gates on the store package directory and
// returns human-readable issues (empty = pass). When changed is non-empty,
// issues are reported only for those files (base names); duplicate-body
// detection still compares against every file.
func CheckStore(storeDir string, changed []string) []string {
	entries, err := os.ReadDir(storeDir)
	if err != nil {
		return []string{"quality: read store: " + err.Error()}
	}
	scope := map[string]bool{}
	for _, c := range changed {
		scope[filepath.Base(c)] = true
	}
	inScope := func(name string) bool { return len(scope) == 0 || scope[name] }
	var issues []string
	bodies := map[string]string{} // body hash -> first function name
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(storeDir, e.Name())
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			issues = append(issues, fmt.Sprintf("%s: parse error: %v", e.Name(), err))
			continue
		}
		// Comment ban: names carry meaning; no comments, no suppression.
		if inScope(e.Name()) {
			for _, cg := range f.Comments {
				pos := fset.Position(cg.Pos())
				issues = append(issues, fmt.Sprintf("%s:%d: comment banned in store/", e.Name(), pos.Line))
			}
		}
		// Import ban.
		if inScope(e.Name()) {
			for _, imp := range f.Imports {
				p := strings.Trim(imp.Path.Value, `"`)
				if reason, bad := bannedImports[p]; bad {
					issues = append(issues, fmt.Sprintf("%s: banned import %q (%s)", e.Name(), p, reason))
				}
			}
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			name := fd.Name.Name
			if fd.Recv != nil && len(fd.Recv.List) > 0 {
				name = typeName(fd.Recv.List[0].Type) + "." + name
			}
			if inScope(e.Name()) {
				if n := cyclomatic(fd.Body); n > MaxCyclomatic {
					issues = append(issues, fmt.Sprintf("%s: cyclomatic complexity %d > %d", name, n, MaxCyclomatic))
				}
				if n := countStmts(fd.Body); n > MaxFunctionLength {
					issues = append(issues, fmt.Sprintf("%s: %d statements > %d", name, n, MaxFunctionLength))
				}
			}
			if stmts := countStmts(fd.Body); stmts >= 3 {
				var b strings.Builder
				_ = printer.Fprint(&b, fset, fd.Body)
				sum := sha256.Sum256([]byte(b.String()))
				h := hex.EncodeToString(sum[:8])
				if prev, dup := bodies[h]; dup {
					if inScope(e.Name()) {
						issues = append(issues, fmt.Sprintf("%s: duplicate body of %s", name, prev))
					}
				} else {
					bodies[h] = name
				}
			}
		}
	}
	sort.Strings(issues)
	return issues
}

func typeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return typeName(t.X)
	case *ast.Ident:
		return t.Name
	}
	return "?"
}

func cyclomatic(body *ast.BlockStmt) int {
	n := 1
	ast.Inspect(body, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause, *ast.CommClause:
			n++
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				n++
			}
		}
		return true
	})
	return n
}

func countStmts(body *ast.BlockStmt) int {
	n := 0
	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		if _, ok := node.(ast.Stmt); ok {
			switch node.(type) {
			case *ast.BlockStmt:
				return true
			}
			n++
		}
		return true
	})
	return n
}

// Score is a size/complexity score for the store package (lower is
// cleaner): sum of cyclomatic complexity and statement counts over all
// functions. Used by refactor generations to require a strict improvement.
func Score(storeDir string) int {
	entries, err := os.ReadDir(storeDir)
	if err != nil {
		return 0
	}
	total := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(storeDir, e.Name()), nil, 0)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			total += cyclomatic(fd.Body) + countStmts(fd.Body)
		}
	}
	return total
}
