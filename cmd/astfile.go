package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// go/printer 对无 Pos（新建 AST）的声明不会插空行；追加的 func/type 会紧贴上一个声明。
var (
	reTopLevelFuncAfterClose = regexp.MustCompile(`(?m)^\}\nfunc `)
	reTopLevelTypeAfterClose = regexp.MustCompile(`(?m)^\}\ntype `)
)

func parseGoFile(fset *token.FileSet, path string) (*ast.File, error) {
	return parser.ParseFile(fset, path, nil, parser.ParseComments)
}

func writeGoFile(fset *token.FileSet, path string, file *ast.File) error {
	// 旧模板残留的 gen 占位注释会干扰 go/printer 的注释附着，导致代码被拆行写坏。
	stripGenMarkerComments(file)
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, file); err != nil {
		return fmt.Errorf("format %s: %w", path, err)
	}
	src := ensureBlankLineBetweenTopLevelDecls(buf.Bytes())
	if err := os.WriteFile(path, src, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// ensureBlankLineBetweenTopLevelDecls 在顶层 } 与下一个 func/type 之间补空行。
func ensureBlankLineBetweenTopLevelDecls(src []byte) []byte {
	src = reTopLevelFuncAfterClose.ReplaceAll(src, []byte("}\n\nfunc "))
	src = reTopLevelTypeAfterClose.ReplaceAll(src, []byte("}\n\ntype "))
	return src
}

func isGenMarkerComment(text string) bool {
	return strings.Contains(text, "gen import begin") ||
		strings.Contains(text, "gen router begin") ||
		strings.Contains(text, "gen handler begin")
}

func stripGenMarkerComments(file *ast.File) {
	filtered := file.Comments[:0]
	for _, group := range file.Comments {
		keep := make([]*ast.Comment, 0, len(group.List))
		for _, c := range group.List {
			if !isGenMarkerComment(c.Text) {
				keep = append(keep, c)
			}
		}
		if len(keep) > 0 {
			group.List = keep
			filtered = append(filtered, group)
		}
	}
	file.Comments = filtered
}

func ensureDir(path string) {
	if err := os.MkdirAll(path, 0o755); err != nil {
		panic(fmt.Errorf("mkdir %s: %w", path, err))
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func strLit(s string) *ast.BasicLit {
	return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)}
}

func sel(x ast.Expr, names ...string) ast.Expr {
	out := x
	for _, name := range names {
		out = &ast.SelectorExpr{X: out, Sel: ast.NewIdent(name)}
	}
	return out
}

func ptr(expr ast.Expr) ast.Expr {
	return &ast.StarExpr{X: expr}
}

func field(names []string, typ ast.Expr) *ast.Field {
	idents := make([]*ast.Ident, 0, len(names))
	for _, name := range names {
		idents = append(idents, ast.NewIdent(name))
	}
	return &ast.Field{Names: idents, Type: typ}
}

func importDecl(imports ...*ast.ImportSpec) *ast.GenDecl {
	specs := make([]ast.Spec, 0, len(imports))
	for _, imp := range imports {
		specs = append(specs, imp)
	}
	return &ast.GenDecl{Tok: token.IMPORT, Lparen: 1, Specs: specs}
}

func namedImport(alias, path string) *ast.ImportSpec {
	spec := &ast.ImportSpec{Path: strLit(path)}
	if alias != "" {
		spec.Name = ast.NewIdent(alias)
	}
	return spec
}

func typeDecl(specs ...*ast.TypeSpec) *ast.GenDecl {
	out := make([]ast.Spec, 0, len(specs))
	for _, spec := range specs {
		out = append(out, spec)
	}
	return &ast.GenDecl{Tok: token.TYPE, Specs: out}
}

func emptyStruct(name string) *ast.TypeSpec {
	return &ast.TypeSpec{
		Name: ast.NewIdent(name),
		Type: &ast.StructType{Fields: &ast.FieldList{}},
	}
}

func hasType(file *ast.File, name string) bool {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if ok && ts.Name != nil && ts.Name.Name == name {
				return true
			}
		}
	}
	return false
}

func hasFunc(file *ast.File, recvType, name string) bool {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Name.Name != name {
			continue
		}
		if recvType == "" {
			return true
		}
		if fn.Recv == nil || len(fn.Recv.List) == 0 {
			continue
		}
		if recvTypeName(fn.Recv.List[0].Type) == recvType {
			return true
		}
	}
	return false
}

func recvTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return recvTypeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return t.Sel.Name
	default:
		return ""
	}
}

func findFunc(file *ast.File, recvType, name string) *ast.FuncDecl {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Name.Name != name {
			continue
		}
		if recvType == "" {
			return fn
		}
		if fn.Recv == nil || len(fn.Recv.List) == 0 {
			continue
		}
		if recvTypeName(fn.Recv.List[0].Type) == recvType {
			return fn
		}
	}
	return nil
}

func findStructType(file *ast.File, name string) *ast.StructType {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Name == nil || ts.Name.Name != name {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if ok {
				return st
			}
		}
	}
	return nil
}

func structHasField(st *ast.StructType, name string) bool {
	if st == nil || st.Fields == nil {
		return false
	}
	for _, f := range st.Fields.List {
		for _, n := range f.Names {
			if n.Name == name {
				return true
			}
		}
	}
	return false
}

func hasImportPath(file *ast.File, path string) bool {
	want := strconv.Quote(path)
	for _, imp := range file.Imports {
		if imp.Path != nil && imp.Path.Value == want {
			return true
		}
	}
	return false
}

func addImport(file *ast.File, spec *ast.ImportSpec) {
	if hasImportPath(file, strings.Trim(spec.Path.Value, `"`)) {
		return
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			continue
		}
		gen.Specs = append(gen.Specs, spec)
		if gen.Lparen == 0 {
			gen.Lparen = 1
		}
		file.Imports = append(file.Imports, spec)
		return
	}
	file.Decls = append([]ast.Decl{importDecl(spec)}, file.Decls...)
	file.Imports = append(file.Imports, spec)
}

func appendDecl(file *ast.File, decl ast.Decl) {
	file.Decls = append(file.Decls, decl)
}

func comments(lines ...string) *ast.CommentGroup {
	list := make([]*ast.Comment, 0, len(lines))
	for _, line := range lines {
		list = append(list, &ast.Comment{Text: line})
	}
	return &ast.CommentGroup{List: list}
}
