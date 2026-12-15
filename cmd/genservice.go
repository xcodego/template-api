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
	file, err := parseGoFile(fset, path)
	if err != nil {
		panic(fmt.Errorf("parse %s: %w", path, err))
	}
	reqName := path2 + "Req"
	respName := path2 + "Resp"
	changed := false
	if !hasType(file, reqName) {
		appendDecl(file, typeDecl(emptyStruct(reqName)))
		changed = true
	}
	if !hasType(file, respName) {
		appendDecl(file, typeDecl(emptyStruct(respName)))
		changed = true
	}
	if !changed {
		return
	}
	if err := writeGoFile(fset, path, file); err != nil {
		panic(err)
	}
}

func ensureServiceMethod(fset *token.FileSet, rootDir, name, namex, path2 string) {
	path := filepath.Join(rootDir, "service", name, name+".go")
	file, err := parseGoFile(fset, path)
	if err != nil {
		panic(fmt.Errorf("parse %s: %w", path, err))
	}
	svcType := namex + "Service"
	if hasFunc(file, svcType, path2) {
		return
	}
	appendDecl(file, &ast.FuncDecl{
		Recv: &ast.FieldList{List: []*ast.Field{
			field([]string{"s"}, ptr(ast.NewIdent(svcType))),
		}},
		Name: ast.NewIdent(path2),
		Type: &ast.FuncType{
			Params: &ast.FieldList{List: []*ast.Field{
				field([]string{"ctx"}, sel(ast.NewIdent("context"), "Context")),
				field([]string{"req"}, ptr(ast.NewIdent(path2+"Req"))),
			}},
			Results: &ast.FieldList{List: []*ast.Field{
				{Type: ptr(ast.NewIdent(path2 + "Resp"))},
				{Type: ast.NewIdent("error")},
			}},
		},
		Body: &ast.BlockStmt{List: []ast.Stmt{
			&ast.ReturnStmt{Results: []ast.Expr{
				&ast.UnaryExpr{
					Op: token.AND,
					X:  &ast.CompositeLit{Type: ast.NewIdent(path2 + "Resp")},
				},
				ast.NewIdent("nil"),
			}},
		}},
	})
	if err := writeGoFile(fset, path, file); err != nil {
		panic(err)
	}
}
