package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/process"
)

type strategyWizard struct {
	view             *MainView
	window           fyne.Window
	model            wizardModel
	blocks           []wizardModel
	editing          int
	strategy         domain.CustomStrategy
	original         *domain.Strategy
	title, desc      *widget.Entry
	body, footer     *fyne.Container
	heading, warning *widget.Label
	progress         *widget.ProgressBar
	step             int
	blobs, lists     []string
}

func (v *MainView) newWizard() {
	v.openWizard(domain.CustomStrategy{Schema: 2, ID: domain.NewStrategyID()}, nil, nil)
}
func (v *MainView) openWizard(c domain.CustomStrategy, original *domain.Strategy, blocks []wizardModel) {
	w := v.app.FyneApp.NewWindow("Стратегия • Пошаговая настройка")
	z := &strategyWizard{
		view: v, window: w, strategy: c, original: original, blocks: blocks,
		title: widget.NewEntry(), desc: widget.NewEntry(),
		body: container.NewStack(), footer: container.NewStack(),
		heading: widget.NewLabel(""), warning: widget.NewLabel(""), progress: widget.NewProgressBar(),
	}
	z.model.chooseConnection(0)
	if len(blocks) > 0 {
		z.step = 3
		z.model = blocks[0]
	}
	z.progress.TextFormatter = func() string { return "" }
	z.heading.TextStyle.Bold = true
	z.warning.Importance = widget.DangerImportance
	z.warning.Wrapping = fyne.TextWrapWord
	z.warning.Hide()
	z.title.SetText(c.Name.String())
	z.desc.SetText(c.Description)
	z.title.SetPlaceHolder("Например, «Домашние сайты»")
	z.desc.SetPlaceHolder("Комментарий для себя, необязательно")
	head := container.NewVBox(z.heading, z.progress)
	bottom := container.NewVBox(z.warning, widget.NewSeparator(), z.footer)
	w.SetContent(withHints(container.NewPadded(container.NewBorder(head, bottom, nil, nil, container.NewVScroll(z.body)))))
	w.Resize(fyne.NewSize(760, 560))
	z.render()
	w.Show()
	root := v.app.Services.Config.GetWorkingDir()
	closed := false
	w.SetOnClosed(func() { closed = true })
	go func() {
		names, _ := process.AvailableBlobs(root)
		files, _ := os.ReadDir(filepath.Join(root, "lists"))
		fyne.Do(func() {
			if closed {
				return
			}
			for name := range names {
				z.blobs = append(z.blobs, name)
			}
			slices.Sort(z.blobs)
			for _, file := range files {
				if file.Type().IsRegular() && strings.HasSuffix(file.Name(), ".txt") {
					z.lists = append(z.lists, file.Name())
				}
			}
			if z.step == 2 || z.step == 1 && audiences[z.model.audience].example == "" {
				z.render()
			}
		})
	}()
}

