package ui

import (
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/process"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

func (v *MainView) editStrategy(c domain.CustomStrategy, original *domain.Strategy) {

	if c.Schema == 2 {
		v.editDirectives(c, original)
		return
	}
	cfg := v.app.Services.Config
	w := v.app.FyneApp.NewWindow("Стратегия из блоков BAT")
	title, desc := widget.NewEntry(), widget.NewEntry()
	title.SetText(c.Name.String())
	desc.SetText(c.Description)
	title.SetPlaceHolder("Название стратегии")
	desc.SetPlaceHolder("Комментарий для себя")
	var templates []string
	for _, s := range v.app.Services.Strategy.GetAll() {
		if s.Custom == nil {
			templates = append(templates, s.BatFile.String())
		}
	}
	if !slices.Contains(templates, c.Template.String()) {
		templates = append(templates, c.Template.String())
	}
	base := widget.NewSelect(templates, nil)
	base.SetSelected(c.Template.String())
	tip := widget.NewLabel("")
	tip.Wrapping = fyne.TextWrapWord
	header := container.NewVBox(widget.NewForm(widget.NewFormItem("Название", title), widget.NewFormItem("Описание", desc), widget.NewFormItem("Исходный BAT", base)), tip)
	lists := []string{"Без дополнений"}
	entries, _ := os.ReadDir(filepath.Join(cfg.GetWorkingDir(), "lists"))
	for _, file := range entries {
		if !file.IsDir() && strings.HasSuffix(file.Name(), ".txt") {
			lists = append(lists, file.Name())
		}
	}
	rules := container.NewVBox()
	scroll := container.NewVScroll(rules)
	var tpl process.Template
	var refresh func(int)
	add := widget.NewButtonWithIcon("Добавить блок из BAT", theme.ContentAddIcon(), func() {
		if len(tpl.Names) == 0 {
			return
		}
		c.Rules = append(c.Rules, domain.Rule{Source: tpl.Names[0]})
		refresh(len(c.Rules) - 1)
		scroll.ScrollToBottom()
	})
	refresh = func(open int) {
		rules.RemoveAll()
		if len(c.Rules) == 0 {
			rules.Add(widget.NewLabel("Добавьте первое правило из выбранного шаблона."))
		}
		options := templateOptions(tpl)
		for i := range c.Rules {
			r := &c.Rules[i]
			enabled := widget.NewCheck("", nil)
			enabled.SetChecked(!r.Disabled)
			enabled.OnChanged = func(ok bool) { r.Disabled = !ok }
			move := func(to int) {
				if to >= 0 && to < len(c.Rules) {
					c.Rules[i], c.Rules[to] = c.Rules[to], c.Rules[i]
					refresh(to)
				}
			}
			action := func(icon fyne.Resource, fn func()) *widget.Button { return widget.NewButtonWithIcon("", icon, fn) }
			up := action(theme.MoveUpIcon(), func() { move(i - 1) })
			if i == 0 {
				up.Disable()
			}
			down := action(theme.MoveDownIcon(), func() { move(i + 1) })
			if i == len(c.Rules)-1 {
				down.Disable()
			}
			actions := container.NewHBox(up, down, action(theme.ContentCopyIcon(), func() { c.Rules = slices.Insert(c.Rules, i+1, r.Clone()); refresh(i + 1) }), action(theme.DeleteIcon(), func() { c.Rules = slices.Delete(c.Rules, i, i+1); refresh(-1) }))
			source := widget.NewSelect(options, nil)
			source.PlaceHolder = "Выберите блок из BAT"
			source.SetSelectedIndex(slices.Index(tpl.Names, r.Source))
			details := wizardText("")
			describe := func() {
				args := tpl.BlockArguments(r.Source)
				if len(r.Processing) > 0 {
					args = slices.DeleteFunc(args, func(arg string) bool {
						kind, _, _ := strings.Cut(arg, "=")
						return domain.IsProcessing(strings.TrimPrefix(kind, "--"))
					})
					for _, d := range r.Processing {
						args = append(args, d.Arg())
					}
				}
				_, summary := templateLabel(r.Source, args)
				details.SetText(summary)
			}
			describe()
			tcp, udp := widget.NewEntry(), widget.NewEntry()
			tcp.SetText(r.TCP)
			udp.SetText(r.UDP)
			tcp.SetPlaceHolder("TCP · из шаблона")
			udp.SetPlaceHolder("UDP · из шаблона")
			help := hoverHelp("Пустые поля сохраняют протоколы и порты шаблона. Если заполнить хотя бы одно поле, используются только указанные протоколы и порты. Диапазон от 1 до 65535, например 80,443,8000-8100.\n\nДополнительные списки дополняют исходные. Стрелки меняют порядок, флажок временно отключает правило.")
			warning := widget.NewLabel("")
			warning.Importance = widget.WarningImportance
			warning.Wrapping = fyne.TextWrapWord
			validate := func() {
				msg := ""
				if !slices.Contains(tpl.Names, r.Source) {
					msg = "Выберите доступное правило шаблона"
				} else if err := r.Validate(); err != nil {
					msg = err.Error()
				} else if slices.ContainsFunc(c.Rules[:i], func(prev domain.Rule) bool { return reflect.DeepEqual(prev, *r) }) {
					msg = "В списке уже есть такое правило"
				}
				warning.SetText(msg)
				if msg == "" {
					warning.Hide()
				} else {
					warning.Show()
				}
			}
			list := func(field *string) *widget.Select {
				opts := slices.Clone(lists)
				if *field != "" && !slices.Contains(opts, *field) {
					opts = append(opts, *field)
				}
				sel := widget.NewSelect(opts, nil)
				if *field == "" {
					sel.SetSelectedIndex(0)
				} else {
					sel.SetSelected(*field)
				}
				sel.OnChanged = func(name string) {
					*field = name
					if name == lists[0] {
						*field = ""
					}
					validate()
				}
				return sel
			}
			advanced := widget.NewAccordion(widget.NewAccordionItem("Дополнительные списки", widget.NewForm(widget.NewFormItem("Включения", list(&r.Include)), widget.NewFormItem("Исключения", list(&r.Exclude)))))
			fields := container.NewVBox(widget.NewLabel("Блок из исходного BAT"), source, details, wizardText("Оставьте поля пустыми, чтобы сохранить исходные порты. Если заполнить хотя бы одно поле, будут использоваться только указанные порты."), container.NewBorder(nil, nil, nil, help, container.NewGridWithColumns(2, tcp, udp)), warning, advanced)
			heading := func() string {
				label, _ := templateLabel(r.Source, tpl.BlockArguments(r.Source))
				if v := []rune(label); len(v) > 48 {
					label = string(v[:47]) + "…"
				}
				return fmt.Sprintf("Блок %d · %s", i+1, label)
			}
			item := widget.NewAccordionItem(heading(), fields)
			accordion := widget.NewAccordion(item)
			source.OnChanged = func(value string) {
				idx := slices.Index(options, value)
				if idx < 0 {
					return
				}
				if r.Source == tpl.Names[idx] {
					return
				}
				changeSource := func(ok bool) {
					if !ok {
						source.SetSelectedIndex(slices.Index(tpl.Names, r.Source))
						return
					}
					r.Source = tpl.Names[idx]
					r.Processing = nil
					refresh(i)
				}
				if len(r.Processing) > 0 {
					dialog.ShowConfirm("Заменить блок?", "Изменённые действия этого блока будут заменены действиями из BAT.", changeSource, w)
				} else {
					changeSource(true)
				}
			}
			tcp.OnChanged = func(value string) { r.TCP = strings.TrimSpace(value); validate() }
			udp.OnChanged = func(value string) { r.UDP = strings.TrimSpace(value); validate() }
			validate()
			if i == open {
				accordion.Open(0)
			}
			processing := widget.NewButton("Обработка…", func() {
				editTemplateProcessing(w, tpl, cfg.GetWorkingDir(), r, func() { refresh(i) })
			})
			if len(r.Processing) > 0 {
				processing.SetIcon(theme.ConfirmIcon())
				processing.Importance = widget.HighImportance
			}
			controls := container.NewHBox(processing, actions)
			rules.Add(container.NewBorder(nil, nil, enabled, container.NewVBox(controls), accordion))
		}
		rules.Refresh()
	}
	base.OnChanged = func(name string) {
		c.Template = domain.BatFileName(name)
		var err error
		tpl, err = process.NewBatParser().ReadTemplate(c.Template, cfg.GetAssetsPath())
		if err != nil {
			tip.SetText(err.Error())
			add.Disable()
		} else {
			tip.SetText("Нажмите «Обработка…», чтобы заменить действие, например fake, или изменить его параметры. Раскройте блок для настройки портов и списков. Снимите галочку, чтобы пропустить блок. Исходный BAT останется прежним.")
			add.Enable()
		}
		refresh(-1)
	}
	base.OnChanged(base.Selected)
	footer := container.NewVBox(add, widget.NewSeparator(), v.strategyActions(w, &c, original, title, desc))
	w.SetContent(withHints(container.NewPadded(container.NewBorder(header, footer, nil, nil, scroll))))
	w.Resize(fyne.NewSize(970, 690))
	w.Show()
}

func (v *MainView) strategyActions(w fyne.Window, c *domain.CustomStrategy, original *domain.Strategy, title, desc *widget.Entry) fyne.CanvasObject {
	bar, _ := v.strategyActionBar(w, c, original, title, desc)
	return bar
}

func (v *MainView) strategyActionBar(w fyne.Window, c *domain.CustomStrategy, original *domain.Strategy, title, desc *widget.Entry) (fyne.CanvasObject, func(bool)) {
	cfg := v.app.Services.Config
	snapshot := func(draft bool) (domain.Strategy, error) {
		c.Name = domain.StrategyName(strings.TrimSpace(title.Text))
		c.Description = desc.Text
		c.Draft = draft
		s := c.Strategy()
		if err := s.Validate(); err != nil {
			return s, err
		}
		if !draft {
			if _, err := v.prepare(&s); err != nil {
				return s, err
			}
		}
		return s, nil
	}
	save := func(draft bool) {
		s, err := snapshot(draft)
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		release, err := v.app.Services.StrategyController.BeginOperation("сохранение стратегии")
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		defer release()
		if original != nil && original.Custom != nil && original.Custom.ID == c.ID {
			if (!original.Custom.Draft && draft) || original.Name != s.Name && v.app.Services.StrategyController.IsRunning() && v.app.Services.StrategyController.GetCurrentStrategyName() == original.Name.String() {
				dialog.ShowError(fmt.Errorf("сохраните изменения как отдельную копию"), w)
				return
			}
		}
		if err = v.repository().Save(*s.Custom, v.app.Services.Strategy.GetAll()); err != nil {
			dialog.ShowError(err, w)
			return
		}
		if original != nil && original.Custom != nil && original.Custom.ID == c.ID && original.Name != s.Name && cfg.GetLastStrategyName() == original.Name {
			if err = cfg.SetLastStrategyName(s.Name); err != nil {
				dialog.ShowError(err, w)
				return
			}
			v.app.State.SelectedStrategy.Set(s.Name.String())
		}
		if err = v.app.ReloadStrategies(); err != nil {
			dialog.ShowError(err, w)
			return
		}
		w.Close()
	}
	test := func(compare bool) {
		s, err := snapshot(false)
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		candidates := []domain.Strategy{s}
		if compare && original != nil {
			if s.Name == original.Name {
				candidates[0].Name += " (изменено)"
			}
			candidates = append([]domain.Strategy{*original}, candidates...)
		}
		NewDomainCheckView(v.app).CompareStrategies(candidates)
	}
	compare := widget.NewButton("Сравнить", func() { test(true) })
	if original == nil || original.Custom != nil && original.Custom.Draft {
		compare.Disable()
	}
	draft := widget.NewButton("В черновики", func() { save(true) })
	if original != nil && original.Custom != nil && !original.Custom.Draft && original.Custom.ID == c.ID {
		draft.Disable()
	}
	persist := widget.NewButton("Сохранить", func() { save(false) })
	persist.Importance = widget.HighImportance
	check := widget.NewButton("Проверить", func() { test(false) })
	canCompare := !compare.Disabled()
	setReady := func(ready bool) {
		for _, b := range []*widget.Button{check, persist, compare} {
			if ready && (b != compare || canCompare) {
				b.Enable()
			} else {
				b.Disable()
			}
		}
	}
	return container.NewBorder(nil, nil, container.NewHBox(check, compare), container.NewHBox(draft, widget.NewButton("Отмена", w.Close), persist)), setReady
}
