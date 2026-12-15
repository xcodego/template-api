package main

import (
	"fmt"
	"go/format"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// syncHandlerFile 按模块重写 handler 文件，保证 swag 注释贴在对应方法上。
// go/printer 对无 Pos 的 Doc 注释会错挂到 Start()，所以这里用源码拼装后再 format。
func syncHandlerFile(fset *token.FileSet, rootDir, module, name string, apis []apiItem) {
	if len(apis) == 0 {
		return
	}
	namex := upperFirst(name)
	dir := filepath.Join(rootDir, "handler", name)
	ensureDir(dir)
	path := filepath.Join(dir, name+".go")

	existingBodies := map[string]string{}
	if fileExists(path) {
		file, err := parseGoFile(fset, path)
		if err != nil {
			panic(fmt.Errorf("parse %s: %w", path, err))
		}
		handlerType := namex + "Handler"
		for _, api := range apis {
			methodName := lowerFirst(api.Path2)
			fn := findFunc(file, handlerType, methodName)
			if fn == nil {
				continue
			}
			clone := *fn
			clone.Doc = nil
			existingBodies[api.Path2] = strings.TrimSpace(formatASTNode(fset, &clone))
		}
	}

	serviceAlias := name + "Service"
	var b strings.Builder
	fmt.Fprintf(&b, "package %sHandler\n\n", name)
	b.WriteString("import (\n")
	fmt.Fprintf(&b, "\t%q\n", module+"/errcode")
	fmt.Fprintf(&b, "\t%q\n", module+"/repo")
	fmt.Fprintf(&b, "\t%s %q\n", serviceAlias, module+"/service/"+name)
	fmt.Fprintf(&b, "\t%q\n", module+"/svc")
	b.WriteString("\t\"net/http\"\n\n")
	b.WriteString("\t\"github.com/gin-gonic/gin\"\n")
	b.WriteString(")\n\n")

	fmt.Fprintf(&b, "type %sHandler struct {\n", namex)
	b.WriteString("\tsvc     *svc.Context\n")
	fmt.Fprintf(&b, "\tservice *%s.%sService\n", serviceAlias, namex)
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "func New%sHandler(svc *svc.Context, repo *repo.Repo) *%sHandler {\n", namex, namex)
	fmt.Fprintf(&b, "\treturn &%sHandler{\n", namex)
	b.WriteString("\t\tsvc:     svc,\n")
	fmt.Fprintf(&b, "\t\tservice: %s.New%sService(svc, repo),\n", serviceAlias, namex)
	b.WriteString("\t}\n}\n\n")

	fmt.Fprintf(&b, "func (h *%sHandler) Start() {\n", namex)
	for _, api := range apis {
		fmt.Fprintf(&b, "\th.svc.Router.POST(\"/%s/%s\", h.%s)\n", api.Path1, api.Path2, lowerFirst(api.Path2))
	}
	b.WriteString("}\n")

	for _, api := range apis {
		b.WriteByte('\n')
		b.WriteString(swaggerCommentBlock(api, serviceAlias))
		if body, ok := existingBodies[api.Path2]; ok {
			b.WriteString(body)
		} else {
			b.WriteString(defaultHandlerMethodSource(api, namex, serviceAlias))
		}
		b.WriteByte('\n')
	}

	formatted, err := format.Source([]byte(b.String()))
	if err != nil {
		panic(fmt.Errorf("format handler %s: %w\n----\n%s", name, err, b.String()))
	}
	if err := os.WriteFile(path, formatted, 0o644); err != nil {
		panic(fmt.Errorf("write %s: %w", path, err))
	}
}

func swaggerCommentBlock(api apiItem, serviceAlias string) string {
	route := "/" + api.Path1 + "/" + api.Path2
	reqType := api.Path2 + "Req"
	respType := api.Path2 + "Resp"
	var b strings.Builder
	fmt.Fprintf(&b, "// @Router %s [post]\n", route)
	fmt.Fprintf(&b, "// @Tags %s\n", api.Category)
	fmt.Fprintf(&b, "// @Summary %s\n", api.Desc)
	b.WriteString("// @Security ApiKeyAuth\n")
	fmt.Fprintf(&b, "// @Param body body %s.%s true \"请求参数\"\n", serviceAlias, reqType)
	fmt.Fprintf(&b, "// @Success 200 {object} %s.%s \"响应数据\"\n", serviceAlias, respType)
	return b.String()
}

func defaultHandlerMethodSource(api apiItem, namex, serviceAlias string) string {
	methodName := lowerFirst(api.Path2)
	reqType := api.Path2 + "Req"
	var b strings.Builder
	fmt.Fprintf(&b, "func (h *%sHandler) %s(c *gin.Context) {\n", namex, methodName)
	fmt.Fprintf(&b, "\tvar req %s.%s\n", serviceAlias, reqType)
	b.WriteString("\tif err := c.ShouldBindJSON(&req); err != nil {\n")
	b.WriteString("\t\tc.JSON(http.StatusOK, errcode.InvalidParams.WithData(err.Error()))\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\tctx := c.Request.Context()\n")
	fmt.Fprintf(&b, "\tresp, err := h.service.%s(ctx, &req)\n", api.Path2)
	b.WriteString("\tif err != nil {\n")
	b.WriteString("\t\tc.Error(err)\n")
	b.WriteString("\t\treturn\n")
	b.WriteString("\t}\n")
	b.WriteString("\tc.JSON(http.StatusOK, errcode.Success.WithData(resp))\n")
	b.WriteString("}")
	return b.String()
}
