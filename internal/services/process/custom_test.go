package process

import (
	"github.com/IProxymate/GoZapret/internal/domain"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTemplatePreservesQuotedDisplayNames(t *testing.T) {
	dir := t.TempDir()
	data := `start "" winws2.exe --name="Discord Voice" --filter-udp=5000 --new --name="Discord Media" --filter-tcp=443`
	if err := os.WriteFile(filepath.Join(dir, "sample.bat"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	tpl, err := NewBatParser().ReadTemplate("sample.bat", domain.AssetsPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	for key, name := range map[string]string{"Discord": "Discord Voice", "Discord (2)": "Discord Media"} {
		args := tpl.BlockArguments(key)
		if len(args) != 2 || args[0] != "--name="+name {
			t.Fatalf("%s: %v", key, args)
		}
	}
}

func TestTemplateRoundtripAndExport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Копия ресурсов")
	bin := filepath.Join(dir, "bin")
	hosts := filepath.Join(t.TempDir(), "личные списки")
	for _, path := range []string{bin, hosts, filepath.Join(dir, "lists")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "sample.bat"), "start \"\" \"%BIN%winws2.exe\" --wf-tcp=80 --name=A --filter-tcp=80 --hostlist=\"%LISTS%test.txt\" ^\r\n --new --name=B --filter-udp=53")
	write(filepath.Join(dir, "lists", "test.txt"), "example.org")
	assets := domain.AssetsPath(dir)
	p := NewBatParser()
	b := NewArgsBuilder(nil)
	orig := domain.Strategy{Name: "sample", BatFile: "sample.bat", Description: "sample"}
	args, err := b.Prepare(&orig, p, assets, bin, domain.GameFilterDisabled)
	if err != nil {
		t.Fatal(err)
	}
	c := domain.CustomStrategy{Schema: 1, ID: domain.NewStrategyID(), Template: orig.BatFile, Name: "Копия", Rules: []domain.Rule{{Source: "A"}, {Source: "B"}}}
	custom := c.Strategy()
	got, err := b.Prepare(&custom, p, assets, bin, domain.GameFilterDisabled)
	if err != nil || !slices.Equal(args, got) {
		t.Fatalf("copy %v %v %v", err, args, got)
	}
	custom.Custom.Rules[1].Disabled = true
	custom.Custom.Rules[0].TCP = "443"
	got, err = b.Prepare(&custom, p, assets, bin, domain.GameFilterDisabled)
	if err != nil || !slices.Contains(got, "--filter-tcp=443") || slices.Contains(got, "--new") || slices.Contains(got, "--filter-tcp=80") {
		t.Fatalf("overrides %v %v", got, err)
	}
	private := filepath.Join(hosts, "личный список.txt")
	write(private, "example.com")
	got = append(got, "--hostlist="+private)
	batch, err := MakeBatch(got, dir, hosts, assets)
	if err != nil || strings.Contains(batch.Script, dir) || strings.Contains(batch.Script, hosts) || len(batch.Files) != 1 {
		t.Fatalf("%v %+v", err, batch)
	}
	dest := t.TempDir()
	if _, err = batch.Save(dest); err != nil {
		t.Fatal(err)
	}
	if _, err = batch.Save(dest); err == nil {
		t.Fatal("overwrote an existing export")
	}
	data, err := os.ReadFile(filepath.Join(dest, batch.Folder, batch.Files[0]))
	if err != nil || string(data) != "example.com" {
		t.Fatal(err, string(data))
	}
	for _, bad := range []string{"--name=\"", "--x=\r\n", "--x=%TEMP%", "--file=C:\\secret"} {
		if _, err = MakeBatch([]string{bad}, dir, hosts, assets); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestStopDuringRetry(t *testing.T) {
	cancel := make(chan struct{})
	m := Manager{retry: cancel, currentProcess: &domain.ProcessInfo{Status: domain.ProcessStatusFailed}}
	if !m.IsRunning() {
		t.Fatal("retry not visible")
	}
	if err := m.StopProcess(); err != nil || m.IsRunning() {
		t.Fatal(err)
	}
	select {
	case <-cancel:
	default:
		t.Fatal("retry timer not cancelled")
	}
}
func FuzzBatParser(f *testing.F) {
	f.Add("start \"\" winws2.exe --name=A")
	f.Add(":: comment\n")
	f.Fuzz(func(t *testing.T, input string) { _, _ = NewBatParser().extractWinwsArgs(input) })
}
