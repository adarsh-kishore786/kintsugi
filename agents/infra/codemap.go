package infra

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// codeMapYAML renders a compact, deterministic structure map of the store
// package: files, symbols (functions, methods, types), call edges, line
// ranges. It replaces whole-code dumps in agent prompts; agents explore
// with read_store_file guided by this map.
func codeMapYAML(storeDir string) (string, error) {
	entries, err := os.ReadDir(storeDir)
	if err != nil {
		return "", err
	}
	type fnInfo struct {
		name  string
		recv  string
		lines string
		calls []string
	}
	fns := map[string]*fnInfo{} // key: qualified name (Recv.Name or Name)
	var fnOrder []string
	type typeInfo struct {
		name   string
		fields int
	}
	var types []typeInfo
	var files []string
	totalLOC := 0

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(storeDir, e.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		totalLOC += len(strings.Split(strings.TrimRight(string(raw), "\n"), "\n"))
		files = append(files, e.Name())

		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return "", fmt.Errorf("codemap: parse %s: %w", e.Name(), err)
		}

		// Package-level names for call-edge resolution.
		local := map[string]bool{}
		for _, d := range f.Decls {
			if gd, ok := d.(*ast.GenDecl); ok {
				for _, spec := range gd.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok {
						local[ts.Name.Name] = true
					}
				}
			}
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil {
				local[fd.Name.Name] = true
			}
		}

		for _, d := range f.Decls {
			switch decl := d.(type) {
			case *ast.FuncDecl:
				recv := ""
				if decl.Recv != nil && len(decl.Recv.List) > 0 {
					recv = typeString(decl.Recv.List[0].Type)
				}
				qualified := decl.Name.Name
				if recv != "" {
					qualified = recv + "." + decl.Name.Name
				}
				info := &fnInfo{
					name:  decl.Name.Name,
					recv:  recv,
					lines: fmt.Sprintf("%d-%d", fset.Position(decl.Pos()).Line, fset.Position(decl.End()).Line),
				}
				// Collect calls to package-local symbols and receiver methods.
				called := map[string]bool{}
				ast.Inspect(decl.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					switch fun := call.Fun.(type) {
					case *ast.Ident:
						if local[fun.Name] && fun.Name != info.name {
							called[fun.Name] = true
						}
					case *ast.SelectorExpr:
						// Method call on a receiver-like variable (short,
						// lowercase identifier): record the method name.
						if id, ok := fun.X.(*ast.Ident); ok {
							if len(id.Name) <= 2 && id.Name == strings.ToLower(id.Name) {
								called[fun.Sel.Name] = true
							}
						}
					}
					return true
				})
				for c := range called {
					info.calls = append(info.calls, c)
				}
				sort.Strings(info.calls)
				fns[qualified] = info
				fnOrder = append(fnOrder, qualified)
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok {
						fields := 0
						if st, ok := ts.Type.(*ast.StructType); ok {
							fields = st.Fields.NumFields()
						}
						types = append(types, typeInfo{name: ts.Name.Name, fields: fields})
					}
				}
			}
		}
	}
	sort.Strings(files)
	sort.Strings(fnOrder)
	sort.Slice(types, func(i, j int) bool { return types[i].name < types[j].name })

	var b strings.Builder
	fmt.Fprintf(&b, "loc_total: %d\nfiles: [%s]\n", totalLOC, strings.Join(files, ", "))
	b.WriteString("types:\n")
	for _, t := range types {
		if t.fields > 0 {
			fmt.Fprintf(&b, "  - {name: %s, fields: %d}\n", t.name, t.fields)
		} else {
			fmt.Fprintf(&b, "  - {name: %s}\n", t.name)
		}
	}
	b.WriteString("symbols:\n")
	for _, q := range fnOrder {
		f := fns[q]
		if len(f.calls) > 0 {
			fmt.Fprintf(&b, "  - {name: %s, recv: %s, lines: %s, calls: [%s]}\n",
				f.name, f.recv, f.lines, strings.Join(f.calls, ", "))
		} else {
			fmt.Fprintf(&b, "  - {name: %s, recv: %s, lines: %s}\n", f.name, f.recv, f.lines)
		}
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func typeString(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return typeString(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return typeString(t.X)
	}
	return "?"
}
