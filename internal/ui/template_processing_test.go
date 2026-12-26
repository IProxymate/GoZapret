package ui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/process"
	"github.com/IProxymate/GoZapret/internal/services/strategy"
)

func TestEditTemplateProcessing(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("Копия")
	defer w.Close()
	parent := widget.NewLabel("Шаблон")
	w.SetContent(parent)
	w.Show()
	root := t.TempDir()
	const bat = `start "" winws2.exe --wf-tcp-out=443 --name="First block" --filter-tcp=443 --import=h --payload=tls_client_hello --lua-desync=fake:repeats=3 --lua-desync=multidisorder:pos=5 --new --name=Other --filter-tcp=80 --lua-desync=multisplit:pos=2`
	path := filepath.Join(root, "test.bat")
	if err := os.WriteFile(path, []byte(bat), 0600); err != nil {
		t.Fatal(err)
	}
	assets := domain.AssetsPath(root)
	parser := process.NewBatParser()
	tpl, err := parser.ReadTemplate("test.bat", assets)
	if err != nil {
		t.Fatal(err)
	}
	c := domain.CustomStrategy{Schema: 1, ID: domain.NewStrategyID(), Template: "test.bat", Name: "Copy", Rules: []domain.Rule{{Source: "First"}, {Source: "Other"}}}
	opens := 0
	open := func() (func(string), func(string)) {
		editTemplateProcessing(w, tpl, root, &c.Rules[0], func() { opens++ })
		var fn *widget.Select
		buttons := map[string]*widget.Button{}
		var walk func(fyne.CanvasObject)
		walk = func(o fyne.CanvasObject) {
			switch v := o.(type) {
			case *fyne.Container:
				for _, child := range v.Objects {
					walk(child)
				}
			case *container.Split:
				walk(v.Trailing)
			case *container.Scroll:
				walk(v.Content)
			case *widget.Select:
				if slices.Contains(v.Options, actionLabel("fake")) {
					fn = v
				}
			case *widget.Button:
				buttons[v.Text] = v
			}
		}
		walk(w.Content())
		if fn == nil {
			t.Fatal("function selector missing")
		}
		return func(name string) { fn.SetSelected(actionLabel(name)) }, func(label string) {
			b := buttons[label]
			if b == nil || b.Disabled() {
				t.Fatal(label)
			}
			test.Tap(b)
		}
	}
	choose, tap := open()
	choose("multisplit")
	tap("Отмена")
	if opens != 0 || w.Content() != parent || c.Rules[0].Processing != nil {
		t.Fatal("cancel changed copy")
	}
	choose, tap = open()
	choose("multisplit")
	tap("Применить к блоку")
	if opens != 1 || w.Content() != parent {
		t.Fatal("edit not applied")
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := strategy.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	s := restored.Strategy()
	got, err := process.NewArgsBuilder(nil).Prepare(&s, parser, assets, filepath.Join(root, "bin"), domain.GameFilterDisabled)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--wf-tcp-out=443", "--name=First block", "--filter-tcp=443", "--import=h", "--payload=tls_client_hello", "--lua-desync=multisplit:pos=1", "--lua-desync=multidisorder:pos=5", "--new", "--name=Other", "--filter-tcp=80", "--lua-desync=multisplit:pos=2"}
	if !slices.Equal(got, want) {
		t.Fatalf("unexpected arguments: %q", got)
	}
	batch, err := process.MakeBatch(got, root, root, assets)
	if err != nil || !strings.Contains(batch.Script, "multisplit:pos=1") || strings.Contains(batch.Script, "fake:repeats") {
		t.Fatal(err, batch.Script)
	}
	_, tap = open()
	tap("Вернуть из BAT")
	tap("Применить к блоку")
	if opens != 2 || c.Rules[0].Processing != nil {
		t.Fatal("reset failed")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != bat {
		t.Fatal("source changed", err)
	}
}
