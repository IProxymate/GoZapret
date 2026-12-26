package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/IProxymate/GoZapret/internal/domain"
)

func TestEditorGroupsAndValidatesBlocks(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	c := domain.CustomStrategy{Schema: 2, ID: domain.NewStrategyID()}
	ready := true
	e := directiveEditor{strategy: &c, rows: container.NewVBox(), fields: container.NewVBox(), preview: widget.NewLabel(""), warning: widget.NewLabel(""), setReady: func(ok bool) { ready = ok }}
	e.selectRow(0)
	if ready || len(e.headers) != 1 {
		t.Fatal("missing initial empty block")
	}
	e.add(domain.Directive{Kind: "filter-tcp", Value: "443"})
	if ready || !strings.Contains(e.warning.Text, "Добавить действие") {
		t.Fatal(e.warning.Text)
	}
	e.add(domain.Directive{Kind: "lua-desync", Value: "multisplit"})
	if !ready {
		t.Fatal(e.warning.Text)
	}
	e.newBlock()
	e.newBlock()
	if len(e.headers) != 2 || ready || !strings.Contains(e.warning.Text, "Блок 2") {
		t.Fatal(e.warning.Text, len(e.headers))
	}
	e.add(domain.Directive{Kind: "filter-udp", Value: "443"}, domain.Directive{Kind: "lua-desync", Value: "fake", Params: []domain.Parameter{{Key: "blob", Value: "quic_google2"}}})
	test.Tap(e.headers[0])
	e.add(domain.Directive{Kind: "hostlist-domains", Value: "example.org"})
	if !ready || c.Directives[1].Kind != "hostlist-domains" || c.Directives[3].Kind != "new" || c.Directives[4].Kind != "filter-udp" {
		t.Fatal(c.Directives, e.warning.Text)
	}
	e.removeBlock(0)
	if len(e.headers) != 1 || c.Directives[0].Kind != "filter-udp" || !ready {
		t.Fatal(c.Directives)
	}
	e.removeBlock(0)
	if ready || len(c.Directives) != 0 {
		t.Fatal(c.Directives)
	}
}

func TestTemplateSummary(t *testing.T) {
	label, details := templateLabel("Discord (2)", []string{"--name=Discord Media", "--filter-udp=5000-5010", "--filter-l7=stun", "--lua-desync=fake:repeats=2"})
	if label != "Discord Media · UDP 5000-5010" || !strings.Contains(details, "stun") || !strings.Contains(details, "fake") {
		t.Fatal(details)
	}
}
