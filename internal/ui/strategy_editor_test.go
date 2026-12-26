package ui

import (
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"
	"github.com/IProxymate/GoZapret/internal/app"
	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/strategy"
)

type editorConfig struct {
	app.ConfigService
	root string
}

func (c editorConfig) GetAssetsPath() domain.AssetsPath { return domain.AssetsPath(c.root) }
func (c editorConfig) GetWorkingDir() string            { return c.root }

func TestEditorDoesNotChangeSelection(t *testing.T) {
	f := test.NewApp()
	defer f.Quit()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.bat"), []byte("start \"\" winws2.exe --name=Simple --filter-tcp=80"), 0600); err != nil {
		t.Fatal(err)
	}
	a := &app.App{FyneApp: f, Window: f.NewWindow("Main"), State: app.NewState(), Services: &app.Services{Config: editorConfig{root: dir}, Strategy: strategy.NewService()}}
	a.State.SelectedStrategy.Set("sample")
	s := domain.CustomStrategy{Schema: 1, ID: domain.NewStrategyID(), Name: "Копия", Template: "sample.bat", Rules: []domain.Rule{{Source: "Simple"}}}
	before := len(f.Driver().AllWindows())
	NewMainView(a).editStrategy(s, nil)
	windows := f.Driver().AllWindows()
	if len(windows) != before+1 {
		t.Fatal("editor was not opened")
	}
	editor := windows[before]
	if editor.Content() == nil || editor.Title() != "Стратегия из блоков BAT" {
		t.Fatal(editor.Title())
	}
	editor.Close()
	if value, _ := a.State.SelectedStrategy.Get(); value != "sample" {
		t.Fatal(value)
	}
}
