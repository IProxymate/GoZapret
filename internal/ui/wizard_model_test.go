package ui

import (
	"reflect"
	"testing"

	"github.com/IProxymate/GoZapret/internal/domain"
)

func TestWizardRoundTrip(t *testing.T) {
	for i, p := range connections {
		for j, a := range audiences {
			t.Run(p.title+"/"+a.title, func(t *testing.T) {
				var m wizardModel
				m.chooseConnection(i)
				m.audience = j
				if p.genericUDP() {
					if _, err := m.rules(0); err == nil {
						t.Fatal("UDP needs explicit ports")
					}
					m.ports = "5000-5010"
					if a.kind == "hostlist" || a.kind == "hostlist-domains" {
						m.target = "example.org"
						if _, err := m.rules(1); err == nil {
							t.Fatal("UDP accepted a host list")
						}
						return
					}
				}
				switch a.kind {
				case "hostlist-domains":
					m.target, m.exclude = "example.org; example.net", "video.example.org"
				case "ipset-ip":
					m.target, m.exclude = "192.0.2.0/24", "192.0.2.12"
				case "hostlist", "ipset":
					m.target, m.exclude = "list.txt", "excluded.txt"
				}
				if m.action == "fake" {
					m.blob = "quic_google2"
				}
				ds, err := m.rules(2)
				if err != nil {
					t.Fatal(err)
				}
				c := domain.CustomStrategy{Schema: 2, ID: domain.NewStrategyID(), Name: "Wizard", Directives: ds}
				if err := c.Validate(); err != nil {
					t.Fatal(err)
				}
				if p.filter == "filter-udp" && ds[len(ds)-1].Arg() != "--lua-desync=fake:blob=quic_google2:repeats=2" {
					t.Fatal(ds)
				}
				restored, ok := readWizard(c)
				if !ok {
					t.Fatal("failed to restore wizard")
				}
				out, err := restored.rules(2)
				if err != nil || !reflect.DeepEqual(ds, out) {
					t.Fatalf("round trip: %v %v", out, err)
				}
				c.Directives = append([]domain.Directive{{Kind: "name", Value: "extra"}}, ds...)
				if _, ok := readWizard(c); ok {
					t.Fatal("advanced directive would be lost")
				}
			})
		}
	}
}

func TestWizardValidationByStep(t *testing.T) {
	var m wizardModel
	m.chooseConnection(1)
	if _, err := m.rules(0); err != nil {
		t.Fatal(err)
	}
	if _, err := m.rules(1); err == nil {
		t.Fatal("missing domain")
	}
	m.target = "example.org"
	m.exclude = m.target
	if _, err := m.rules(1); err == nil {
		t.Fatal("identical exclusion")
	}
	m.exclude = ""
	if _, err := m.rules(1); err != nil {
		t.Fatal(err)
	}
	for _, blob := range []string{"", "tls_test"} {
		m.blob = blob
		if _, err := m.rules(2); err == nil {
			t.Fatal("wrong sample")
		}
	}
	m.blob = "quic_google2"
	m.repeats = "0"
	if _, err := m.rules(2); err == nil {
		t.Fatal("zero repeats")
	}
	m.chooseConnection(2)
	if m.ports != "80" || m.blob != "" || m.action != "multisplit" || m.target != "example.org" {
		t.Fatal(m)
	}
	m.ports = "65536"
	if _, err := m.rules(0); err == nil {
		t.Fatal("invalid port")
	}
}
