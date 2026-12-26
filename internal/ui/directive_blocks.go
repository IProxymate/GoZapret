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
)

type directiveBlock struct{ start, end int }

func directiveBlocks(ds []domain.Directive) []directiveBlock {
	blocks := []directiveBlock{}
	start := 0
	for i, d := range ds {
		if d.Kind == "new" {
			blocks = append(blocks, directiveBlock{start, i})
			start = i + 1
		}
	}
	return append(blocks, directiveBlock{start, len(ds)})
}

func (e *directiveEditor) activeBlock() (int, directiveBlock) {
	blocks := directiveBlocks(e.strategy.Directives)
	for i, b := range blocks {
		if e.selected < b.end {
			return i, b
		}
	}
	return len(blocks) - 1, blocks[len(blocks)-1]
}

func blockIssue(ds []domain.Directive) string {
	ports, action := false, false
	for _, d := range ds {
		if err := d.Validate(); err != nil {
			if d.Kind == "lua-desync" {
				if d.Value == "" {
					return "Выберите функцию обработки в списке действий."
				}
				for _, p := range d.Params {
					if p.Key == "blob" && p.Value == "" {
						return "Выберите образец данных в поле blob."
					}
				}
				return "Проверьте действие " + d.Value + ". " + err.Error()
			}
			return "Заполните или исправьте поле «" + directiveTitles[d.Kind] + "»."
		}
		switch d.Kind {
		case "filter-tcp", "filter-udp":
			ports = true
		case "lua-desync":
			action = true
		}
	}
	if !ports {
		return "Выберите TCP или UDP и укажите порты сервера."
	}
	if !action {
		return "Выберите «Добавить действие», чтобы задать способ обработки пакетов."
	}
	return ""
}

func directiveCaption(d domain.Directive) string {
	title := directiveTitles[d.Kind]
	if d.Kind == "lua-desync" {
		title = "Действие"
	}
	value := d.Value
	for _, p := range d.Params {
		if p.Key == "blob" && p.Value != "" {
			value += " · " + p.Value
			break
		}
	}
	if value == "" {
		value = "заполнить"
	}
	if r := []rune(value); len(r) > 26 {
		value = string(r[:25]) + "…"
	}
	return title + "  ·  " + value
}

func (e *directiveEditor) newBlock() {
	ds := e.strategy.Directives
	for _, b := range directiveBlocks(ds) {
		if b.start == b.end {
			e.selectRow(b.start - 1)
			return
		}
	}
	e.strategy.Directives = append(ds, domain.Directive{Kind: "new"})
	e.selectRow(len(ds))
	if e.scroll != nil {
		e.scroll.ScrollToBottom()
	}
}

func (e *directiveEditor) removeBlock(index int) {
	ds := e.strategy.Directives
	b := directiveBlocks(ds)[index]
	if index > 0 {
		b.start--
	} else if b.end < len(ds) {
		b.end++
	}
	e.strategy.Directives = slices.Delete(ds, b.start, b.end)
	e.selectRow(min(b.start, len(e.strategy.Directives)-1))
}

func (e *directiveEditor) renderBlocks() {
	ds := e.strategy.Directives
	active, _ := e.activeBlock()
	e.rows.RemoveAll()
	e.headers = nil
	e.selectedRow = nil
	for i, b := range directiveBlocks(ds) {
		header := widget.NewButton("", func() {
			if b.start == b.end {
				e.selectRow(b.start - 1)
			} else {
				e.selectRow(b.start)
			}
		})
		e.headers = append(e.headers, header)
		header.Alignment = widget.ButtonAlignLeading
		if active == i {
			header.Importance = widget.HighImportance
		}
		remove := hintIcon("Удалить блок", theme.DeleteIcon(), func() {
			if b.start == b.end {
				e.removeBlock(i)
				return
			}
			dialog.ShowConfirm("Удалить блок?", fmt.Sprintf("Все условия и действия блока %d будут удалены.", i+1), func(ok bool) {
				if ok {
					e.removeBlock(i)
				}
			}, e.window)
		})
		e.rows.Add(container.NewBorder(nil, nil, nil, remove, header))
		for j := b.start; j < b.end; j++ {
			e.addRowButton(j)
		}
		if b.start == b.end {
			e.rows.Add(wizardText("Пустой блок. Начните с выбора портов справа."))
		}
		e.rows.Add(widget.NewSeparator())
	}
	e.rows.Refresh()
}

func (e *directiveEditor) addRowButton(j int) {
	d := e.strategy.Directives[j]
	row := widget.NewButton(directiveCaption(d), func() { e.selectRow(j) })
	row.Alignment = widget.ButtonAlignLeading
	row.Importance = widget.LowImportance
	if e.selected == j {
		e.selectedRow = row
		row.Importance = widget.MediumImportance
		row.SetIcon(theme.NavigateNextIcon())
	}
	e.rows.Add(row)
}

func defaultAction(name string) domain.Directive {
	d := domain.Directive{Kind: "lua-desync", Value: name}
	switch name {
	case "fake":
		d.Params = []domain.Parameter{{Key: "blob"}, {Key: "repeats", Value: "2"}}
	case "multisplit", "multidisorder":
		d.Params = []domain.Parameter{{Key: "pos", Value: "1"}}
	case "udplen":
		d.Params = []domain.Parameter{{Key: "increment", Value: "1"}}
	}
	return d
}

func (e *directiveEditor) actionMenu() fyne.CanvasObject {
	var items []*fyne.MenuItem
	for _, name := range []string{"fake", "multisplit", "multidisorder", ""} {
		label := actionLabel(name)
		if name == "" {
			label = "Другая функция Lua…"
		}
		items = append(items, fyne.NewMenuItem(label, func() {
			e.add(defaultAction(name))
		}))
	}
	return e.popup("Добавить действие", items)
}

func (e *directiveEditor) popup(title string, items []*fyne.MenuItem) *widget.Button {
	button := widget.NewButtonWithIcon(title, theme.MenuDropDownIcon(), nil)
	button.OnTapped = func() {
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(button)
		pos.Y += button.Size().Height
		widget.ShowPopUpMenuAtPosition(fyne.NewMenu("", items...), e.window.Canvas(), pos)
	}
	return button
}

func (e *directiveEditor) toolbar() fyne.CanvasObject {
	menu := func(title, kinds string) fyne.CanvasObject {
		var items []*fyne.MenuItem
		for _, kind := range strings.Fields(kinds) {
			items = append(items, fyne.NewMenuItem(directiveTitles[kind]+"   --"+kind, func() { e.add(domain.Directive{Kind: kind}) }))
		}
		return e.popup(title, items)
	}
	port := func(proto string) *widget.Button {
		return widget.NewButton("+ "+proto, func() { e.add(domain.Directive{Kind: "filter-" + strings.ToLower(proto)}) })
	}
	return container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel("1. Порты сервера"), container.NewHBox(port("TCP"), port("UDP"))),
		container.NewBorder(nil, nil, widget.NewLabel("2. Условия · по желанию"), container.NewHBox(
			menu("Адреса", "hostlist hostlist-exclude hostlist-domains hostlist-exclude-domains ipset ipset-exclude ipset-ip ipset-exclude-ip"),
			menu("Фильтры", "filter-l3 filter-l7 payload in-range out-range name"))),
		container.NewBorder(nil, nil, widget.NewLabel("3. Обработка пакетов"), e.actionMenu()))
}
