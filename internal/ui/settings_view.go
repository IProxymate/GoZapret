package ui

import (
	"github.com/IProxymate/GoZapret/internal/config"
	"path/filepath"
	"strings"

	"github.com/IProxymate/GoZapret/internal/app"
	"github.com/IProxymate/GoZapret/internal/domain"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// SettingsView представляет окно настроек
type SettingsView struct {
	app    *app.App
	window fyne.Window
}

// NewSettingsView создает новое окно настроек
func NewSettingsView(a *app.App) *SettingsView {
	return &SettingsView{
		app: a,
	}
}

// Show показывает окно настроек
func (v *SettingsView) Show() {
	v.window = v.app.FyneApp.NewWindow("Настройки")
	v.window.Resize(fyne.NewSize(640, 450))
	v.window.CenterOnScreen()

	content := v.buildContent()
	v.window.SetContent(content)
	v.window.Show()
}

// buildContent строит содержимое окна настроек
func (v *SettingsView) buildContent() fyne.CanvasObject {
	// Путь к ресурсам
	assetsPath := v.app.Services.Config.GetAssetsPath()
	assetsPathEntry := widget.NewEntry()
	assetsPathEntry.SetText(assetsPath.String())
	assetsPathEntry.SetPlaceHolder("Папка zapret2 с bin, lists и lua")

	browseButton := widget.NewButton("Обзор...", func() {
		fileDialog := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
			if err != nil || uri == nil {
				return
			}
			assetsPathEntry.SetText(uri.Path())
		}, v.window)
		fileDialog.Resize(fyne.NewSize(800, 600))
		fileDialog.Show()
	})

	pathContainer := container.NewBorder(nil, nil, nil, browseButton, assetsPathEntry)

	options := v.app.Services.Config.GetEngineOptions()
	ws := widget.NewSelect([]string{"disabled", "ws-disorder", "ws-disorder2", "ws-fake"}, nil)
	ws.SetSelected(options.YoutubeWS)
	tcp, udp := widget.NewEntry(), widget.NewEntry()
	tcp.SetText(options.TCP)
	udp.SetText(options.UDP)
	var names []string
	files, _ := filepath.Glob(filepath.Join(assetsPath.String(), "bin", "*.bin"))
	for _, path := range files {
		name := filepath.Base(path)
		if !strings.HasPrefix(name, "ACTIVE_") {
			names = append(names, name)
		}
	}
	makeSelector := func(value, file string) *widget.Select {
		standard := file + " (по умолчанию)"
		selectBox := widget.NewSelect(append([]string{standard}, names...), nil)
		if value == "" {
			value = standard
		}
		selectBox.SetSelected(value)
		return selectBox
	}
	discordBlob, gameBlob := makeSelector(options.DiscordBlob, "ACTIVE_DISCORD_UDP.bin"), makeSelector(options.GameBlob, "ACTIVE_GAME_UDP.bin")
	// Автозапуск
	autoStartCheck := widget.NewCheck("Запускать приложение автоматически", nil)
	autoStartCheck.SetChecked(v.app.Services.Config.GetAutoStart())
	// Кнопки
	saveButton := widget.NewButton("Сохранить", func() {
		newPath := domain.AssetsPath(assetsPathEntry.Text)

		// Валидируем путь
		if newPath != "" {
			if err := newPath.Validate(); err != nil {
				dialog.ShowError(err, v.window)
				return
			}
		}

		next := domain.EngineOptions{YoutubeWS: ws.Selected, TCP: tcp.Text, UDP: udp.Text}
		if discordBlob.SelectedIndex() > 0 {
			next.DiscordBlob = discordBlob.Selected
		}
		if gameBlob.SelectedIndex() > 0 {
			next.GameBlob = gameBlob.Selected
		}
		if err := next.Validate(); err != nil {
			dialog.ShowError(err, v.window)
			return
		}
		input := config.Settings{AssetsPath: newPath, Engine: next, AutoStart: autoStartCheck.Checked}
		applyChanges(v.app, v.window, "Настройки", func() error { return v.app.Services.Config.ApplySettings(input, v.app.Services.Autostart) }, false)
	})
	saveButton.Importance = widget.HighImportance

	closeButton := widget.NewButton("Закрыть", func() {
		v.window.Close()
	})

	buttonsContainer := container.NewGridWithColumns(2, saveButton, closeButton)

	// Главный контейнер
	content := container.NewVBox(
		widget.NewLabel("Папка ресурсов Flowseal zapret2"),
		pathContainer,
		widget.NewSeparator(),
		widget.NewForm(widget.NewFormItem("YouTube WS", ws), widget.NewFormItem("Порты TCP", tcp), widget.NewFormItem("Порты UDP", udp), widget.NewFormItem("Discord UDP", discordBlob), widget.NewFormItem("Игровой UDP", gameBlob)),
		wizardText("Файлы UDP по умолчанию берутся из папки bin выбранного Flowseal. Другой файл заменяет образец только в рабочей копии GoZapret."),
		autoStartCheck,
		widget.NewSeparator(),
		buttonsContainer,
	)

	return container.NewPadded(content)
}
