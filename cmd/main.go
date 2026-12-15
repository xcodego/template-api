package main

import (
	"fmt"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/goccy/go-yaml"
)

type Config struct {
	Apis []string `yaml:"apis"`
}

type apiItem struct {
	Name     string
	Namex    string
	Path1    string
	Path2    string
	Category string
	Desc     string
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func resolveDirs() (cmdDir, rootDir string) {
	if _, err := os.Stat("./api.yaml"); err == nil {
		return ".", ".."
	}
	if _, err := os.Stat("./cmd/api.yaml"); err == nil {
		return "./cmd", "."
	}
	panic("cannot find api.yaml in current directory or ./cmd")
}

func readModuleName(rootDir string) string {
	data, err := os.ReadFile(filepath.Join(rootDir, "go.mod"))
	if err != nil {
		panic(fmt.Errorf("read go.mod failed: %w", err))
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	panic("module name not found in go.mod")
}

func runCmd(rootDir string, name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Dir = rootDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		panic(err)
	}
}

func parseAPI(raw string) apiItem {
	sp := strings.Split(raw, "@")
	if len(sp) != 4 {
		panic("invalid api config: " + raw)
	}
	pathParts := strings.Split(sp[1], "/")
	if len(pathParts) != 3 {
		panic("invalid api path: " + sp[1])
	}
	return apiItem{
		Name:     sp[0],
		Namex:    upperFirst(sp[0]),
		Path1:    pathParts[1],
		Path2:    pathParts[2],
		Category: sp[2],
		Desc:     sp[3],
	}
}

func main() {
	cmdDir, rootDir := resolveDirs()
	moduleName := readModuleName(rootDir)

	data, err := os.ReadFile(filepath.Join(cmdDir, "api.yaml"))
	if err != nil {
		panic(fmt.Errorf("read api.yaml: %w", err))
	}
	config := &Config{}
	if err := yaml.Unmarshal(data, config); err != nil {
		panic(fmt.Errorf("unmarshal api.yaml: %w", err))
	}

	desired := map[string]map[string]apiItem{}
	moduleOrder := make([]string, 0)
	moduleApis := map[string][]apiItem{}
	apis := make([]apiItem, 0, len(config.Apis))
	for _, raw := range config.Apis {
		item := parseAPI(raw)
		apis = append(apis, item)
		if desired[item.Name] == nil {
			desired[item.Name] = map[string]apiItem{}
			moduleOrder = append(moduleOrder, item.Name)
		}
		desired[item.Name][item.Path2] = item
		moduleApis[item.Name] = append(moduleApis[item.Name], item)
	}

	fset := token.NewFileSet()
	for _, item := range apis {
		ensureServiceSkeleton(fset, rootDir, moduleName, item.Name, item.Namex)
		ensureTypesSkeleton(fset, rootDir, item.Name)
		ensureReqResp(fset, rootDir, item.Name, item.Path2)
		ensureServiceMethod(fset, rootDir, item.Name, item.Namex, item.Path2)
		ensureRouter(fset, rootDir, moduleName, item.Name, item.Namex)
	}
	for _, name := range moduleOrder {
		syncHandlerFile(fset, rootDir, moduleName, name, moduleApis[name])
	}

	syncRemoved(fset, rootDir, cmdDir, moduleName, desired)

	runCmd(rootDir, "go", "mod", "tidy")
	runCmd(rootDir, "swag", "init", "--parseDependency", "-g", "main.go")
	fmt.Println("***********************done***********************")
}
