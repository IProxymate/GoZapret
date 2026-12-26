package ui

import (
	"fmt"
	"os"
	"path/filepath"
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

type directiveEditor struct {
	strategy         *domain.CustomStrategy
	window           fyne.Window
	rows, fields     *fyne.Container
	preview, warning *widget.Label
	blobs, lists     []string
	selected         int
	scroll           *container.Scroll
	setReady         func(bool)
	headers          []*widget.Button
	selectedRow      *widget.Button
	jump             *widget.Button
	processingOnly   bool
}

func (v *MainView) editDirectives(c domain.CustomStrategy, original *domain.Strategy) {
	w := v.app.FyneApp.NewWindow("Конструктор правил zapret2")
	e := &directiveEditor{strategy: &c, window: w, rows: container.NewVBox(), fields: container.NewVBox(), preview: widget.NewLabel(""), warning: widget.NewLabel(""), selected: -1}
	title, desc := widget.NewEntry(), widget.NewEntry()
	title.SetText(c.Name.String())
	desc.SetText(c.Description)
	desc.SetPlaceHolder("Описание")
	e.warning.Wrapping = fyne.TextWrapWord
	e.warning.Importance = widget.WarningImportance
	e.preview.TextStyle.Monospace = true
	preview := container.NewScroll(e.preview)
	preview.SetMinSize(fyne.NewSize(400, 135))
	e.scroll = container.NewScroll(e.rows)
	addBlock := widget.NewButtonWithIcon("Добавить блок", theme.ContentAddIcon(), e.newBlock)
	left := container.NewBorder(container.NewBorder(nil, nil, addBlock, widget.NewButton("Вставить…", e.paste)), nil, nil, nil, e.scroll)
	right := container.NewVScroll(e.fields)
	split := container.NewHSplit(left, right)
	split.Offset = 0.41
	copyArgs := widget.NewButton("Копировать", func() { w.Clipboard().SetContent(e.preview.Text) })
	previewHead := container.NewBorder(nil, nil, container.NewHBox(widget.NewLabel("Аргументы winws2"), hoverHelp("Порты перехвата собираются из TCP и UDP всех блоков. Пути к файлам показаны с переменными комплекта. При запуске они заменяются путями рабочей копии.")), copyArgs)
	commands := widget.NewAccordion(widget.NewAccordionItem("Команды winws2", container.NewVBox(previewHead, preview)))
	actions, ready := v.strategyActionBar(w, &c, original, title, desc)
	e.setReady = ready
	e.jump = widget.NewButton("", nil)
	footer := container.NewVBox(container.NewBorder(nil, nil, nil, e.jump, e.warning), commands, widget.NewSeparator(), actions)
	title.SetPlaceHolder("Название стратегии")
	head := container.NewVBox(container.NewGridWithColumns(2, title, desc), wizardText("Каждый блок задаёт, какие соединения выбрать и что с ними делать. Слева выберите блок или строку, справа настройте её. Блоки проверяются сверху вниз."), widget.NewSeparator())
	w.SetContent(withHints(container.NewPadded(container.NewBorder(head, footer, nil, nil, split))))
	w.Resize(fyne.NewSize(990, 755))
	e.selectRow(0)
	w.Show()
	root := v.app.Services.Config.GetWorkingDir()
	go func() {
		blobs, err := process.AvailableBlobs(root)
		entries, listErr := os.ReadDir(filepath.Join(root, "lists"))
		fyne.Do(func() {
			for k := range blobs {
				e.blobs = append(e.blobs, k)
			}
			slices.Sort(e.blobs)
			for _, file := range entries {
				if file.Type().IsRegular() {
					e.lists = append(e.lists, file.Name())
				}
			}
			e.selectRow(e.selected)
			if err != nil || listErr != nil {
				e.warning.SetText("Проверьте папку комплекта. Не удалось прочитать все списки и blobs.lua.")
			}
		})
	}()
}

func (e *directiveEditor) paste() {
	entry := widget.NewMultiLineEntry()
	entry.SetMinRowsVisible(7)
	entry.SetPlaceHolder("--filter-udp=443\n--payload=quic_initial\n--lua-desync=fake:blob=quic_google2:repeats=2")
	d := dialog.NewCustomConfirm("Аргументы по одному на строку", "Добавить", "Отмена", entry, func(ok bool) {
		if !ok {
			return
		}
		var result []domain.Directive
		for i, line := range strings.Split(entry.Text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			arg, err := domain.ParseDirective(line)
			if err != nil {
				dialog.ShowError(fmt.Errorf("строка %d: %w", i+1, err), e.window)
				return
			}
			result = append(result, arg)
		}
		e.add(result...)
	}, e.window)
	d.Resize(fyne.NewSize(600, 340))
	d.Show()
}

func (e *directiveEditor) add(ds ...domain.Directive) {
	if len(ds) == 0 {
		return
	}
	_, b := e.activeBlock()
	at := b.end
	if len(ds) == 1 && (strings.HasPrefix(ds[0].Kind, "filter-") || strings.HasPrefix(ds[0].Kind, "ipset") || strings.HasPrefix(ds[0].Kind, "hostlist") || ds[0].Kind == "name") {
		for i := b.start; i < b.end; i++ {
			switch e.strategy.Directives[i].Kind {
			case "lua-desync", "payload", "in-range", "out-range":
				at = i
			}
			if at != b.end {
				break
			}
		}
	}
	e.strategy.Directives = slices.Insert(e.strategy.Directives, at, ds...)
	e.selectRow(at + len(ds) - 1)
}

func (e *directiveEditor) selectRow(idx int) {
	ds := e.strategy.Directives
	e.selected = min(max(-1, idx), len(ds)-1)
	if e.selected < 0 && len(ds) > 0 && ds[0].Kind != "new" {
		e.selected = 0
	}
	e.fields.RemoveAll()
	if e.processingOnly {
		e.selectProcessingRow()
		return
	}
	i, _ := e.activeBlock()
	title := fmt.Sprintf("Блок %d из %d", i+1, len(directiveBlocks(ds)))
	e.fields.Add(widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	e.fields.Add(e.toolbar())
	e.fields.Add(widget.NewSeparator())
	if e.selected >= 0 && ds[e.selected].Kind != "new" {
		e.fields.Add(e.editRow(e.selected))
	} else {
		e.fields.Add(wizardText("Для сайта с HTTPS обычно выбирают TCP и порт 443. Для HTTP/3 выберите UDP и порт 443. Затем добавьте действие."))
	}
	e.fields.Refresh()
	e.renderBlocks()
	e.changed()
}

func (e *directiveEditor) editRow(i int) fyne.CanvasObject {
	ds := e.strategy.Directives
	move := func(to int) { ds[i], ds[to] = ds[to], ds[i]; e.selectRow(to) }
	up := hintIcon("Переместить строку выше", theme.MoveUpIcon(), func() { move(i - 1) })
	down := hintIcon("Переместить строку ниже", theme.MoveDownIcon(), func() { move(i + 1) })
	if i == 0 || ds[i-1].Kind == "new" {
		up.Disable()
	}
	if i+1 == len(ds) || ds[i+1].Kind == "new" {
		down.Disable()
	}
	duplicate := hintIcon("Дублировать строку", theme.ContentCopyIcon(), func() {
		d := ds[i]
		d.Params = slices.Clone(d.Params)
		e.strategy.Directives = slices.Insert(ds, i+1, d)
		e.selectRow(i + 1)
	})
	remove := hintIcon("Удалить строку", theme.DeleteIcon(), func() {
		e.strategy.Directives = slices.Delete(ds, i, i+1)
		if i < len(e.strategy.Directives) && e.strategy.Directives[i].Kind == "new" {
			e.selectRow(i - 1)
		} else {
			e.selectRow(i)
		}
	})
	head := container.NewBorder(nil, nil, widget.NewLabelWithStyle("--"+ds[i].Kind, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), container.NewHBox(up, down, duplicate, remove))
	return container.NewVBox(head, directiveFields(&ds[i], e.blobs, e.lists, e.changed))
}
func (e *directiveEditor) changed() {
	c := *e.strategy
	c.Name = "preview"
	c.Draft = false
	if e.selectedRow != nil {
		e.selectedRow.SetText(directiveCaption(c.Directives[e.selected]))
	}
	if e.processingOnly {
		e.processingChanged()
		return
	}
	msg := ""
	active, _ := e.activeBlock()
	if e.jump != nil {
		e.jump.Hide()
	}
	for i, b := range directiveBlocks(c.Directives) {
		issue := blockIssue(c.Directives[b.start:b.end])
		status := "готов"
		if issue != "" {
			status = "нужно заполнить"
		}
		e.headers[i].SetText(fmt.Sprintf("Блок %d   ·   %s", i+1, status))
		if issue != "" && (msg == "" || active == i) {
			msg = fmt.Sprintf("Блок %d. %s", i+1, issue)
			if e.jump != nil {
				if active == i {
					e.jump.Hide()
				} else {
					msg = fmt.Sprintf("В блоке %d остались незаполненные настройки.", i+1)
					e.jump.SetText(fmt.Sprintf("К блоку %d", i+1))
					e.jump.OnTapped = func() { e.headers[i].OnTapped() }
					e.jump.Show()
				}
			}
		}
	}
	if err := c.Validate(); err != nil && msg == "" {
		msg = err.Error()
	}
	e.warning.SetText(msg)
	if e.setReady != nil {
		e.setReady(msg == "")
	}
	args := c.Arguments()
	for i, d := range c.Directives {
		j := len(args) - len(c.Directives) + i
		if args[j] == "" {
			args[j] = "--" + d.Kind + "=…"
		}
	}
	e.preview.SetText(strings.Join(args, "\n"))
}
