package migrations

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCompareMigrationVersions(t *testing.T) {
	tests := []struct {
		name              string
		expected, applied []string
		wantError         bool
	}{
		{"exact", []string{"010_base", "011_stock", "011_1_fix"}, []string{"010_base", "011_1_fix", "011_stock"}, false},
		{"missing", []string{"010_base", "011_1_fix"}, []string{"010_base"}, true},
		{"unexpected", []string{"010_base"}, []string{"010_base", "999_unknown"}, true},
		{"duplicate_applied", []string{"010_base"}, []string{"010_base", "010_base"}, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := compareMigrationVersions(test.expected, test.applied)
			if errors.Is(err, ErrSchemaNotCurrent) != test.wantError {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func TestListFilesPreservesSubMigrationVersion(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"012_after.sql", "011_1_fix.sql", "011_base.sql"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("SELECT 1;\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files, err := NewRunner(nil, dir).ListFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files[0] != "011_base.sql" || files[1] != "011_1_fix.sql" || files[2] != "012_after.sql" {
		t.Fatalf("files=%v", files)
	}
}
