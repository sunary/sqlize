package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sunary/sqlize"
)

func loadModels(s *sqlize.Sqlize, cfg config, path string) error {
	if isGoModels(path) {
		schema, err := schemaFromGoModels(path, cfg)
		if err != nil {
			return err
		}
		return s.FromString(schema)
	}
	return s.FromSQLPath(path)
}

func isGoModels(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	if !info.IsDir() {
		return strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go")
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			return true
		}
	}
	return false
}

func schemaFromGoModels(path string, cfg config) (string, error) {
	pkgDir, err := modelsPackageDir(path)
	if err != nil {
		return "", err
	}

	pkgName, structs, err := exportedStructs(pkgDir)
	if err != nil {
		return "", err
	}
	if pkgName == "main" {
		return "", fmt.Errorf("models package cannot be package main: %s", pkgDir)
	}
	if len(structs) == 0 {
		return "", fmt.Errorf("no exported structs found in %s", pkgDir)
	}

	modRoot, modPath, err := findModule(pkgDir)
	if err != nil {
		return "", err
	}
	importPath, err := packageImportPath(modRoot, modPath, pkgDir)
	if err != nil {
		return "", err
	}

	loaderDir, err := os.MkdirTemp("", "sqlize-loader-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(loaderDir)

	if err := os.WriteFile(filepath.Join(loaderDir, "main.go"), []byte(goModelsLoader(importPath, structs, cfg)), 0644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(loaderDir, "go.mod"), []byte(loaderGoMod(modRoot, modPath)), 0644); err != nil {
		return "", err
	}
	if err := runGo(loaderDir, "mod", "tidy"); err != nil {
		return "", err
	}

	cmd := exec.Command("go", "run", ".")
	cmd.Dir = loaderDir
	cmd.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("load Go models: %s", msg)
	}
	return stdout.String(), nil
}

func loaderGoMod(modRoot, modPath string) string {
	sqlizeVersion := "v0.0.0"
	replaces := make([]string, 0)
	if data, err := os.ReadFile(filepath.Join(modRoot, "go.mod")); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "require github.com/sunary/sqlize ") {
				fields := strings.Fields(trim)
				if len(fields) >= 3 {
					sqlizeVersion = fields[2]
				}
			}
			if strings.HasPrefix(trim, "github.com/sunary/sqlize ") {
				fields := strings.Fields(trim)
				if len(fields) >= 2 {
					sqlizeVersion = fields[1]
				}
			}
			if strings.HasPrefix(trim, "replace ") {
				replaces = append(replaces, trim)
			}
		}
	}

	var b strings.Builder
	b.WriteString("module sqlize.local/loader\n\ngo 1.22\n\n")
	b.WriteString("require (\n")
	b.WriteString("\tgithub.com/sunary/sqlize ")
	b.WriteString(sqlizeVersion)
	b.WriteByte('\n')
	b.WriteByte('\t')
	b.WriteString(modPath)
	b.WriteString(" v0.0.0\n")
	b.WriteString(")\n\n")
	b.WriteString("replace ")
	b.WriteString(modPath)
	b.WriteString(" => ")
	b.WriteString(modRoot)
	b.WriteByte('\n')
	for _, replace := range replaces {
		b.WriteString(replace)
		b.WriteByte('\n')
	}
	return b.String()
}

func runGo(dir string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("load Go models: %s", msg)
	}
	return nil
}

func modelsPackageDir(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return path, nil
	}
	return filepath.Dir(path), nil
}

func exportedStructs(dir string) (string, []string, error) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(info os.FileInfo) bool {
		name := info.Name()
		return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
	}, 0)
	if err != nil {
		return "", nil, err
	}
	if len(pkgs) == 0 {
		return "", nil, fmt.Errorf("no Go package found in %s", dir)
	}
	if len(pkgs) > 1 {
		return "", nil, fmt.Errorf("multiple Go packages found in %s", dir)
	}

	var pkgName string
	var structs []string
	for name, pkg := range pkgs {
		pkgName = name
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.TYPE {
					continue
				}
				for _, spec := range gen.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok || !ts.Name.IsExported() {
						continue
					}
					if _, ok := ts.Type.(*ast.StructType); ok {
						structs = append(structs, ts.Name.Name)
					}
				}
			}
		}
	}
	sort.Strings(structs)
	return pkgName, structs, nil
}

func findModule(start string) (string, string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", "", err
	}
	for {
		modFile := filepath.Join(dir, "go.mod")
		data, err := os.ReadFile(modFile)
		if err == nil {
			modPath, err := modulePath(string(data))
			if err != nil {
				return "", "", err
			}
			return dir, modPath, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", fmt.Errorf("go.mod not found for %s", start)
		}
		dir = parent
	}
}

func modulePath(goMod string) (string, error) {
	for _, line := range strings.Split(goMod, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module ")), nil
		}
	}
	return "", fmt.Errorf("module path not found in go.mod")
}

func packageImportPath(modRoot, modPath, pkgDir string) (string, error) {
	absPkg, err := filepath.Abs(pkgDir)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(modRoot, absPkg)
	if err != nil {
		return "", err
	}
	if rel == "." {
		return modPath, nil
	}
	if strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("models package %s is outside module %s", pkgDir, modRoot)
	}
	return modPath + "/" + filepath.ToSlash(rel), nil
}

func goModelsLoader(importPath string, structs []string, cfg config) string {
	var b strings.Builder
	b.WriteString("package main\n\n")
	b.WriteString("import (\n")
	b.WriteString("\t\"fmt\"\n")
	b.WriteString("\t\"os\"\n\n")
	b.WriteString("\t\"github.com/sunary/sqlize\"\n")
	b.WriteString(fmt.Sprintf("\tmodels %q\n", importPath))
	b.WriteString(")\n\n")
	b.WriteString("func main() {\n")
	b.WriteString("\topts := []sqlize.SqlizeOption{")
	b.WriteString(dialectOptionExpr(cfg.dialect))
	b.WriteString("}\n")
	if cfg.comment {
		b.WriteString("\topts = append(opts, sqlize.WithCommentGenerate())\n")
	}
	b.WriteString("\ts := sqlize.NewSqlize(opts...)\n")
	b.WriteString("\tif err := s.FromObjects(\n")
	for _, name := range structs {
		b.WriteString(fmt.Sprintf("\t\tmodels.%s{},\n", name))
	}
	b.WriteString("\t); err != nil {\n")
	b.WriteString("\t\tfmt.Fprintln(os.Stderr, err)\n")
	b.WriteString("\t\tos.Exit(1)\n")
	b.WriteString("\t}\n")
	b.WriteString("\tfmt.Print(s.StringUp())\n")
	b.WriteString("}\n")
	return b.String()
}

func dialectOptionExpr(dialect string) string {
	switch strings.ToLower(dialect) {
	case "postgres", "postgresql":
		return "sqlize.WithPostgresql()"
	case "sqlite", "sqlite3":
		return "sqlize.WithSqlite()"
	case "sqlserver", "mssql":
		return "sqlize.WithSqlserver()"
	default:
		return "sqlize.WithMysql()"
	}
}
