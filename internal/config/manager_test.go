package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/IProxymate/GoZapret/internal/domain"
)

func testManager(t *testing.T) *Manager {
	t.Helper()
	m := NewManager(filepath.Join(t.TempDir(), "config.json"), "3.1")
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}
	return m
}

func makeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func contents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func testAssets(t *testing.T) domain.AssetsPath {
	t.Helper()
	root := filepath.Join(t.TempDir(), "Комплект с пробелами")
	for _, file := range []string{"bin/winws2.exe", "lua/blobs.lua", "lua/zapret-lib.lua", "lua/zapret-antidpi.lua", "lists/list-general.txt", "general.bat"} {
		makeFile(t, filepath.Join(root, file), "sample")
	}
	makeFile(t, filepath.Join(root, "service.bat"), `set "LOCAL_VERSION=2.0.5"`)
	return domain.AssetsPath(root)
}

func TestMigrationAndVersionIsolation(t *testing.T) {
	m := testManager(t)
	makeFile(t, m.configPath, `{"version":"legacy","game_filter":true}`)
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}
	if m.GetGameFilterMode() != "udp" || m.GetConfig().ConfigVersion != 1 || m.GetVersion() != "" {
		t.Fatal(m.GetConfig())
	}
	if err := m.SetVersion("2.0"); err != nil {
		t.Fatal(err)
	}
	m = NewManager(m.configPath, "3.2")
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}
	if m.GetVersion() != "2.0" || m.GetConfig().Version != "3.2" {
		t.Fatal(m.GetConfig())
	}
}

func TestCorruptAndUnknownConfig(t *testing.T) {
	m := testManager(t)
	makeFile(t, m.configPath, `{"incomplete":`)
	if err := m.Load(); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(m.configPath + ".broken-*")
	if m.CanSyncAutostart() {
		t.Fatal("autostart sync allowed after corrupt configuration")
	}
	if len(files) != 1 || contents(t, files[0]) != `{"incomplete":` {
		t.Fatal("original not preserved")
	}
	const future = `{"config_version":99}`
	makeFile(t, m.configPath, future)
	if m.Load() == nil || m.Save() == nil || contents(t, m.configPath) != future {
		t.Fatal("unsupported configuration overwritten")
	}
}

func TestFailedWritePreservesPublishedState(t *testing.T) {
	m := testManager(t)
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	before := *m.GetConfig()
	data := contents(t, m.configPath)
	if m.SetIpsetMode("invalid") == nil || *m.GetConfig() != before || contents(t, m.configPath) != data {
		t.Fatal("invalid setting leaked")
	}
	m.configPath = t.TempDir() // A directory cannot be replaced with a file.
	if m.SetIpsetMode("loaded") == nil || *m.GetConfig() != before {
		t.Fatal("failed commit leaked")
	}
	if files, _ := filepath.Glob(filepath.Join(filepath.Dir(m.configPath), ".gozapret-*")); len(files) != 0 {
		t.Fatal(files)
	}
}

type fakeAuto struct{ enabled, refuse, ignore bool }

func (a *fakeAuto) IsAutoStartEnabled() (bool, error) { return a.enabled, nil }
func (a *fakeAuto) SetAutoStart(on bool) error {
	if a.refuse {
		return errors.New("permission denied")
	}
	if !a.ignore {
		a.enabled = on
	}
	return nil
}

