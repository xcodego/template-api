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

// gen 标记：生成器写入，删除时只动带此标记的声明，避免误删手工代码。
const genMarkerComment = "// codegen:deletable"

func commentGroupHasGenMarker(cg *ast.CommentGroup) bool {
	if cg == nil {
		return false
	}
	for _, c := range cg.List {
		if strings.TrimSpace(c.Text) == genMarkerComment {
			return true
		}
	}
	return false
}

func funcHasGenMarker(fn *ast.FuncDecl) bool {
	return fn != nil && commentGroupHasGenMarker(fn.Doc)
}

func typeHasGenMarker(gen *ast.GenDecl, ts *ast.TypeSpec) bool {
	return commentGroupHasGenMarker(gen.Doc) || (ts != nil && commentGroupHasGenMarker(ts.Doc))
}

func findTypeDecl(file *ast.File, name string) (*ast.GenDecl, *ast.TypeSpec) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if ok && ts.Name != nil && ts.Name.Name == name {
				return gen, ts
			}
		}
	}
	return nil, nil
}

// injectGenMarkerBefore 在已有声明前插入 codegen:deletable 标记。
// 不用 AST Doc：无 Pos 的注释经 go/printer 会错挂到 package。
func injectGenMarkerBefore(fset *token.FileSet, path string, pos token.Pos) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	offset := fset.PositionFor(pos, false).Offset
	if offset < 0 || offset > len(src) {
		return fmt.Errorf("inject codegen marker: invalid offset in %s", path)
	}
	lineStart := offset
	for lineStart > 0 && src[lineStart-1] != '\n' {
		lineStart--
	}
	insert := []byte(genMarkerComment + "\n")
	out := make([]byte, 0, len(src)+len(insert))
	out = append(out, src[:lineStart]...)
	out = append(out, insert...)
	out = append(out, src[lineStart:]...)
	formatted, err := format.Source(out)
	if err != nil {
		return fmt.Errorf("format %s after codegen marker inject: %w", path, err)
	}
	if err := os.WriteFile(path, formatted, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// appendSourceDecl 在文件末尾追加带 codegen:deletable 的声明源码，再 gofmt。
func appendSourceDecl(path, declSrc string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	var b strings.Builder
	b.Write(src)
	if len(src) > 0 && src[len(src)-1] != '\n' {
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(genMarkerComment)
	b.WriteByte('\n')
	b.WriteString(strings.TrimSpace(declSrc))
	b.WriteByte('\n')
	formatted, err := format.Source([]byte(b.String()))
	if err != nil {
		return fmt.Errorf("format %s after append: %w\n----\n%s", path, err, b.String())
	}
	if err := os.WriteFile(path, formatted, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func declDocPos(gen *ast.GenDecl, ts *ast.TypeSpec) token.Pos {
	if gen.Doc != nil {
		return gen.Doc.Pos()
	}
	if ts.Doc != nil {
		return ts.Doc.Pos()
	}
	return gen.Pos()
}

func funcDocPos(fn *ast.FuncDecl) token.Pos {
	if fn.Doc != nil {
		return fn.Doc.Pos()
	}
	return fn.Pos()
}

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
