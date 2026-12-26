package ui

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/process"
	"github.com/IProxymate/GoZapret/internal/services/strategy"
)

func (v *MainView) repository() strategy.Repository {
	return strategy.Repository{Dir: filepath.Join(filepath.Dir(v.app.Services.Config.GetHostsDir()), "strategies")}
}

func (v *MainView) strategyMenu() *fyne.Menu {
	item := fyne.NewMenuItem
	return fyne.NewMenu("Стратегии",
		item("Создать по шагам…", v.newWizard),
		item("Расширенный редактор…", func() { v.newStrategy(true) }),
		item("Создать копию выбранной стратегии…", func() { v.newStrategy(false) }),
		item("Мои стратегии и черновики…", v.library),
		fyne.NewMenuItemSeparator(),
		item("Импорт JSON…", v.importStrategy),
		item("Экспорт выбранной в BAT…", func() {
			s, err := v.selected()
			if err != nil {
				dialog.ShowError(err, v.app.Window)
				return
			}
			v.exportBatch(s, v.app.Window)
		}))
}
func (v *MainView) selected() (*domain.Strategy, error) {
	name, _ := v.app.State.SelectedStrategy.Get()
	return v.app.Services.Strategy.GetByName(domain.StrategyName(name))
}
func (v *MainView) newStrategy(empty bool) {
	if empty {
		v.editStrategy(domain.CustomStrategy{Schema: 2, ID: domain.NewStrategyID(), Name: "Новая стратегия"}, nil)
		return
	}
	s, err := v.selected()
	if err != nil {
		dialog.ShowError(err, v.app.Window)
		return
	}
	c := domain.CustomStrategy{Schema: 1, Name: s.Name + " — копия", Template: s.BatFile}
	if s.Custom != nil {
		c = *s.Custom.Strategy().Custom
		c.Name += " — копия"
	}
	c.ID = domain.NewStrategyID()
	if s.Custom == nil {
		tpl, err := process.NewBatParser().ReadTemplate(c.Template, v.app.Services.Config.GetAssetsPath())
		if err != nil {
			dialog.ShowError(err, v.app.Window)
			return
		}
		for _, name := range tpl.Names {
			c.Rules = append(c.Rules, domain.Rule{Source: name})
		}
	}
	v.editStrategy(c, s)
}
func (v *MainView) library() {
	all, err := v.repository().List()
	if err != nil {
		dialog.ShowError(err, v.app.Window)
		return
	}
	w := v.app.FyneApp.NewWindow("Мои стратегии")
	rows := container.NewVBox()
	if len(all) == 0 {
		rows.Add(widget.NewLabel("Создайте стратегию по шагам или начните с копии."))
	}
	for _, c := range all {
		st := c.Strategy()
		status := fmt.Sprintf("%s · %d правил", c.Template, len(c.Rules))
		if c.Schema == 2 {
			status = fmt.Sprintf("Своя стратегия · %d аргументов", len(c.Directives))
		}
		if c.Draft {
			status = "Черновик · " + status
		}
		actions := container.NewHBox(
			widget.NewButton("Изменить", func() {
				w.Close()
				if model, ok := readWizardBlocks(c); ok {
					v.openWizard(c, &st, model)
					return
				}
				v.editStrategy(c, &st)
			}),
			widget.NewButton("Копия", func() { c.ID = domain.NewStrategyID(); c.Name += " — копия"; w.Close(); v.editStrategy(c, &st) }),
			widget.NewButton("JSON", func() {
				d := dialog.NewFileSave(func(dst fyne.URIWriteCloser, err error) {
					if err != nil {
						dialog.ShowError(err, w)
						return
					}
					if dst == nil {
						return
					}
					enc := json.NewEncoder(dst)
					enc.SetIndent("", "  ")
					err = enc.Encode(c)
					if closeErr := dst.Close(); err == nil {
						err = closeErr
					}
					if err != nil {
						dialog.ShowError(err, w)
					}
				}, w)
				d.SetFileName(c.Name.String() + ".json")
				d.Show()
			}),
			widget.NewButton("Удалить", func() {
				if v.app.Services.StrategyController.IsRunning() && v.app.Services.StrategyController.GetCurrentStrategyName() == c.Name.String() {
					dialog.ShowError(fmt.Errorf("сначала остановите эту стратегию"), w)
					return
				}
				dialog.ShowConfirm("Удалить стратегию?", c.Name.String(), func(ok bool) {
					if !ok {
						return
					}
					release, err := v.app.Services.StrategyController.BeginOperation("удаление")
					if err != nil {
						dialog.ShowError(err, w)
						return
					}
					defer release()
					if err = v.repository().Delete(c); err == nil {
						if v.app.Services.Config.GetLastStrategyName() == c.Name {
							err = v.app.Services.Config.SetLastStrategyName("")
						}
						if err == nil {
							err = v.app.ReloadStrategies()
						}
					}
					if err != nil {
						dialog.ShowError(err, w)
						return
					}
					w.Close()
					v.library()
				}, w)
			}))
		rows.Add(widget.NewCard(c.Name.String(), status, actions))
	}
	w.SetContent(container.NewPadded(container.NewBorder(nil, widget.NewButton("Создать копию выбранной стратегии", func() { w.Close(); v.newStrategy(false) }), nil, nil, container.NewVScroll(rows))))
	w.Resize(fyne.NewSize(570, 460))
	w.Show()
}
func (v *MainView) importStrategy() {
	d := dialog.NewFileOpen(func(src fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, v.app.Window)
			return
		}
		if src == nil {
			return
		}
		defer src.Close()
		c, err := strategy.Decode(src)
		if err != nil {
			dialog.ShowError(err, v.app.Window)
			return
		}
		c.ID = domain.NewStrategyID()
		v.editStrategy(c, nil)
	}, v.app.Window)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".json"}))
	d.Show()
}
func (v *MainView) prepare(s *domain.Strategy) ([]string, error) {
	cfg := v.app.Services.Config
	return process.NewArgsBuilder(cfg).Prepare(s, process.NewBatParser(), cfg.GetAssetsPath(), filepath.Join(cfg.GetWorkingDir(), "bin"), domain.GameFilterMode(cfg.GetGameFilterMode()))
}
func (v *MainView) exportBatch(s *domain.Strategy, w fyne.Window) {
	cfg := v.app.Services.Config
	args, err := v.prepare(s)
	if err != nil {
		dialog.ShowError(err, w)
		return
	}
	batch, err := process.MakeBatch(args, cfg.GetWorkingDir(), cfg.GetHostsDir(), cfg.GetAssetsPath())
	if err != nil {
		dialog.ShowError(err, w)
		return
	}
	msg := "Сохраните BAT в корне совместимого комплекта Flowseal рядом с папкой bin."
	if len(batch.Files) > 0 {
		msg += "\nВ отдельную папку рядом с BAT будут скопированы данные, в том числе возможные личные списки:\n" + strings.Join(batch.Files, "\n")
	}
	label := widget.NewLabel(msg)
	label.Wrapping = fyne.TextWrapWord
	scroll := container.NewVScroll(label)
	scroll.SetMinSize(fyne.NewSize(470, 190))
	dialog.ShowCustomConfirm("Экспорт BAT", "Выбрать папку", "Отмена", scroll, func(ok bool) {
		if !ok {
			return
		}
		dialog.ShowFolderOpen(func(dir fyne.ListableURI, err error) {
			if err != nil {
				dialog.ShowError(err, w)
				return
			}
			if dir == nil {
				return
			}
			path, err := batch.Save(dir.Path())
			if err != nil {
				dialog.ShowError(err, w)
				return
			}
			dialog.ShowInformation("BAT сохранён", path, w)
		}, w)
	}, w)
}
