package process_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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
	work := filepath.Join(t.TempDir(), "Копия ресурсов")
	manager := config.NewManager(filepath.Join(t.TempDir(), "config.json"), "test")
	if err := manager.Load(); err != nil {
		t.Fatal(err)
	}
	if err := manager.SetWorkingDir(work); err != nil {
		t.Fatal(err)
	}
	if err := manager.SetAssetsPath(assets); err != nil {
		t.Fatal(err)
	}
	excluded := filepath.Join(manager.GetHostsDir(), "ipset-exclusions.txt")
	for path, value := range map[string]string{manager.GetExtraListPath(): "included.example", manager.GetExcludeListPath(): "excluded.example", manager.GetCustomIpsetPath(): "192.0.2.17/32", excluded: "198.51.100.27/32"} {
		if err := os.WriteFile(path, []byte(value+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"none", "any", "loaded"} {
		if err := manager.SetIpsetMode(mode); err != nil {
			t.Fatal(err)
		}
		if err := manager.PrepareWorkingDirectory(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(work, "lists", "ipset-all.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if (mode == "any" && len(data) != 0) || (mode == "none" && strings.TrimSpace(string(data)) != "203.0.113.113/32") || (mode == "loaded" && !slices.Contains(strings.Fields(string(data)), "192.0.2.17/32")) {
			t.Fatalf("incorrect ipset content for mode %s", mode)
		}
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
			args = process.NewArgsBuilder(manager).Build(args, filepath.Join(work, "bin"), domain.GameFilterDisabled)
			template, err := parser.ReadTemplate(candidate.BatFile, assets)
			if err != nil {
				t.Fatal(err)
			}
			c := domain.CustomStrategy{Schema: 1, ID: domain.NewStrategyID(), Name: "Копия", Template: candidate.BatFile}
			for _, name := range template.Names {
				c.Rules = append(c.Rules, domain.Rule{Source: name})
			}
			s := c.Strategy()
			copyArgs, err := process.NewArgsBuilder(manager).Prepare(&s, parser, assets, filepath.Join(work, "bin"), domain.GameFilterDisabled)
			if err != nil || !slices.Equal(args, copyArgs) {
				t.Fatalf("JSON copy changed arguments: %v", err)
			}
			for i, r := range c.Rules {
				ds, err := template.Processing(r.Source)
				if err != nil {
					t.Fatalf("block %s: %v", r.Source, err)
				}
				c.Rules[i].Processing = ds
			}
			edited := c.Strategy()
			roundTrip, err := process.NewArgsBuilder(manager).Prepare(&edited, parser, assets, filepath.Join(work, "bin"), domain.GameFilterDisabled)
			if err != nil || !slices.Equal(roundTrip, args) {
				t.Fatalf("processing editor changed original arguments: %v", err)
			}
			if _, err := process.MakeBatch(copyArgs, work, manager.GetHostsDir(), assets); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"--hostlist=" + manager.GetExtraListPath(), "--hostlist-exclude=" + manager.GetExcludeListPath(), "--ipset-exclude=" + excluded, "--ipset=" + filepath.Join(work, "lists", "ipset-all.txt")} {
				if !slices.Contains(args, want) {
					t.Errorf("missing argument %s", want)
				}
			}
			if strings.Contains(strings.Join(args, " "), "%") {
				t.Fatalf("unresolved variable in %v", args)
			}
			if os.Getenv("GOZAPRET_TEST_DRY_RUN") == "1" {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, filepath.Join(work, "bin", domain.WinwsExecutable), append([]string{"--dry-run"}, args...)...)
				cmd.Dir = filepath.Join(work, "bin")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("dry run: %v: %s", err, output)
				}
			}
			if !strings.Contains(strings.Join(args, " "), "--lua-init=") {
				t.Fatal("missing Lua initialization")
			}
		})
	}
}
