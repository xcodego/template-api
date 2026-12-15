package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// syncRemoved 以 api.yaml 为源，删除已不存在的接口代码；模块无接口时删除整个模块。
func syncRemoved(fset *token.FileSet, rootDir, cmdDir, module string, desired map[string]map[string]apiItem) {
	existing := listModuleNames(rootDir)
	for _, name := range existing {
		apis, ok := desired[name]
		if !ok || len(apis) == 0 {
			removeModule(fset, rootDir, cmdDir, module, name)
			continue
		}
		pruneModuleAPIs(fset, rootDir, cmdDir, name, upperFirst(name), apis)
	}
}

func listModuleNames(rootDir string) []string {
	seen := map[string]struct{}{}
	for _, kind := range []string{"service", "handler"} {
		entries, err := os.ReadDir(filepath.Join(rootDir, kind))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			panic(fmt.Errorf("read %s: %w", kind, err))
		}
		for _, entry := range entries {
			if entry.IsDir() {
				seen[entry.Name()] = struct{}{}
			}
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	return names
}

func removeModule(fset *token.FileSet, rootDir, cmdDir, module, name string) {
	namex := upperFirst(name)
	for _, path2 := range discoverModulePath2(fset, rootDir, name, namex) {
		backupDeletedAPI(fset, rootDir, cmdDir, name, namex, path2)
	}
	_ = os.RemoveAll(filepath.Join(rootDir, "service", name))
	_ = os.RemoveAll(filepath.Join(rootDir, "handler", name))
	removeRouterModule(fset, rootDir, module, name)
	fmt.Printf("removed module %s\n", name)
}

func pruneModuleAPIs(fset *token.FileSet, rootDir, cmdDir, name, namex string, desired map[string]apiItem) {
	keepPath2 := map[string]struct{}{}
	keepRoutes := map[string]struct{}{}
	for path2, item := range desired {
		keepPath2[path2] = struct{}{}
		keepRoutes["/"+item.Path1+"/"+path2] = struct{}{}
	}

	for _, path2 := range discoverRemovablePath2(fset, rootDir, name, namex, keepPath2) {
		backupDeletedAPI(fset, rootDir, cmdDir, name, namex, path2)
	}

	removeServiceAPIs(fset, rootDir, name, namex, keepPath2)
	removeHandlerAPIs(fset, rootDir, name, namex, keepPath2, keepRoutes)
}

func discoverModulePath2(fset *token.FileSet, rootDir, name, namex string) []string {
	return discoverRemovablePath2(fset, rootDir, name, namex, nil)
}

func discoverRemovablePath2(fset *token.FileSet, rootDir, name, namex string, keepPath2 map[string]struct{}) []string {
	seen := map[string]struct{}{}

	svcPath := filepath.Join(rootDir, "service", name, name+".go")
	if fileExists(svcPath) {
		file, err := parseGoFile(fset, svcPath)
		if err != nil {
			panic(fmt.Errorf("parse %s: %w", svcPath, err))
		}
		svcType := namex + "Service"
		for _, method := range listRecvMethods(file, svcType) {
			if method == "New"+svcType {
				continue
			}
			if keepPath2 != nil {
				if _, ok := keepPath2[method]; ok {
					continue
				}
			}
			if isGeneratedServiceMethod(file, svcType, method) {
				seen[method] = struct{}{}
			}
		}
	}

	typesPath := filepath.Join(rootDir, "service", name, "types.go")
	if fileExists(typesPath) {
		file, err := parseGoFile(fset, typesPath)
		if err != nil {
			panic(fmt.Errorf("parse %s: %w", typesPath, err))
		}
		for _, typeName := range listTypeNames(file) {
			path2 := ""
			switch {
			case strings.HasSuffix(typeName, "Req"):
				path2 = strings.TrimSuffix(typeName, "Req")
			case strings.HasSuffix(typeName, "Resp"):
				path2 = strings.TrimSuffix(typeName, "Resp")
			default:
				continue
			}
			if keepPath2 != nil {
				if _, ok := keepPath2[path2]; ok {
					continue
				}
			}
			seen[path2] = struct{}{}
		}
	}

	handlerPath := filepath.Join(rootDir, "handler", name, name+".go")
	if fileExists(handlerPath) {
		file, err := parseGoFile(fset, handlerPath)
		if err != nil {
			panic(fmt.Errorf("parse %s: %w", handlerPath, err))
		}
		handlerType := namex + "Handler"
		for _, method := range listRecvMethods(file, handlerType) {
			if method == "Start" || method == "New"+handlerType {
				continue
			}
			path2 := upperFirst(method)
			if keepPath2 != nil {
				if _, ok := keepPath2[path2]; ok {
					continue
				}
			}
			if isGeneratedHandlerMethod(file, handlerType, method) {
				seen[path2] = struct{}{}
			}
		}
	}

	out := make([]string, 0, len(seen))
	for path2 := range seen {
		out = append(out, path2)
	}
	return out
}

func removeServiceAPIs(fset *token.FileSet, rootDir, name, namex string, keepPath2 map[string]struct{}) {
	svcPath := filepath.Join(rootDir, "service", name, name+".go")
	typesPath := filepath.Join(rootDir, "service", name, "types.go")
	svcType := namex + "Service"

	if fileExists(svcPath) {
		file, err := parseGoFile(fset, svcPath)
		if err != nil {
			panic(fmt.Errorf("parse %s: %w", svcPath, err))
		}
		changed := false
		for _, method := range listRecvMethods(file, svcType) {
			if method == "New"+svcType {
				continue
			}
			if _, ok := keepPath2[method]; ok {
				continue
			}
			if !isGeneratedServiceMethod(file, svcType, method) {
				continue
			}
			if removeFuncDecl(file, svcType, method) {
				changed = true
				fmt.Printf("removed service method %s.%s\n", name, method)
			}
		}
		if changed {
			if err := writeGoFile(fset, svcPath, file); err != nil {
				panic(err)
			}
		}
	}

	if fileExists(typesPath) {
		file, err := parseGoFile(fset, typesPath)
		if err != nil {
			panic(fmt.Errorf("parse %s: %w", typesPath, err))
		}
		changed := false
		for _, typeName := range listTypeNames(file) {
			path2 := ""
			switch {
			case strings.HasSuffix(typeName, "Req"):
				path2 = strings.TrimSuffix(typeName, "Req")
			case strings.HasSuffix(typeName, "Resp"):
				path2 = strings.TrimSuffix(typeName, "Resp")
			default:
				continue
			}
			if _, ok := keepPath2[path2]; ok {
				continue
			}
			if removeTypeDecl(file, typeName) {
				changed = true
				fmt.Printf("removed type %s.%s\n", name, typeName)
			}
		}
		if changed {
			if err := writeGoFile(fset, typesPath, file); err != nil {
				panic(err)
			}
		}
	}
}

func removeHandlerAPIs(fset *token.FileSet, rootDir, name, namex string, keepPath2, keepRoutes map[string]struct{}) {
	path := filepath.Join(rootDir, "handler", name, name+".go")
	if !fileExists(path) {
		return
	}
	file, err := parseGoFile(fset, path)
	if err != nil {
		panic(fmt.Errorf("parse %s: %w", path, err))
	}
	handlerType := namex + "Handler"
	changed := false

	startFn := findFunc(file, handlerType, "Start")
	if startFn != nil && startFn.Body != nil {
		kept := startFn.Body.List[:0]
		for _, stmt := range startFn.Body.List {
			route, ok := routePathFromStmt(stmt)
			if ok {
				if _, keep := keepRoutes[route]; !keep {
					changed = true
					fmt.Printf("removed route %s in %s\n", route, name)
					continue
				}
			}
			kept = append(kept, stmt)
		}
		startFn.Body.List = kept
	}

	for _, method := range listRecvMethods(file, handlerType) {
		if method == "Start" || method == "New"+handlerType {
			continue
		}
		path2 := upperFirst(method)
		if _, ok := keepPath2[path2]; ok {
			continue
		}
		if !isGeneratedHandlerMethod(file, handlerType, method) {
			continue
		}
		if removeFuncDecl(file, handlerType, method) {
			changed = true
			fmt.Printf("removed handler method %s.%s\n", name, method)
		}
	}

	if changed {
		if err := writeGoFile(fset, path, file); err != nil {
			panic(err)
		}
	}
}

func removeRouterModule(fset *token.FileSet, rootDir, module, name string) {
	path := filepath.Join(rootDir, "router", "router.go")
	if !fileExists(path) {
		return
	}
	file, err := parseGoFile(fset, path)
	if err != nil {
		panic(fmt.Errorf("parse %s: %w", path, err))
	}
	fieldName := name + "Handler"
	changed := false

	if removeImportPath(file, module+"/handler/"+name) {
		changed = true
	}

	st := findStructType(file, "Router")
	if st != nil && removeStructField(st, fieldName) {
		changed = true
		rebuildNewRouter(fset, file, st)
	}

	startFn := findFunc(file, "Router", "Start")
	if startFn != nil && removeRouterStartCall(startFn, fieldName) {
		changed = true
	}

	if !changed {
		return
	}
	if err := writeGoFile(fset, path, file); err != nil {
		panic(err)
	}
}

func listRecvMethods(file *ast.File, recvType string) []string {
	var names []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Recv == nil || len(fn.Recv.List) == 0 {
			continue
		}
		if recvTypeName(fn.Recv.List[0].Type) == recvType {
			names = append(names, fn.Name.Name)
		}
	}
	return names
}

