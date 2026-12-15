package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
)

func ensureRouter(fset *token.FileSet, rootDir, module, name, namex string) {
	path := filepath.Join(rootDir, "router", "router.go")
	file, err := parseGoFile(fset, path)
	if err != nil {
		panic(fmt.Errorf("parse %s: %w", path, err))
	}

	fieldName := name + "Handler"
	alias := name + "Handler"
	handlerType := namex + "Handler"
	changed := false

	if !hasImportPath(file, module+"/handler/"+name) {
		addImport(file, namedImport(alias, module+"/handler/"+name))
		changed = true
	}

	st := findStructType(file, "Router")
	if st == nil {
		panic(fmt.Errorf("%s: Router struct not found", path))
	}
	if !structHasField(st, fieldName) {
		st.Fields.List = append(st.Fields.List, field([]string{fieldName}, ptr(sel(ast.NewIdent(alias), handlerType))))
		changed = true
		rebuildNewRouter(fset, file, st)
	}

	startFn := findFunc(file, "Router", "Start")
	if startFn == nil {
		panic(fmt.Errorf("%s: Start not found", path))
	}
	if ensureRouterStartCall(startFn, fieldName) {
		changed = true
	}

	if !changed {
		return
	}
	if err := writeGoFile(fset, path, file); err != nil {
		panic(err)
	}
}

// rebuildNewRouter 按 Router 结构体字段重建构造函数，再 parse 回 AST，保证字段换行格式稳定。
// 签名与手工约定一致：只收 svc，内部创建 repo，避免入口再传一份。
func rebuildNewRouter(fset *token.FileSet, file *ast.File, st *ast.StructType) {
	var b strings.Builder
	b.WriteString("package router\n")
	b.WriteString("func NewRouter(svc *svc.Context) *Router {\n")
	b.WriteString("\trepo := repo.NewRepo(svc)\n")
	b.WriteString("\treturn &Router{\n")
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			continue
		}
		name := f.Names[0].Name
		switch name {
		case "svc":
			b.WriteString("\t\tsvc: svc,\n")
		case "repo":
			b.WriteString("\t\trepo: repo,\n")
		default:
			star, ok := f.Type.(*ast.StarExpr)
			if !ok {
				panic(fmt.Errorf("router field %s: expected pointer type", name))
			}
			selExpr, ok := star.X.(*ast.SelectorExpr)
			if !ok {
				panic(fmt.Errorf("router field %s: expected selector type", name))
			}
			pkgAlias, ok := selExpr.X.(*ast.Ident)
			if !ok {
				panic(fmt.Errorf("router field %s: expected package alias", name))
			}
			fmt.Fprintf(&b, "\t\t%s: %s.New%s(svc, repo),\n", name, pkgAlias.Name, selExpr.Sel.Name)
		}
	}
	b.WriteString("\t}\n}\n")

	parsed, err := parser.ParseFile(fset, "new_router_gen.go", b.String(), 0)
	if err != nil {
		panic(fmt.Errorf("parse rebuilt NewRouter: %w", err))
	}
	newFn, ok := parsed.Decls[0].(*ast.FuncDecl)
	if !ok {
		panic("rebuilt NewRouter is not a FuncDecl")
	}

	for i, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Name != nil && fn.Name.Name == "NewRouter" && fn.Recv == nil {
			file.Decls[i] = newFn
			return
		}
	}
	panic("NewRouter not found for rebuild")
}

func ensureRouterStartCall(fn *ast.FuncDecl, fieldName string) bool {
	if fn.Body == nil {
		fn.Body = &ast.BlockStmt{}
	}
	for _, stmt := range fn.Body.List {
		exprStmt, ok := stmt.(*ast.ExprStmt)
		if !ok {
			continue
		}
		call, ok := exprStmt.X.(*ast.CallExpr)
		if !ok {
			continue
		}
		selExpr, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selExpr.Sel == nil || selExpr.Sel.Name != "Start" {
			continue
		}
		recv, ok := selExpr.X.(*ast.SelectorExpr)
		if ok && recv.Sel != nil && recv.Sel.Name == fieldName {
			return false
		}
	}
	fn.Body.List = append(fn.Body.List, &ast.ExprStmt{
		X: &ast.CallExpr{
			Fun: sel(ast.NewIdent("r"), fieldName, "Start"),
		},
	})
	return true
}
