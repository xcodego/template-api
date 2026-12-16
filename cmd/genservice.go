package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
)

func ensureServiceSkeleton(fset *token.FileSet, rootDir, module, name, namex string) {
	dir := filepath.Join(rootDir, "service", name)
	ensureDir(dir)
	path := filepath.Join(dir, name+".go")
	if fileExists(path) {
		return
	}

	pkg := name + "Service"
	svcType := namex + "Service"
	file := &ast.File{
		Name: ast.NewIdent(pkg),
		Decls: []ast.Decl{
			importDecl(
				namedImport("", "context"),
				namedImport("", module+"/repo"),
				namedImport("", module+"/svc"),
			),
			typeDecl(&ast.TypeSpec{
				Name: ast.NewIdent(svcType),
				Type: &ast.StructType{
					Fields: &ast.FieldList{
						List: []*ast.Field{
							field([]string{"svc"}, ptr(sel(ast.NewIdent("svc"), "Context"))),
							field([]string{"repo"}, ptr(sel(ast.NewIdent("repo"), "Repo"))),
						},
					},
				},
			}),
			&ast.FuncDecl{
				Name: ast.NewIdent("New" + svcType),
				Type: &ast.FuncType{
					Params: &ast.FieldList{List: []*ast.Field{
						field([]string{"svc"}, ptr(sel(ast.NewIdent("svc"), "Context"))),
						field([]string{"repo"}, ptr(sel(ast.NewIdent("repo"), "Repo"))),
					}},
					Results: &ast.FieldList{List: []*ast.Field{
						{Type: ptr(ast.NewIdent(svcType))},
					}},
				},
				Body: &ast.BlockStmt{List: []ast.Stmt{
					&ast.ReturnStmt{Results: []ast.Expr{
						&ast.UnaryExpr{
							Op: token.AND,
							X: &ast.CompositeLit{
								Type: ast.NewIdent(svcType),
								Elts: []ast.Expr{
									&ast.KeyValueExpr{Key: ast.NewIdent("svc"), Value: ast.NewIdent("svc")},
									&ast.KeyValueExpr{Key: ast.NewIdent("repo"), Value: ast.NewIdent("repo")},
								},
							},
						},
					}},
				}},
			},
		},
	}
	if err := writeGoFile(fset, path, file); err != nil {
		panic(err)
	}
}

func ensureTypesSkeleton(fset *token.FileSet, rootDir, name string) {
	dir := filepath.Join(rootDir, "service", name)
	ensureDir(dir)
	path := filepath.Join(dir, "types.go")
	if fileExists(path) {
		return
	}
	file := &ast.File{
		Name:  ast.NewIdent(name + "Service"),
		Decls: nil,
	}
	if err := writeGoFile(fset, path, file); err != nil {
		panic(err)
	}
}

func ensureReqResp(fset *token.FileSet, rootDir, name, path2 string) {
	path := filepath.Join(rootDir, "service", name, "types.go")
	for _, typeName := range []string{path2 + "Req", path2 + "Resp"} {
		file, err := parseGoFile(fset, path)
		if err != nil {
			panic(fmt.Errorf("parse %s: %w", path, err))
		}
		if gen, ts := findTypeDecl(file, typeName); gen != nil {
			if typeHasGenMarker(gen, ts) {
				continue
			}
			if err := injectGenMarkerBefore(fset, path, declDocPos(gen, ts)); err != nil {
				panic(err)
			}
			continue
		}
		if err := appendSourceDecl(path, fmt.Sprintf("type %s struct {\n}", typeName)); err != nil {
			panic(err)
		}
	}
}

func ensureServiceMethod(fset *token.FileSet, rootDir, name, namex, path2 string) {
	path := filepath.Join(rootDir, "service", name, name+".go")
	file, err := parseGoFile(fset, path)
	if err != nil {
		panic(fmt.Errorf("parse %s: %w", path, err))
	}
	svcType := namex + "Service"
	if fn := findFunc(file, svcType, path2); fn != nil {
		if funcHasGenMarker(fn) {
			return
		}
		if err := injectGenMarkerBefore(fset, path, funcDocPos(fn)); err != nil {
			panic(err)
		}
		return
	}
	decl := fmt.Sprintf(
		"func (s *%s) %s(ctx context.Context, req *%sReq) (*%sResp, error) {\n\treturn &%sResp{}, nil\n}",
		svcType, path2, path2, path2, path2,
	)
	if err := appendSourceDecl(path, decl); err != nil {
		panic(err)
	}
}