func listTypeNames(file *ast.File) []string {
	var names []string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if ok && ts.Name != nil {
				names = append(names, ts.Name.Name)
			}
		}
	}
	return names
}

// isGeneratedServiceMethod 只删除生成器写入的签名：Path2(ctx, *Path2Req) (*Path2Resp, error)
func isGeneratedServiceMethod(file *ast.File, recvType, method string) bool {
	fn := findFunc(file, recvType, method)
	if fn == nil || fn.Type == nil || fn.Type.Params == nil || fn.Type.Results == nil {
		return false
	}
	if len(fn.Type.Params.List) != 2 || len(fn.Type.Results.List) != 2 {
		return false
	}
	req := fn.Type.Params.List[1].Type
	star, ok := req.(*ast.StarExpr)
	if !ok {
		return false
	}
	ident, ok := star.X.(*ast.Ident)
	if !ok || ident.Name != method+"Req" {
		return false
	}
	resp := fn.Type.Results.List[0].Type
	star, ok = resp.(*ast.StarExpr)
	if !ok {
		return false
	}
	ident, ok = star.X.(*ast.Ident)
	return ok && ident.Name == method+"Resp"
}

// isGeneratedHandlerMethod 只删除 gin.Context 入参的处理器方法。
func isGeneratedHandlerMethod(file *ast.File, recvType, method string) bool {
	fn := findFunc(file, recvType, method)
	if fn == nil || fn.Type == nil || fn.Type.Params == nil {
		return false
	}
	if len(fn.Type.Params.List) != 1 {
		return false
	}
	param := fn.Type.Params.List[0].Type
	star, ok := param.(*ast.StarExpr)
	if !ok {
		return false
	}
	selExpr, ok := star.X.(*ast.SelectorExpr)
	if !ok || selExpr.Sel == nil || selExpr.Sel.Name != "Context" {
		return false
	}
	pkg, ok := selExpr.X.(*ast.Ident)
	return ok && pkg.Name == "gin"
}

