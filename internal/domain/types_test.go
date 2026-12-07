package domain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssetsPathRejectsLegacyExecutable(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "winws.exe"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	err := AssetsPath(dir).Validate()
	if err == nil || !strings.Contains(err.Error(), "winws2.exe") {
		t.Fatalf("expected missing winws2.exe, got %v", err)
	}
}