func TestAtomicSettings(t *testing.T) {
	m := testManager(t)
	if err := m.SetAutoStart(false); err != nil {
		t.Fatal(err)
	}
	if err := m.InstallPackage(testAssets(t)); err != nil {
		t.Fatal(err)
	}
	before := *m.GetConfig()
	if before.AssetsVersion != "2.0.5" {
		t.Fatal(before)
	}
	data := contents(t, m.configPath)
	s := Settings{AssetsPath: testAssets(t), Engine: m.GetEngineOptions(), AutoStart: true}
	auto := &fakeAuto{}
	checkFailure := func() {
		t.Helper()
		if err := m.ApplySettings(s, auto); err == nil {
			t.Fatal("expected failure")
		}
		if auto.enabled || *m.GetConfig() != before || contents(t, m.configPath) != data {
			t.Fatal("settings changed after failure")
		}
		if dirs, _ := filepath.Glob(filepath.Join(filepath.Dir(m.configPath), "working-*")); len(dirs) != 1 {
			t.Fatal(dirs)
		}
	}
	s.Engine.GameBlob = "missing.bin"
	checkFailure()
	s.Engine.GameBlob = ""
	auto.refuse = true
	checkFailure()
	auto.refuse = false
	auto.ignore = true
	checkFailure()
	auto.ignore = false
	if err := m.ApplySettings(s, auto); err != nil {
		t.Fatal(err)
	}
	if !auto.enabled || !m.GetAutoStart() || m.GetAssetsPath() != s.AssetsPath {
		t.Fatal("not applied")
	}
	m.configPath = t.TempDir()
	if m.SetAutoStartWithService(false, auto) == nil || !auto.enabled || !m.GetAutoStart() {
		t.Fatal("autostart was not restored")
	}
}

func TestProfileRoundtripAndFailure(t *testing.T) {
	m := testManager(t)
	if err := m.InstallPackage(testAssets(t)); err != nil {
		t.Fatal(err)
	}
	p, err := m.SnapshotProfile("Основной")
	if err != nil {
		t.Fatal(err)
	}
	p.Strategy = "general"
	p.Domains = "one.example\r\n"
	p.Exclusions = "excluded.example"
	p.Networks = "192.0.2.1/32"
	p.ExcludedNetworks = "198.51.100.1"
	p.IpsetMode = "loaded"
	q := p
	q.Name = "Игры"
	q.Domains = "two.example"
	q.Networks = "192.0.2.2/32"
	q.Engine.TCP = "1234"
	q.GameFilter = domain.GameFilterTCP
	for _, profile := range []Profile{p, q} {
		if err = m.SaveProfile(profile); err != nil {
			t.Fatal(err)
		}
	}
	profiles, err := m.Profiles()
	if err != nil || len(profiles) != 2 || profiles[0] != p || profiles[1] != q {
		t.Fatal(profiles, err)
	}
	for _, profile := range []Profile{p, q, p} {
		if err = m.ApplyProfile(profile); err != nil {
			t.Fatal(err)
		}
		if got, e := m.SnapshotProfile(profile.Name); e != nil || got != profile {
			t.Fatal(got, e)
		}
		if !strings.Contains(contents(t, filepath.Join(m.GetWorkingDir(), "lists", "ipset-all.txt")), profile.Networks) {
			t.Fatal("IPSet not updated")
		}
	}
	m.configPath = filepath.Dir(m.configPath)
	if m.ApplyProfile(q) == nil {
		t.Fatal("expected write failure")
	}
	if got, e := m.SnapshotProfile(p.Name); e != nil || got != p {
		t.Fatal(got, e)
	}
}

func TestReadersSeeLastCommit(t *testing.T) {
	m := testManager(t)
	if err := m.SetAutoStart(false); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	inside, release, read := make(chan struct{}), make(chan struct{}), make(chan bool, 1)
	wg.Add(1)
	go func() {
		defer wg.Done()
		err := m.UpdateConfig(func(c *domain.Config) { c.AutoStart = true; close(inside); <-release })
		if err != nil {
			t.Error(err)
		}
	}()
	<-inside
	go func() { read <- m.GetAutoStart() }()
	select {
	case v := <-read:
		if v {
			t.Error("uncommitted value")
		}
	case <-time.After(2 * time.Second):
		t.Error("readers blocked")
	}
	close(release)
	wg.Wait()
	if !m.GetAutoStart() {
		t.Fatal("missing commit")
	}
}