func routePathFromStmt(stmt ast.Stmt) (string, bool) {
	exprStmt, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return "", false
	}
	call, ok := exprStmt.X.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return "", false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	path, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return path, true
}

func removeFuncDecl(file *ast.File, recvType, name string) bool {
	kept := file.Decls[:0]
	removed := false
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Name.Name != name {
			kept = append(kept, decl)
			continue
		}
		if recvType != "" {
			if fn.Recv == nil || len(fn.Recv.List) == 0 || recvTypeName(fn.Recv.List[0].Type) != recvType {
				kept = append(kept, decl)
				continue
			}
		}
		removeCommentGroup(file, fn.Doc)
		removed = true
	}
	if removed {
		file.Decls = kept
	}
	return removed
}

func removeTypeDecl(file *ast.File, name string) bool {
	kept := file.Decls[:0]
	removed := false
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			kept = append(kept, decl)
			continue
		}
		specs := gen.Specs[:0]
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if ok && ts.Name != nil && ts.Name.Name == name {
				removeCommentGroup(file, gen.Doc)
				removeCommentGroup(file, ts.Doc)
				removed = true
				continue
			}
			specs = append(specs, spec)
		}
		if len(specs) == 0 {
			continue
		}
		gen.Specs = specs
		kept = append(kept, gen)
	}
	if removed {
		file.Decls = kept
	}
	return removed
}

