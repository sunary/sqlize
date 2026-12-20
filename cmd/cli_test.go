package main

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestCLIDiffPlanGenerateStatus(t *testing.T) {
	dir := t.TempDir()
	models := filepath.Join(dir, "models")
	migrations := filepath.Join(dir, "migrations")
	if err := os.Mkdir(models, 0755); err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join("..", "testdata", "mysql", "person.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(models, "person.sql"), schema, 0644); err != nil {
		t.Fatal(err)
	}

	diffOut := runCLI(t, "diff", "--migrations", migrations, "--models", models, "--from", "migrations", "--to", "models")
	if !strings.Contains(diffOut, "CREATE TABLE") || !strings.Contains(diffOut, "person") {
		t.Fatalf("diff output =\n%s", diffOut)
	}

	planOut := runCLI(t, "plan", "--migrations", migrations, "--models", models)
	if !strings.Contains(planOut, "create_table person") {
		t.Fatalf("plan output =\n%s", planOut)
	}

	genOut := runCLI(t, "generate", "add_person", "--migrations", migrations, "--models", models)
	if !strings.Contains(genOut, "wrote version 1") {
		t.Fatalf("generate output =\n%s", genOut)
	}
	if _, err := os.Stat(filepath.Join(migrations, "000001_add_person.up.sql")); err != nil {
		t.Fatal(err)
	}

	statusOut := runCLI(t, "status", "--migrations", migrations, "--models", models)
	if !strings.Contains(statusOut, "version: 1") || !strings.Contains(statusOut, "pending: none") {
		t.Fatalf("status output =\n%s", statusOut)
	}
	if !strings.Contains(statusOut, "models: present") || !strings.Contains(statusOut, "migrations: present") || !strings.Contains(statusOut, "models_migrations: ok") {
		t.Fatalf("status output =\n%s", statusOut)
	}

	again := runCLI(t, "generate", "noop", "--migrations", migrations, "--models", models)
	if strings.TrimSpace(again) != "no changes" {
		t.Fatalf("second generate output = %q", again)
	}
}

func TestCLIStatusDatabase(t *testing.T) {
	dir := t.TempDir()
	models := filepath.Join(dir, "models")
	migrations := filepath.Join(dir, "migrations")
	if err := os.Mkdir(models, 0755); err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join("..", "testdata", "sqlite", "person.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(models, "person.sql"), schema, 0644); err != nil {
		t.Fatal(err)
	}

	runCLI(t, "generate", "add_person", "--dialect", "sqlite", "--migrations", migrations, "--models", models)

	dbPath := filepath.Join(dir, "app.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, dirty BOOLEAN)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migrations (version, dirty) VALUES (1, 0)`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	out := runCLI(t, "status", "--dialect", "sqlite", "--migrations", migrations, "--models", models, "--db", dbPath)
	for _, want := range []string{
		"database_version: 1",
		"database_drift: ok",
		"pending: none",
		"models_migrations: ok",
		"database_migrations: ok",
		"models_database: ok",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("status output missing %q:\n%s", want, out)
		}
	}

	if err := os.WriteFile(filepath.Join(models, "person.sql"), []byte(strings.Replace(string(schema), "age        INTEGER,", "age        INTEGER,\n email      TEXT,", 1)), 0644); err != nil {
		t.Fatal(err)
	}
	mismatch := runCLI(t, "status", "--dialect", "sqlite", "--migrations", migrations, "--models", models, "--db", dbPath)
	if !strings.Contains(mismatch, "pending: ") || strings.Contains(mismatch, "pending: none") {
		t.Fatalf("status pending output =\n%s", mismatch)
	}
	if !strings.Contains(mismatch, "database_drift: ok") {
		t.Fatalf("status database output =\n%s", mismatch)
	}
	if !strings.Contains(mismatch, "models_database: ") || strings.Contains(mismatch, "models_database: ok") {
		t.Fatalf("status models/database output =\n%s", mismatch)
	}
}

func TestCLIBaseline(t *testing.T) {
	dir := t.TempDir()
	migrations := filepath.Join(dir, "migrations")
	dbPath := filepath.Join(dir, "app.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join("..", "testdata", "sqlite", "person.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	db.Close()

	out := runCLI(t, "baseline", "--dialect", "sqlite", "--migrations", migrations, "--db", dbPath)
	if !strings.Contains(out, "wrote version 1") {
		t.Fatalf("baseline output =\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(migrations, "000001_baseline.up.sql")); err != nil {
		t.Fatal(err)
	}

	statusOut := runCLI(t, "status", "--dialect", "sqlite", "--migrations", migrations, "--db", dbPath)
	if !strings.Contains(statusOut, "database_drift: ok") || !strings.Contains(statusOut, "database_migrations: ok") {
		t.Fatalf("status output =\n%s", statusOut)
	}
}

func TestCLIGooseLayout(t *testing.T) {
	dir := t.TempDir()
	models := filepath.Join(dir, "models")
	migrations := filepath.Join(dir, "migrations")
	if err := os.Mkdir(models, 0755); err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join("..", "testdata", "mysql", "person.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(models, "person.sql"), schema, 0644); err != nil {
		t.Fatal(err)
	}

	runCLI(t, "generate", "add_person", "--layout", "goose", "--migrations", migrations, "--models", models)
	data, err := os.ReadFile(filepath.Join(migrations, "000001_add_person.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "-- +goose Up") {
		t.Fatalf("goose migration =\n%s", data)
	}

	statusOut := runCLI(t, "status", "--migrations", migrations, "--models", models)
	if !strings.Contains(statusOut, "pending: none") {
		t.Fatalf("status output =\n%s", statusOut)
	}
}

func TestCLIGoModels(t *testing.T) {
	dir := t.TempDir()
	models := filepath.Join(dir, "models")
	migrations := filepath.Join(dir, "migrations")
	if err := os.Mkdir(models, 0755); err != nil {
		t.Fatal(err)
	}

	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	goMod := fmt.Sprintf("module example.com/app\n\ngo 1.22\n\nrequire github.com/sunary/sqlize v0.0.0\n\nreplace github.com/sunary/sqlize => %s\n", root)
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0644); err != nil {
		t.Fatal(err)
	}
	modelSrc := `package models

type Person struct {
	ID   int32  ` + "`sql:\"primary_key;auto_increment\"`" + `
	Name string ` + "`sql:\"type:VARCHAR(64)\"`" + `
}
`
	if err := os.WriteFile(filepath.Join(models, "person.go"), []byte(modelSrc), 0644); err != nil {
		t.Fatal(err)
	}

	diffOut := runCLI(t, "diff", "--migrations", migrations, "--models", models, "--from", "migrations", "--to", "models")
	if !strings.Contains(diffOut, "CREATE TABLE") || !strings.Contains(diffOut, "person") {
		t.Fatalf("diff output =\n%s", diffOut)
	}

	planOut := runCLI(t, "plan", "--migrations", migrations, "--models", models)
	if !strings.Contains(planOut, "create_table person") {
		t.Fatalf("plan output =\n%s", planOut)
	}

	genOut := runCLI(t, "generate", "add_person", "--migrations", migrations, "--models", models)
	if !strings.Contains(genOut, "wrote version 1") {
		t.Fatalf("generate output =\n%s", genOut)
	}

	statusOut := runCLI(t, "status", "--migrations", migrations, "--models", models)
	if !strings.Contains(statusOut, "pending: none") {
		t.Fatalf("status output =\n%s", statusOut)
	}
}

func runCLI(t *testing.T, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("sqlize %s failed (%d): %s", strings.Join(args, " "), code, stderr.String())
	}
	return stdout.String()
}
