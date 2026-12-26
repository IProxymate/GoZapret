package ui

import (
	"fmt"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/process"
)

// Edit a detached sequence so cancelling never mutates the strategy.
func editTemplateProcessing(w fyne.Window, tpl process.Template, root string, r *domain.Rule, done func()) {
	original, err := tpl.Processing(r.Source)
	if err != nil {
		dialog.ShowError(err, w)
		return
	}
	current := original
	if len(r.Processing) > 0 {
		current = r.Processing
	}
	previous := w.Content()
	label, _ := templateLabel(r.Source, tpl.BlockArguments(r.Source))
	e := &directiveEditor{
		window: w, processingOnly: true, blobs: tpl.ProcessingBlobs(root),
		strategy: &domain.CustomStrategy{Directives: domain.CloneDirectives(current)},
		fields:   container.NewVBox(), rows: container.NewVBox(), warning: widget.NewLabel(""), preview: widget.NewLabel(""),
	}
	e.warning.Importance = widget.WarningImportance
	e.warning.Wrapping = fyne.TextWrapWord
	e.preview.TextStyle.Monospace = true
	back := func() { w.SetContent(previous) }
	apply := widget.NewButton("Применить к блоку", func() {
		ds := e.strategy.Directives
		if slices.EqualFunc(ds, original, func(a, b domain.Directive) bool { return a.Arg() == b.Arg() }) {
			ds = nil
		}
		r.Processing = domain.CloneDirectives(ds)
		back()
		done()
	})
	apply.Importance = widget.HighImportance
	e.setReady = func(ok bool) {
		if ok {
			apply.Enable()
		} else {
			apply.Disable()
		}
	}
	reset := widget.NewButtonWithIcon("Вернуть из BAT", theme.ViewRefreshIcon(), func() {
		e.strategy.Directives = domain.CloneDirectives(original)
		e.selectRow(firstAction(original))
	})
	conditions := []*fyne.MenuItem{}
	for _, kind := range []string{"payload", "in-range", "out-range"} {
		conditions = append(conditions, fyne.NewMenuItem(directiveTitles[kind], func() { e.add(domain.Directive{Kind: kind}) }))
	}
	heading := widget.NewLabelWithStyle("Обработка · "+label, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	heading.Truncation = fyne.TextTruncateEllipsis
	head := container.NewVBox(heading,
		wizardText("Выберите строку слева, затем настройте её справа. Условия применяются к действиям ниже."),
		container.NewHBox(e.actionMenu(), e.popup("Добавить условие", conditions)), widget.NewSeparator())
	split := container.NewHSplit(container.NewScroll(e.rows), container.NewVScroll(e.fields))
	split.Offset = 0.39
	preview := container.NewScroll(e.preview)
	preview.SetMinSize(fyne.NewSize(340, 92))
	footer := container.NewVBox(e.warning, widget.NewAccordion(widget.NewAccordionItem("Команды обработки", preview)), widget.NewSeparator(), container.NewBorder(nil, nil, reset, container.NewHBox(widget.NewButton("Отмена", back), apply)))
	w.SetContent(withHints(container.NewPadded(container.NewBorder(head, footer, nil, nil, split))))
	e.selectRow(firstAction(current))
}

func firstAction(ds []domain.Directive) int {
	return slices.IndexFunc(ds, func(d domain.Directive) bool { return d.Kind == "lua-desync" })
}

func (e *directiveEditor) selectProcessingRow() {
	e.rows.RemoveAll()
	e.selectedRow = nil
	for i := range e.strategy.Directives {
		e.addRowButton(i)
	}
	if e.selected >= 0 {
		e.fields.Add(e.editRow(e.selected))
	} else {
		e.fields.Add(wizardText("Выберите «Добавить действие», чтобы задать обработку пакетов."))
	}
	e.fields.Refresh()
	e.rows.Refresh()
	e.changed()
}

func (e *directiveEditor) processingChanged() {
	ds := e.strategy.Directives
	msg := ""
	if err := domain.ValidateProcessing(ds); err != nil {
		msg = err.Error()
	}
	var args []string
	for i, d := range ds {
		args = append(args, d.Arg())
		for _, p := range d.Params {
			if p.Key == "blob" && !slices.Contains(e.blobs, p.Value) && msg == "" {
				msg = fmt.Sprintf("Строка %d. Выберите доступный образец данных.", i+1)
			}
		}
	}
	e.warning.SetText(msg)
	e.setReady(msg == "")
	e.preview.SetText(strings.Join(args, "\n"))
}
