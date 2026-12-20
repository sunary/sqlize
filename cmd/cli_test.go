package main

import (
	"bytes"
	"database/sql"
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
	if !strings.Contains(out, "database_version: 1") || !strings.Contains(out, "database_drift: ok") {
		t.Fatalf("status output =\n%s", out)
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