func removeCommentGroup(file *ast.File, cg *ast.CommentGroup) {
	if cg == nil {
		return
	}
	kept := file.Comments[:0]
	for _, c := range file.Comments {
		if c != cg {
			kept = append(kept, c)
		}
	}
	file.Comments = kept
}

func removeImportPath(file *ast.File, path string) bool {
	want := strconv.Quote(path)
	changed := false
	keptDecls := file.Decls[:0]
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			keptDecls = append(keptDecls, decl)
			continue
		}
		specs := gen.Specs[:0]
		for _, spec := range gen.Specs {
			imp, ok := spec.(*ast.ImportSpec)
			if ok && imp.Path != nil && imp.Path.Value == want {
				changed = true
				continue
			}
			specs = append(specs, spec)
		}
		if len(specs) == 0 {
			continue
		}
		gen.Specs = specs
		keptDecls = append(keptDecls, gen)
	}
	if !changed {
		return false
	}
	file.Decls = keptDecls
	imports := file.Imports[:0]
	for _, imp := range file.Imports {
		if imp.Path != nil && imp.Path.Value == want {
			continue
		}
		imports = append(imports, imp)
	}
	file.Imports = imports
	return true
}

func removeStructField(st *ast.StructType, name string) bool {
	if st == nil || st.Fields == nil {
		return false
	}
	kept := st.Fields.List[:0]
	changed := false
	for _, f := range st.Fields.List {
		drop := false
		for _, n := range f.Names {
			if n.Name == name {
				drop = true
				break
			}
		}
		if drop {
			changed = true
			continue
		}
		kept = append(kept, f)
	}
	if changed {
		st.Fields.List = kept
	}
	return changed
}

func removeRouterStartCall(fn *ast.FuncDecl, fieldName string) bool {
	if fn.Body == nil {
		return false
	}
	kept := fn.Body.List[:0]
	changed := false
	for _, stmt := range fn.Body.List {
		exprStmt, ok := stmt.(*ast.ExprStmt)
		if !ok {
			kept = append(kept, stmt)
			continue
		}
		call, ok := exprStmt.X.(*ast.CallExpr)
		if !ok {
			kept = append(kept, stmt)
			continue
		}
		selExpr, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selExpr.Sel == nil || selExpr.Sel.Name != "Start" {
			kept = append(kept, stmt)
			continue
		}
		recv, ok := selExpr.X.(*ast.SelectorExpr)
		if ok && recv.Sel != nil && recv.Sel.Name == fieldName {
			changed = true
			continue
		}
		kept = append(kept, stmt)
	}
	if changed {
		fn.Body.List = kept
	}
	return changed
}
