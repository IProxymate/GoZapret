package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/IProxymate/GoZapret/internal/domain"
)

func TestHoverHelp(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("help")
	defer w.Close()
	h := hoverHelp("Как работает параметр").(*helpButton)
	w.SetContent(withHints(container.NewCenter(h)))
	w.Resize(fyne.NewSize(680, 390))
	w.Show()
	h.MouseIn(&desktop.MouseEvent{})
	if h.tip == nil || len(h.layer.Objects) != 1 {
		t.Fatal("missing hover hint")
	}
	layer := h.layer
	h.MouseOut()
	if h.tip != nil || len(layer.Objects) != 0 {
		t.Fatal("hint still visible")
	}
}

func TestHintKeyboardAndPointer(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("help")
	defer w.Close()
	first := hoverHelp("Первая подсказка").(*helpButton)
	second := hoverHelp("Вторая подсказка").(*helpButton)
	w.SetContent(withHints(container.NewHBox(first, second)))
	w.Resize(fyne.NewSize(400, 200))
	w.Show()
	first.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if first.tip == nil {
		t.Fatal("Return should open help")
	}
	layer := first.layer
	second.MouseIn(&desktop.MouseEvent{})
	first.FocusLost()
	if len(layer.Objects) != 1 || layer.Objects[0] != second.tip {
		t.Fatal("only the hovered hint should remain")
	}
	second.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if len(layer.Objects) != 0 {
		t.Fatal("Escape should close help")
	}
}

func TestAddressFilterTitles(t *testing.T) {
	seen := map[string]bool{}
	for _, kind := range strings.Fields("hostlist hostlist-exclude hostlist-domains hostlist-exclude-domains ipset ipset-exclude ipset-ip ipset-exclude-ip") {
		title := directiveTitles[kind]
		if title == "" || seen[title] {
			t.Errorf("missing or duplicate title for %s", kind)
		}
		seen[title] = true
	}
}

func TestDirectivePreview(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	c := domain.CustomStrategy{Schema: 2, ID: domain.NewStrategyID()}
	e := directiveEditor{strategy: &c, rows: container.NewVBox(), fields: container.NewVBox(), preview: widget.NewLabel(""), warning: widget.NewLabel(""), blobs: []string{"quic_google2"}}
	for _, line := range []string{"--filter-udp=443", "--payload=quic_initial", "--lua-desync=fake:blob=quic_google2:repeats=2"} {
		d, err := domain.ParseDirective(line)
		if err != nil {
			t.Fatal(err)
		}
		e.add(d)
	}
	if e.warning.Text != "" || !strings.HasSuffix(e.preview.Text, "--lua-desync=fake:blob=quic_google2:repeats=2") {
		t.Fatal(e.warning.Text, e.preview.Text)
	}
}
