package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/IProxymate/GoZapret/internal/config"
	"github.com/IProxymate/GoZapret/internal/domain"
)

func (v *MainView) profileBar() fyne.CanvasObject {
	v.profileButtons = container.NewHBox()
	strip := container.NewHScroll(v.profileButtons)
	strip.SetMinSize(fyne.NewSize(145, 34))
	save := hintIcon("Сохранить текущий профиль", theme.DocumentSaveIcon(), func() {
		name := widget.NewEntry()
		name.SetPlaceHolder("Название профиля")
		dialog.ShowForm("Сохранить текущий профиль", "Сохранить", "Отмена", []*widget.FormItem{widget.NewFormItem("Название", name)}, func(ok bool) {
			if ok {
				v.saveProfile(v.app.Window, name.Text, v.refreshProfiles)
			}
		}, v.app.Window)
	})
	manage := hintIcon("Управление профилями", theme.SettingsIcon(), v.showProfiles)
	refresh := binding.NewDataListener(v.refreshProfiles)
	state := v.app.State
	for _, field := range []binding.DataItem{state.SelectedStrategy, state.IpsetMode, state.GameFilterMode, state.Testing} {
		field.AddListener(refresh)
	}
	return container.NewBorder(nil, nil, widget.NewLabelWithStyle("Профили", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), container.NewHBox(save, manage), strip)
}

// Discard late snapshots when several bindings change together.
func (v *MainView) refreshProfiles() {
	if v.profileButtons == nil {
		return
	}
	v.profileRevision++
	revision := v.profileRevision
	cfg := v.app.Services.Config
	go func() {
		profiles, err := cfg.Profiles()
		var current config.Profile
		if err == nil && len(profiles) > 0 {
			current, err = cfg.SnapshotProfile("Сейчас")
		}
		fyne.Do(func() {
			if revision != v.profileRevision {
				return
			}
			v.profileButtons.RemoveAll()
			switch {
			case err != nil:
				v.profileButtons.Add(widget.NewButton("Ошибка чтения", func() { dialog.ShowError(err, v.app.Window) }))
			case len(profiles) == 0:
				v.profileButtons.Add(widget.NewLabel("Нет сохранённых профилей"))
			default:
				selected, _ := v.app.State.SelectedStrategy.Get()
				current.Strategy = domain.StrategyName(selected)
				testing, _ := v.app.State.Testing.Get()
				catalog := v.app.Services.Strategy.GetAll()
				for _, p := range profiles {
					b := widget.NewButton(p.Name, func() { v.useProfile(v.app.Window, p, false) })
					b.Importance = widget.LowImportance
					if p.ResolveStrategy(catalog) == nil && profileMatches(current, p) {
						b.Importance = widget.HighImportance
						b.SetIcon(theme.ConfirmIcon())
					}
					if testing {
						b.Disable()
					}
					v.profileButtons.Add(b)
				}
			}
			v.profileButtons.Refresh()
		})
	}()
}

func profileMatches(current, target config.Profile) bool {
	current.Name = target.Name
	current.StrategyID = target.StrategyID
	return current == target
}

func changedLists(prev, p config.Profile) []string {
	var changes []string
	for _, pair := range [][3]string{{"Домены", prev.Domains, p.Domains}, {"Исключения", prev.Exclusions, p.Exclusions}, {"Подсети", prev.Networks, p.Networks}, {"Исключения IP", prev.ExcludedNetworks, p.ExcludedNetworks}} {
		if pair[1] != pair[2] {
			changes = append(changes, fmt.Sprintf("Заменить список «%s» (%d → %d записей)", pair[0], len(strings.Fields(pair[1])), len(strings.Fields(pair[2]))))
		}
	}
	return changes
}

func (v *MainView) useProfile(w fyne.Window, p config.Profile, preview bool) {
	a := v.app
	cfg := a.Services.Config
	if err := p.ResolveStrategy(a.Services.Strategy.GetAll()); err != nil {
		dialog.ShowError(err, w)
		return
	}
	prev, err := cfg.SnapshotProfile("Сейчас")
	if err != nil {
		dialog.ShowError(err, w)
		return
	}
	apply := func(ok bool) {
		if !ok {
			return
		}
		applyChanges(a, w, "Профиль", func() error {
			catalog := a.Services.Strategy
			if err := catalog.LoadFromPath(cfg.GetAssetsPath()); err != nil {
				return err
			}
			if err := p.ResolveStrategy(catalog.GetAll()); err != nil {
				return err
			}
			now, err := cfg.SnapshotProfile("Сейчас")
			if err != nil {
				return err
			}
			if len(changedLists(prev, now)) > 0 {
				return fmt.Errorf("списки изменились, выберите профиль повторно")
			}
			return cfg.ApplyProfile(p)
		}, true)
	}
	lists := changedLists(prev, p)
	if !preview && len(lists) == 0 {
		selected, _ := a.State.SelectedStrategy.Get()
		if selected == p.Strategy.String() && profileMatches(prev, p) {
			v.refreshProfiles()
			return
		}
		apply(true)
		return
	}
	changes := []string{fmt.Sprintf("Стратегия   %s → %s\nGame Filter   %s → %s\nIPSet   %s → %s", prev.Strategy, p.Strategy, prev.GameFilter, p.GameFilter, prev.IpsetMode, p.IpsetMode)}
	if prev.Engine != p.Engine {
		changes = append(changes, "Изменятся параметры движка и порты")
	}
	dialog.ShowConfirm("Применить «"+p.Name+"»?", strings.Join(append(changes, lists...), "\n"), apply, w)
}
