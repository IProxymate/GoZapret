package ui

import (
	"fmt"
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Изменения отдельного блока попадают в стратегию только по кнопке «Готово».
func (z *strategyWizard) editBlock(index int) {
	z.editing = index
	if index == len(z.blocks) {
		z.model = wizardModel{}
		z.model.chooseConnection(0)
	} else {
		z.model = z.blocks[index]
	}
	z.step = 0
	z.render()
}

func (z *strategyWizard) showBlocks(index int) {
	z.editing = index
	z.model = z.blocks[index]
	z.step = 3
	z.render()
}

func (z *strategyWizard) updateBlocks(blocks []wizardModel, index int) {
	ds, err := wizardDirectives(blocks)
	if err != nil {
		z.warning.SetText(err.Error())
		z.warning.Show()
		return
	}
	z.strategy.Directives = ds
	z.blocks = blocks
	z.showBlocks(index)
}

func (z *strategyWizard) moveBlock(from, to int) {
	blocks := slices.Clone(z.blocks)
	blocks[from], blocks[to] = blocks[to], blocks[from]
	z.updateBlocks(blocks, to)
}

func (z *strategyWizard) blockList() fyne.CanvasObject {
	add := widget.NewButtonWithIcon("Добавить блок", theme.ContentAddIcon(), func() { z.editBlock(len(z.blocks)) })
	box := container.NewVBox(container.NewBorder(nil, nil, widget.NewLabelWithStyle(fmt.Sprintf("Блоки · %d", len(z.blocks)), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), add))
	if len(z.blocks) > 1 {
		box.Add(wizardText("Порядок важен. Поместите правила для отдельных адресов выше общих правил для тех же портов."))
	}
	for i, m := range z.blocks {
		title := fmt.Sprintf("%d. %s · %s", i+1, connections[m.connection].title, m.ports)
		scope := m.target
		if scope == "" {
			scope = "Все адреса"
		}
		if m.exclude != "" {
			scope += "  ·  кроме " + m.exclude
		}
		method := "Разделить сообщение после первого байта"
		if m.action == "fake" {
			method = fmt.Sprintf("Образец %s × %s", m.blob, m.repeats)
		}
		controls := container.NewHBox(widget.NewButton("Изменить", func() { z.editBlock(i) }))
		if len(z.blocks) > 1 {
			up := hintIcon("Переместить выше", theme.MoveUpIcon(), func() { z.moveBlock(i, i-1) })
			down := hintIcon("Переместить ниже", theme.MoveDownIcon(), func() { z.moveBlock(i, i+1) })
			if i == 0 {
				up.Disable()
			}
			if i == len(z.blocks)-1 {
				down.Disable()
			}
			remove := hintIcon("Удалить блок", theme.DeleteIcon(), func() {
				dialog.ShowConfirm("Удалить блок?", title, func(ok bool) {
					if ok {
						z.updateBlocks(slices.Delete(slices.Clone(z.blocks), i, i+1), min(i, len(z.blocks)-2))
					}
				}, z.window)
			})
			controls.Add(up)
			controls.Add(down)
			controls.Add(remove)
		}
		box.Add(widget.NewSeparator())
		box.Add(container.NewBorder(nil, nil, nil, controls, wizardText(title+"\n"+scope+"\n"+method)))
	}
	return box
}
