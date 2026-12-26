package ui

import (
	"reflect"
	"testing"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/IProxymate/GoZapret/internal/app"
)

func TestWizardNavigation(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("wizard")
	defer w.Close()
	z := strategyWizard{
		view:   &MainView{app: &app.App{Services: &app.Services{}}},
		window: w, title: widget.NewEntry(), desc: widget.NewEntry(),
		body: container.NewStack(), footer: container.NewStack(),
		heading: widget.NewLabel(""), warning: widget.NewLabel(""), progress: widget.NewProgressBar(),
	}
	z.model.chooseConnection(0)
	w.SetContent(withHints(container.NewVBox(z.heading, z.body, z.warning, z.footer)))
	z.render()
	w.Show()
	z.advance()
	z.advance()
	if z.step != 1 || !z.warning.Visible() {
		t.Fatal("missing validation error on scope page")
	}
	z.model.target = "example.org"
	z.advance()
	z.advance()
	if z.step != 3 || z.warning.Visible() || len(z.strategy.Directives) != 4 {
		t.Fatal("missing summary")
	}
	z.title.SetText("My rule")
	z.step--
	z.render()
	z.advance()
	if z.title.Text != "My rule" || z.model.target != "example.org" {
		t.Fatal("lost edits")
	}

	z.editBlock(1)
	z.model.chooseConnection(3)
	z.model.ports = "5000-5010"
	z.advance()
	z.model.target = "192.0.2.1"
	z.advance()
	z.blobs = []string{"ACTIVE_GAME"}
	z.model.blob = z.blobs[0]
	z.advance()
	if z.step != 3 || len(z.blocks) != 2 || z.strategy.Directives[4].Kind != "new" {
		t.Fatal(z.step, z.blocks, z.warning.Text)
	}
	z.moveBlock(1, 0)
	if z.strategy.Directives[0].Arg() != "--filter-udp=5000-5010" || z.strategy.Directives[2].Arg() != "--out-range=n1-n1" {
		t.Fatal(z.strategy.Directives)
	}
	z.strategy.Schema = 2
	blocks, ok := readWizardBlocks(z.strategy)
	if !ok || !reflect.DeepEqual(blocks, z.blocks) {
		t.Fatal(blocks, z.blocks)
	}
	z.editBlock(0)
	z.model.ports = "42"
	z.showBlocks(0)
	if z.model.ports != "5000-5010" {
		t.Fatal("cancelled edit changed block")
	}
	z.editBlock(1)
	z.model.ports = "8443"
	z.advance()
	z.advance()
	z.advance()
	if len(z.blocks) != 2 || z.blocks[1].ports != "8443" || z.title.Text != "My rule" {
		t.Fatal(z.blocks)
	}
	z.strategy.Directives = append(z.strategy.Directives, z.strategy.Directives[4])
	if _, ok := readWizardBlocks(z.strategy); ok {
		t.Fatal("empty last block")
	}
}
