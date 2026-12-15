package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func backupDeletedAPI(fset *token.FileSet, rootDir, cmdDir, name, namex, path2 string) {
	typesCode := extractTypesCode(fset, rootDir, name, path2)
	serviceCode := extractServiceMethodCode(fset, rootDir, name, namex, path2)
	routeCode, handlerCode := extractHandlerCode(fset, rootDir, name, namex, path2)
	if typesCode == "" && serviceCode == "" && routeCode == "" && handlerCode == "" {
		return
	}

	outPath := nextBackupFile(cmdDir, name, path2)
	var b strings.Builder
	fmt.Fprintf(&b, "// backup module=%s api=%s\n", name, path2)
	fmt.Fprintf(&b, "// deleted_at=%s\n\n", time.Now().Format("2006-01-02 15:04:05"))

	b.WriteString("// ===== types =====\n")
	if typesCode != "" {
		b.WriteString(typesCode)
		if !strings.HasSuffix(typesCode, "\n") {
			b.WriteByte('\n')
		}
	} else {
		b.WriteString("// (empty)\n")
	}
	b.WriteByte('\n')

	b.WriteString("// ===== service =====\n")
	if serviceCode != "" {
		b.WriteString(serviceCode)
		if !strings.HasSuffix(serviceCode, "\n") {
			b.WriteByte('\n')
		}
	} else {
		b.WriteString("// (empty)\n")
	}
	b.WriteByte('\n')

	b.WriteString("// ===== handler =====\n")
	if routeCode != "" {
		b.WriteString("// route\n")
		b.WriteString(routeCode)
		if !strings.HasSuffix(routeCode, "\n") {
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	if handlerCode != "" {
		b.WriteString(handlerCode)
		if !strings.HasSuffix(handlerCode, "\n") {
			b.WriteByte('\n')
		}
	} else if routeCode == "" {
		b.WriteString("// (empty)\n")
	}

	if err := os.WriteFile(outPath, []byte(b.String()), 0o644); err != nil {
		panic(fmt.Errorf("write backup %s: %w", outPath, err))
	}
	fmt.Printf("backup %s\n", outPath)
}

func nextBackupFile(cmdDir, name, path2 string) string {
	dir := filepath.Join(cmdDir, "backup")
	ensureDir(dir)
	ts := time.Now().Format("20060102_150405")
	base := fmt.Sprintf("%s_%s_%s", name, path2, ts)
	// 使用 .txt，避免 swag/go 工具把备份片段当成源码解析。
	path := filepath.Join(dir, base+".txt")
	for i := 1; fileExists(path); i++ {
		path = filepath.Join(dir, fmt.Sprintf("%s_%d.txt", base, i))
	}
	return path
}

func formatASTNode(fset *token.FileSet, node any) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, node); err != nil {
		return fmt.Sprintf("// format error: %v\n", err)
	}
	return buf.String()
}

func extractTypesCode(fset *token.FileSet, rootDir, name, path2 string) string {
	path := filepath.Join(rootDir, "service", name, "types.go")
	if !fileExists(path) {
		return ""
	}
	file, err := parseGoFile(fset, path)
	if err != nil {
		panic(fmt.Errorf("parse %s: %w", path, err))
	}
	var parts []string
	for _, typeName := range []string{path2 + "Req", path2 + "Resp"} {
		if decl := findTypeGenDecl(file, typeName); decl != nil {
			parts = append(parts, formatASTNode(fset, decl))
		}
	}
	return strings.Join(parts, "\n\n")
}

func extractServiceMethodCode(fset *token.FileSet, rootDir, name, namex, path2 string) string {
	path := filepath.Join(rootDir, "service", name, name+".go")
	if !fileExists(path) {
		return ""
	}
	file, err := parseGoFile(fset, path)
	if err != nil {
		panic(fmt.Errorf("parse %s: %w", path, err))
	}
	fn := findFunc(file, namex+"Service", path2)
	if fn == nil {
		return ""
	}
	return formatASTNode(fset, fn)
}

func extractHandlerCode(fset *token.FileSet, rootDir, name, namex, path2 string) (routeCode, handlerCode string) {
	path := filepath.Join(rootDir, "handler", name, name+".go")
	if !fileExists(path) {
		return "", ""
	}
	file, err := parseGoFile(fset, path)
	if err != nil {
		panic(fmt.Errorf("parse %s: %w", path, err))
	}
	handlerType := namex + "Handler"
	methodName := lowerFirst(path2)

	startFn := findFunc(file, handlerType, "Start")
	if startFn != nil && startFn.Body != nil {
		suffix := "/" + path2
		for _, stmt := range startFn.Body.List {
			route, ok := routePathFromStmt(stmt)
			if ok && strings.HasSuffix(route, suffix) {
				// 直接拼路由语句，避免沿用旧 Pos 导致 format 拆行。
				routeCode = fmt.Sprintf("h.svc.Router.POST(%q, h.%s)", route, methodName)
				break
			}
		}
	}

	fn := findFunc(file, handlerType, methodName)
	if fn != nil {
		handlerCode = formatASTNode(fset, fn)
	}
	return routeCode, handlerCode
}

func findTypeGenDecl(file *ast.File, name string) *ast.GenDecl {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if ok && ts.Name != nil && ts.Name.Name == name {
				if len(gen.Specs) == 1 {
					return gen
				}
				return &ast.GenDecl{
					Doc:   ts.Doc,
					Tok:   token.TYPE,
					Specs: []ast.Spec{ts},
				}
			}
		}
	}
	return nil
}
