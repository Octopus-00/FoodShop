package main

import (
	"path/filepath"
	"testing"

	"foodshop/api/internal/config"
)

func TestParseOptionsRequiresExplicitMatchingConfiguration(t *testing.T) {
	root := t.TempDir()
	report := filepath.Join(t.TempDir(), "report.json")
	cfg := config.Config{DBName: "foodshop_test", StorageRoot: root}
	valid := []string{"--dry-run", "--report", report, "--storage-root", root, "--database-name", "foodshop_test"}
	option, err := parseOptions(valid, cfg, "1")
	if err != nil || !option.dryRun || option.databaseName != "foodshop_test" || option.storageRoot != root || option.report != report {
		t.Fatalf("option=%+v err=%v", option, err)
	}
	for _, test := range []struct {
		name  string
		args  []string
		optIn string
	}{
		{"no opt-in", valid, ""},
		{"wrong database", []string{"--report", report, "--storage-root", root, "--database-name", "production"}, "1"},
		{"wrong storage", []string{"--report", report, "--storage-root", t.TempDir(), "--database-name", "foodshop_test"}, "1"},
		{"missing report", []string{"--storage-root", root, "--database-name", "foodshop_test"}, "1"},
		{"report inside storage", []string{"--report", filepath.Join(root, "report.json"), "--storage-root", root, "--database-name", "foodshop_test"}, "1"},
		{"positional", append(valid, "unexpected"), "1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parseOptions(test.args, cfg, test.optIn); err == nil {
				t.Fatal("unsafe options accepted")
			}
		})
	}
}

func TestRequireExistingDirectory(t *testing.T) {
	if err := requireExistingDirectory(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := requireExistingDirectory(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing storage root accepted")
	}
}
