package process

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/IProxymate/GoZapret/internal/domain"
)

func TestStandaloneDirectives(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"lua", "bin", "lists"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for file, data := range map[string]string{"lua/blobs.lua": ` quic_google2 = "quic.bin",`, "bin/quic.bin": "sample", "lists/test.txt": "example.org"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c := domain.CustomStrategy{Schema: 2, Name: "Тест", ID: domain.NewStrategyID()}
	const action = "--lua-desync=fake:blob=quic_google2:repeats=2"
	input := []string{"--filter-udp=443", "--hostlist=test.txt", "--payload=quic_initial", action, "--new", "--filter-tcp=443", "--out-range=-n2", "--lua-desync=multisplit:pos=1"}
	for _, arg := range input {
		d, err := domain.ParseDirective(arg)
		if err != nil {
			t.Fatal(err)
		}
		c.Directives = append(c.Directives, d)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var decoded domain.CustomStrategy
	if err = json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	s := decoded.Strategy()
	prepare := func() ([]string, error) {
		return NewArgsBuilder(nil).Prepare(&s, nil, "", filepath.Join(root, "bin"), domain.GameFilterDisabled)
	}
	got, err := prepare()
	if err != nil {
		t.Fatal(err)
	}
	input[1] = "--hostlist=" + filepath.Join(root, "lists", "test.txt")
	if len(got) != len(input)+5 || !slices.Equal(got[5:], input) || got[0] != "--wf-tcp-out=443" || got[1] != "--wf-udp-out=443" {
		t.Fatal(got)
	}
	s.Custom.Directives[3].Params[0].Value = "missing"
	if _, err = prepare(); err == nil {
		t.Fatal("missing blob accepted")
	}
	if decoded.Directives[3].Arg() != action {
		t.Fatal("shared parameters")
	}
	s.Custom.Directives[3].Params[0].Value = "fake_default_quic"
	s.Custom.Directives = append(s.Custom.Directives, domain.Directive{Kind: "lua-desync", Value: "quic_upgrade"})
	if _, err = prepare(); err == nil || !strings.Contains(err.Error(), "quic-upgrade.lua") {
		t.Fatalf("missing module: %v", err)
	}
	module := filepath.Join(root, "lua", "quic-upgrade.lua")
	if err = os.WriteFile(module, []byte("-- fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = prepare()
	if err != nil || got[5] != "--lua-init=@"+module {
		t.Fatal(got, err)
	}
}

func TestPackageLuaDirectiveRoundTrip(t *testing.T) {
	root := os.Getenv("GOZAPRET_TEST_ASSETS")
	if root == "" {
		t.Skip("set GOZAPRET_TEST_ASSETS to a Flowseal 2.0.0 directory")
	}
	files, err := filepath.Glob(filepath.Join(root, "general*.bat"))
	if err != nil || len(files) == 0 {
		t.Fatalf("general*.bat: %v", err)
	}
	seen := map[string]bool{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range strings.Fields(string(data)) {
			if !strings.HasPrefix(token, "--lua-desync=") || seen[token] {
				continue
			}
			seen[token] = true
			d, err := domain.ParseDirective(token)
			if err != nil || d.Arg() != token {
				t.Errorf("%s: %q: %v", filepath.Base(file), token, err)
			}
		}
	}
	if len(seen) == 0 {
		t.Fatal("no Lua directives found")
	}
	t.Logf("%d distinct Lua directives across %d files", len(seen), len(files))
}