func wizardText(msg string) *widget.Label {
	l := widget.NewLabel(msg)
	l.Wrapping = fyne.TextWrapWord
	return l
}
func wizardField(title, help string, field fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVBox(container.NewHBox(widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), hoverHelp(help)), field)
}
func (z *strategyWizard) render() {
	headings := []string{"Какое соединение обрабатывать?", "Где применять правило?", "Как обработать начало соединения?", "Проверьте стратегию"}
	heading := fmt.Sprintf("Шаг %d из 4    •    %s", z.step+1, headings[z.step])
	if z.step < 3 {
		heading = fmt.Sprintf("Блок %d   ·   %s", z.editing+1, heading)
	}
	z.heading.SetText(heading)
	z.progress.SetValue(float64(z.step+1) / 4)
	z.warning.Hide()
	z.body.RemoveAll()
	z.footer.RemoveAll()
	pages := []func() fyne.CanvasObject{z.connectionPage, z.scopePage, z.actionPage, z.reviewPage}
	z.body.Add(pages[z.step]())
	back := widget.NewButtonWithIcon("Назад", theme.NavigateBackIcon(), func() { z.step--; z.render() })
	if z.step == 0 {
		back.Disable()
	}
	if z.step == 3 {
		z.footer.Add(container.NewBorder(nil, nil, back, nil, z.view.strategyActions(z.window, &z.strategy, z.original, z.title, z.desc)))
	} else {
		next := widget.NewButton("Далее", z.advance)
		next.Importance = widget.HighImportance
		cancel := widget.NewButton("Отмена", z.window.Close)
		if len(z.blocks) > 0 {
			cancel = widget.NewButton("К списку без изменений", func() { z.showBlocks(min(z.editing, len(z.blocks)-1)) })
		}
		if z.step == 2 {
			next.SetText("Готово")
		}
		z.footer.Add(container.NewBorder(nil, nil, back, container.NewHBox(cancel, next)))
	}
	z.body.Refresh()
	z.footer.Refresh()
}
func (z *strategyWizard) advance() {
	_, err := z.model.rules(z.step)
	if a := audiences[z.model.audience]; err == nil && z.step == 1 && a.kind != "" && a.example == "" {
		if !slices.Contains(z.lists, z.model.target) || (z.model.exclude != "" && !slices.Contains(z.lists, z.model.exclude)) {
			err = fmt.Errorf("Выберите доступные файлы из папки lists")
		}
	}
	if err == nil && z.step == 2 && z.model.action == "fake" && !slices.Contains(z.blobs, z.model.blob) {
		err = fmt.Errorf("Выберите доступный образец из комплекта")
	}
	if err != nil {
		z.warning.SetText(err.Error())
		z.warning.Show()
		return
	}
	if z.step == 2 {
		blocks := slices.Clone(z.blocks)
		if z.editing == len(blocks) {
			blocks = append(blocks, z.model)
		} else {
			blocks[z.editing] = z.model
		}
		z.updateBlocks(blocks, z.editing)
		return
	}
	z.step++
	z.render()
}
func (z *strategyWizard) connectionPage() fyne.CanvasObject {
	m := &z.model
	options := []string{}
	for _, p := range connections {
		options = append(options, p.title)
	}
	choice := widget.NewRadioGroup(options, nil)
	choice.Required = true
	choice.SetSelected(options[m.connection])
	note := wizardText(connections[m.connection].explanation)
	ports := widget.NewEntry()
	ports.SetText(m.ports)
	ports.SetPlaceHolder("Например, 5000 или 5000-5010")
	ports.OnChanged = func(v string) { m.ports = v }
	choice.OnChanged = func(value string) {
		i := slices.Index(options, value)
		if i < 0 || m.connection == i {
			return
		}
		m.chooseConnection(i)
		z.render()
	}
	field := wizardField("Порты сервера", "Можно указать несколько портов и диапазонов через запятую. Выберите только те, которые использует приложение.", ports)
	if !connections[m.connection].genericUDP() {
		item := widget.NewAccordionItem("Порты · "+m.ports, field)
		accordion := widget.NewAccordion(item)
		ports.OnChanged = func(v string) {
			m.ports = v
			item.Title = "Порты · " + v
			accordion.Refresh()
		}
		field = accordion
	}
	return container.NewVBox(choice, note, field)
}
func (z *strategyWizard) scopePage() fyne.CanvasObject {
	m := &z.model
	options := []string{}
	intro := "Начните с одного сайта. Так проще проверить результат и не затронуть остальные подключения."
	udp := connections[m.connection].genericUDP()
	if udp {
		intro = "В UDP-пакете может не быть имени сайта. Ограничьте правило адресами серверов или оставьте только фильтр портов."
	}
	for _, a := range audiences {
		if udp && strings.HasPrefix(a.kind, "hostlist") {
			continue
		}
		options = append(options, a.title)
	}
	target := widget.NewSelect(options, nil)
	target.SetSelected(audiences[m.audience].title)
	target.OnChanged = func(value string) {
		if i := slices.IndexFunc(audiences, func(a audienceChoice) bool { return a.title == value }); i >= 0 && i != m.audience {
			m.audience = i
			m.target = ""
			m.exclude = ""
			z.render()
		}
	}
	a := audiences[m.audience]
	box := container.NewVBox(wizardText(intro), target, wizardText(a.help))
	if a.kind == "" {
		return box
	}
	input := func(dest *string, optional bool) fyne.CanvasObject {
		if a.example != "" {
			field := widget.NewEntry()
			field.SetText(*dest)
			field.SetPlaceHolder(a.example)
			field.OnChanged = func(v string) { *dest = v }
			return field
		}
		opts := slices.Clone(z.lists)
		if optional {
			opts = append([]string{"Без исключений"}, opts...)
		}
		field := widget.NewSelect(opts, nil)
		field.SetSelected(*dest)
		field.OnChanged = func(v string) {
			if v == "Без исключений" {
				v = ""
			}
			*dest = v
		}
		return field
	}
	box.Add(input(&m.target, false))
	box.Add(widget.NewAccordion(widget.NewAccordionItem("Исключения • необязательно", wizardField("Пропустить", "Если адрес попадает в основной список и в исключения, правило к нему не применяется. Используйте тот же формат, что и выше.", input(&m.exclude, true)))))
	return box
}
func (z *strategyWizard) actionPage() fyne.CanvasObject {
	m := &z.model
	p := connections[m.connection]
	box := container.NewVBox(wizardText("Мастер ограничит обработку началом соединения. Какой способ подходит вашей сети, можно выяснить при проверке."))
	if p.filter == "filter-tcp" && p.prefix != "" {
		opts := []string{"Разделить сообщение", "Добавить пакет с образцом"}
		sel := widget.NewRadioGroup(opts, nil)
		sel.Required = true
		sel.SetSelected(opts[0])
		if m.action == "fake" {
			sel.SetSelected(opts[1])
		}
		sel.OnChanged = func(v string) {
			m.action = "multisplit"
			if v == opts[1] {
				m.action = "fake"
			}
			z.render()
		}
		box.Add(sel)
	}
	if m.action == "multisplit" {
		box.Add(widget.NewCard("Разделить сообщение", "", wizardText("Начальное сообщение TCP передаётся по частям. Мастер разделит его после первого байта. Отдельный файл не нужен.")))
		return box
	}
	names := []string{}
	for _, name := range z.blobs {
		if p.acceptsSample(name) {
			names = append(names, name)
		}
	}
	sel := widget.NewSelect(names, nil)
	sel.PlaceHolder = "Выберите образец"
	if p.genericUDP() {
		box.Add(wizardText("Для игры можно выбрать ACTIVE_GAME, если он есть в комплекте. Образец определяет содержимое дополнительного пакета. Порты и адреса задаются на предыдущих шагах."))
	}
	sel.SetSelected(m.blob)
	sel.OnChanged = func(v string) { m.blob = v }
	count := widget.NewEntry()
	count.SetText(m.repeats)
	count.OnChanged = func(v string) { m.repeats = v }
	box.Add(wizardText("Будет отправлен дополнительный пакет с готовыми данными. Имя образца указывает на его содержимое и не меняет выбранные сайты."))
	if len(names) == 0 {
		box.Add(wizardText("Нет подходящих образцов. Проверьте папку комплекта в настройках."))
	}
	box.Add(wizardField("Образец данных", "Список взят из установленного комплекта. Показаны образцы для выбранного протокола.", sel))
	box.Add(wizardField("Число повторов", "Сколько раз отправить дополнительный пакет. Больше повторов увеличивает трафик и не гарантирует улучшения.", count))
	return box
}
func (z *strategyWizard) reviewPage() fyne.CanvasObject {
	if z.title.Text == "" {
		z.title.SetText(connections[z.blocks[0].connection].title)
	}
	details := widget.NewLabel(strings.Join(z.strategy.Arguments(), "\n"))
	details.TextStyle.Monospace = true
	scroll := container.NewScroll(details)
	scroll.SetMinSize(fyne.NewSize(360, 120))
	advanced := widget.NewButton("Открыть в расширенном редакторе", func() {
		z.strategy.Name = domain.StrategyName(z.title.Text)
		z.strategy.Description = z.desc.Text
		z.view.editDirectives(z.strategy, z.original)
		z.window.Close()
	})
	return container.NewVBox(widget.NewForm(widget.NewFormItem("Название", z.title), widget.NewFormItem("Описание", z.desc)), z.blockList(), widget.NewAccordion(widget.NewAccordionItem("Посмотреть команды", scroll)), advanced, wizardText("Сохранение не переключит активную стратегию. «Проверить» запустит отдельный тест."))
}
