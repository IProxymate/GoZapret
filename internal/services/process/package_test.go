package process_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IProxymate/GoZapret/internal/config"
	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/process"
	"github.com/IProxymate/GoZapret/internal/services/strategy"
)

// TestFlowsealPackage checks a local release without starting the driver.
func TestFlowsealPackage(t *testing.T) {
	source := os.Getenv("GOZAPRET_TEST_ASSETS")
	if source == "" {
		t.Skip("set GOZAPRET_TEST_ASSETS to a Flowseal 2.0.0 directory")
	}
	assets := domain.AssetsPath(source)
	work := t.TempDir()
	if err := config.NewWorkspaceManager(work).PrepareWorkingDirectory(assets, work); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"bin/winws2.exe", "lua/blobs.lua", "lists/list-general.txt"} {
		if _, err := os.Stat(filepath.Join(work, rel)); err != nil {
			t.Fatal(err)
		}
	}
	strategies, err := strategy.NewLoader(strategy.NewDescriptionGenerator()).LoadFromPath(assets)
	if err != nil {
		t.Fatal(err)
	}
	if len(strategies) != 24 {
		t.Fatalf("2.0.0: got %d strategies, want 24", len(strategies))
	}
	parser := process.NewBatParser()
	for _, candidate := range strategies {
		t.Run(candidate.Name.String(), func(t *testing.T) {
			args, err := parser.Parse(candidate.BatFile, assets)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(args, " "), "--lua-init=") {
				t.Fatal("missing Lua initialization")
			}
		})
	}
}
