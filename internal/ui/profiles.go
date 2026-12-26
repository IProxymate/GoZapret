package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/IProxymate/GoZapret/internal/app"
	"github.com/IProxymate/GoZapret/internal/domain"
)

func applyChanges(a *app.App, w fyne.Window, title string, save func() error, profile bool) {
	c := a.Services.StrategyController
	release, err := c.BeginOperation(title)
	if err != nil {
		dialog.ShowError(err, w)
		return
	}
	var progress dialog.Dialog
	if !profile {
		progress = dialog.NewCustomWithoutButtons(title, widget.NewProgressBarInfinite(), w)
		progress.Show()
	}
	go func() {
		defer release()
		cfg := a.Services.Config
		before := cfg.GetConfig()
		err := save()
		if err == nil {
			after := cfg.GetConfig()
			if after.AssetsPath != "" {
				selected, _ := a.State.SelectedStrategy.Get()
				if profile {
					selected = after.LastStrategyName.String()
				}
				_, err = c.LoadStrategies(after.AssetsPath, selected)
			}
			a.State.AutoStart.Set(after.AutoStart)
			a.State.GameFilterMode.Set(after.GetGameFilterMode().String())
			a.State.IpsetMode.Set(after.IpsetMode)
			a.State.Version.Set(after.AssetsVersion)
			if err == nil && c.IsRunning() && (profile || before.WorkingDir != after.WorkingDir || before.Engine != after.Engine) {
				name := c.GetCurrentStrategyName()
				if profile {
					name = after.LastStrategyName.String()
				}
				if _, err = a.Services.Strategy.GetByName(domain.StrategyName(name)); err == nil {
					if err = c.StopDuringOperation(); err == nil {
						err = c.StartDuringOperation(name, after.GetGameFilterMode().String())
					}
				}
				if err != nil {
					err = fmt.Errorf("изменения сохранены, ошибка перезапуска: %w", err)
				}
			}
		}
		fyne.Do(func() {
			if progress != nil {
				progress.Hide()
			}
			if err != nil {
				dialog.ShowError(err, w)
				return
			}
			if w != a.Window {
				w.Close()
			}
			if v, ok := a.GetMainView().(*MainView); ok {
				v.refreshProfiles()
			}
		})
	}()
}

func (v *MainView) showProfiles() {
	a := v.app
	w := a.FyneApp.NewWindow("Профили")
	cfg := a.Services.Config
	name := widget.NewEntry()
	name.SetPlaceHolder("Название профиля")
	rows := container.NewVBox()
	var refresh func()
	refresh = func() {
		profiles, err := cfg.Profiles()
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		rows.RemoveAll()
		for _, p := range profiles {
			use := widget.NewButton("Применить…", func() { v.useProfile(w, p, true) })
			del := widget.NewButton("Удалить", func() {
				dialog.ShowConfirm("Удалить профиль?", p.Name, func(ok bool) {
					if ok {
						if err := cfg.DeleteProfile(p.Name); err != nil {
							dialog.ShowError(err, w)
							return
						}
						refresh()
					}
				}, w)
			})
			rows.Add(container.NewBorder(nil, nil, nil, container.NewHBox(use, del), widget.NewLabel(p.Name+" · "+p.Strategy.String())))
		}
		if len(profiles) == 0 {
			rows.Add(widget.NewLabel("Сохраните текущую стратегию, параметры и четыре пользовательских списка."))
		}
		rows.Refresh()
		v.refreshProfiles()
	}
	save := widget.NewButton("Сохранить текущие", func() {
		v.saveProfile(w, name.Text, func() { name.SetText(""); refresh() })
	})
	w.SetContent(container.NewPadded(container.NewBorder(container.NewBorder(nil, nil, nil, save, name), nil, nil, nil, container.NewVScroll(rows))))
	w.Resize(fyne.NewSize(680, 370))
	w.Show()
	refresh()
}

func (v *MainView) saveProfile(w fyne.Window, name string, refresh func()) {
	a := v.app
	cfg := a.Services.Config
	p, err := cfg.SnapshotProfile(name)
	if err != nil {
		dialog.ShowError(err, w)
		return
	}
	selected, _ := a.State.SelectedStrategy.Get()
	p.Strategy = domain.StrategyName(selected)
	st, err := a.Services.Strategy.GetByName(p.Strategy)
	if err != nil {
		dialog.ShowError(err, w)
		return
	}
	if st.Custom != nil {
		p.StrategyID = st.Custom.ID
	}
	persist := func(ok bool) {
		if !ok {
			return
		}
		if err := cfg.SaveProfile(p); err != nil {
			dialog.ShowError(err, w)
			return
		}

		refresh()
	}
	profiles, err := cfg.Profiles()
	if err != nil {
		dialog.ShowError(err, w)
		return
	}
	for _, old := range profiles {
		if strings.EqualFold(old.Name, p.Name) {
			dialog.ShowConfirm("Заменить профиль?", p.Name, persist, w)
			return
		}
	}
	persist(true)
}
