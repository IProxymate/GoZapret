package config

import (
	"encoding/json"
	"github.com/IProxymate/GoZapret/internal/domain"
	"testing"
)

func TestProfileRequiresExplicitLists(t *testing.T) {
	p := Profile{Name: "default", Engine: domain.EngineOptions{}.Defaults(), Strategy: "general", GameFilter: domain.GameFilterDisabled, IpsetMode: "none"}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Profile
	if err = json.Unmarshal(data, &decoded); err != nil || decoded != p {
		t.Fatal(decoded, err)
	}
	for _, field := range []string{"domains", "exclusions", "networks", "excluded_networks"} {
		var doc map[string]any
		if err = json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		delete(doc, field)
		for range 2 {
			broken, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			if json.Unmarshal(broken, &decoded) == nil {
				t.Fatalf("missing or null %s accepted", field)
			}
			doc[field] = nil
		}
	}
}

func TestProfileResolvesOnlyOriginalStrategy(t *testing.T) {
	p := Profile{Strategy: "original"}
	original := domain.Strategy{Name: "original"}
	custom := domain.Strategy{Name: "original", Custom: &domain.CustomStrategy{ID: "first"}}
	if p.ResolveStrategy([]domain.Strategy{custom}) == nil {
		t.Fatal("custom substituted for missing builtin")
	}
	if err := p.ResolveStrategy([]domain.Strategy{original}); err != nil {
		t.Fatal(err)
	}
	p.StrategyID = "second"
	if p.ResolveStrategy([]domain.Strategy{original, custom}) == nil {
		t.Fatal("missing strategy ID accepted")
	}
	custom.Name = "renamed"
	custom.Custom.ID = "second"
	if err := p.ResolveStrategy([]domain.Strategy{custom}); err != nil || p.Strategy != custom.Name {
		t.Fatal(p, err)
	}
}
