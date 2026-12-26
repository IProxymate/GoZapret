package process

import (
	"slices"
	"testing"

	"github.com/IProxymate/GoZapret/internal/domain"
)

func TestProcessingOverrideBoundaries(t *testing.T) {
	original := []string{"--filter-tcp=443", "--import=h", "--payload=all", "--lua-desync=multisplit", "--name=Keep"}
	ds := []domain.Directive{{Kind: "lua-desync", Value: "multidisorder"}}
	result, err := replaceProcessing(original, ds)
	if err != nil || !slices.Equal(result, []string{"--filter-tcp=443", "--import=h", "--lua-desync=multidisorder", "--name=Keep"}) {
		t.Fatal(result, err)
	}
	if original[2] != "--payload=all" {
		t.Fatal("modified original block")
	}
	mixed := []string{"--payload=all", "--import=h", "--lua-desync=multisplit"}
	if _, err := replaceProcessing(mixed, ds); err == nil {
		t.Fatal("discarded unsupported directive")
	}
	if got, err := replaceProcessing(mixed, nil); err != nil || !slices.Equal(got, mixed) {
		t.Fatal(got, err)
	}
	for _, d := range []domain.Directive{{Kind: "new"}, {Kind: "filter-udp", Value: "53"}, {Kind: "lua-init", Value: "test"}, {Kind: "lua-desync", Value: "unsupported"}} {
		if _, err := replaceProcessing(original, append(ds, d)); err == nil {
			t.Fatal(d)
		}
	}
	if _, err := replaceProcessing(original, []domain.Directive{{Kind: "payload", Value: "all"}}); err == nil {
		t.Fatal("missing action")
	}
}

func TestProcessingCopyIsolation(t *testing.T) {
	r := domain.Rule{Source: "Test", Processing: []domain.Directive{{Kind: "lua-desync", Value: "fake", Params: []domain.Parameter{{Key: "repeats", Value: "3"}}}}}
	clone := r.Clone()
	clone.Processing[0].Params[0].Value = "2"
	if r.Processing[0].Params[0].Value != "3" {
		t.Fatal("duplicate shared parameters")
	}
	tpl := Template{}
	clone.Processing[0].Params[0] = domain.Parameter{Key: "blob", Value: "missing"}
	if err := tpl.validateProcessingFiles([]domain.Rule{clone}, t.TempDir()); err == nil {
		t.Fatal("unknown blob accepted")
	}
}
