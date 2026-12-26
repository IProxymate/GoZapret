package ui

import (
	"fmt"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"github.com/IProxymate/GoZapret/internal/services/process"
	"path/filepath"
	"sort"
	"strings"

	"github.com/IProxymate/GoZapret/internal/app"
	"github.com/IProxymate/GoZapret/internal/domain"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// MainView представляет главный вид приложения
type MainView struct {
	app             *app.App
	helpView        *HelpView
	profileButtons  *fyne.Container
	profileRevision uint64

	// Флаг завершения инициализации UI
	uiInitialized bool
}

// NewMainView создает новый главный вид
func NewMainView(a *app.App) *MainView {
	return &MainView{
		app:           a,
		helpView:      NewHelpView(a),
		uiInitialized: false,
	}
}

// restartCurrentStrategyIfRunning перезапускает текущую стратегию, если процесс запущен.
// Делегирует вызов App.RestartCurrentStrategy()
func (v *MainView) restartCurrentStrategyIfRunning() {
	v.app.RestartCurrentStrategy()
}

// Build строит UI главного вида
func (v *MainView) Build() fyne.CanvasObject {
	status := widget.NewLabelWithData(v.app.State.StatusText)
	selected := widget.NewLabelWithData(v.app.State.SelectedStrategy)
	selected.TextStyle = fyne.TextStyle{Bold: true}
	choose := widget.NewButtonWithIcon("Выбрать…", theme.SearchIcon(), v.chooseStrategy)
	v.app.Window.SetMainMenu(v.buildMenu())
	game, ipset := v.createGameFilterSelect(), v.createIpsetSelect()
	v.app.State.Testing.AddListener(binding.NewDataListener(func() {
		if testing, _ := v.app.State.Testing.Get(); testing {
			choose.Disable()
			game.Disable()
			ipset.Disable()
		} else {
			choose.Enable()
			game.Enable()
			ipset.Enable()
		}
	}))
	content := mainPanel(status, v.profileBar(), selected, choose, game, ipset, v.createControlButtons())

	// Устанавливаем флаг после полной инициализации UI
	// чтобы дать время всем биндингам стабилизироваться
	go func() {
		fyne.Do(func() {
			v.uiInitialized = true
		})
	}()

	return withHints(content)
}

func listMenu(name string, include, exclude func()) *fyne.MenuItem {
	item := fyne.NewMenuItem(name, nil)
	item.ChildMenu = fyne.NewMenu(name, fyne.NewMenuItem("Включения", include), fyne.NewMenuItem("Исключения", exclude))
	return item
}

func (v *MainView) buildMenu() *fyne.MainMenu {
	item := fyne.NewMenuItem
	strategies := item("Стратегии", nil)
	strategies.ChildMenu = v.strategyMenu()
	return fyne.NewMainMenu(
		fyne.NewMenu("Файл", item("Настройки…", v.showSettings), item("Профили…", v.showProfiles), item("Перечитать стратегии", v.reloadStrategies)),
		fyne.NewMenu("Списки", listMenu("Домены", v.showIncludedDomains, v.showExcludedDomains),
			listMenu("Подсети", v.showCustomIpset, func() {
				NewIpsetListView(v.app, filepath.Join(v.app.Services.Config.GetHostsDir(), "ipset-exclusions.txt"), "Исключённые подсети").Show()
			}), fyne.NewMenuItemSeparator(), item("Файл hosts", v.showHostsEditor)),
		fyne.NewMenu("Инструменты", strategies, fyne.NewMenuItemSeparator(),
			item("Диагностика системы…", v.runDiagnostics), item("Проверка соединения и подбор стратегии…", v.showDomainCheck),
			item("Монитор подключений…", v.showAppMonitor), fyne.NewMenuItemSeparator(), item("Очистить кэш Discord…", v.clearCache)),
		fyne.NewMenu("Обновления", item("Проверить обновления приложения и ресурсов…", v.helpView.CheckAllUpdates), item("Обновить список IPSet…", v.helpView.UpdateIpsetList)),
		fyne.NewMenu("Помощь", item("О программе…", v.helpView.ShowAbout)),
	)
}

func mainPanel(status, profiles, selected, choose, gameFilter, ipset, actions fyne.CanvasObject) fyne.CanvasObject {
	strategy := container.NewBorder(nil, nil, nil, choose, selected)
	fields := container.NewGridWithColumns(2,
		container.New(layout.NewCustomPaddedLayout(0, 0, 0, 8), container.NewVBox(widget.NewLabel("Game Filter"), gameFilter)),
		container.New(layout.NewCustomPaddedLayout(0, 0, 8, 0), container.NewVBox(widget.NewLabel("IPSet"), ipset)))
	filters := widget.NewCard("Фильтры трафика", "", container.New(layout.NewCustomPaddedLayout(4, 10, 8, 8), fields))
	body := container.New(layout.NewCustomPaddedVBoxLayout(16),
		status, widget.NewSeparator(), profiles,
		container.NewVBox(widget.NewLabelWithStyle("Стратегия", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), strategy),
		filters)
	footer := container.New(layout.NewCustomPaddedLayout(18, 0, 0, 0), actions)
	return container.New(layout.NewCustomPaddedLayout(18, 20, 24, 24), container.NewBorder(nil, footer, nil, nil, body))
}

// chooseStrategy groups the package variants and keeps the original BAT name for launch.
func (v *MainView) chooseStrategy() {
	items, _ := v.app.State.Strategies.Get()
	current, _ := v.app.State.SelectedStrategy.Get()
	search := widget.NewEntry()
	search.SetPlaceHolder("Поиск по названию стратегии")
	groups := container.NewVBox()
	scroll := container.NewVScroll(groups)
	scroll.SetMinSize(fyne.NewSize(440, 280))
	picker := dialog.NewCustom("Выбор стратегии", "Закрыть", container.NewBorder(search, nil, nil, nil, scroll), v.app.Window)
	render := func(query string) {
		groups.RemoveAll()
		query = strings.ToLower(strings.TrimSpace(query))
		for _, family := range []string{"Мои стратегии", "Основные", "FAKE TLS AUTO", "SIMPLE FAKE"} {
			var names []string
			for _, name := range items {
				category := "Основные"
				if st, err := v.app.Services.Strategy.GetByName(domain.StrategyName(name)); err == nil && st.Custom != nil {
					category = "Мои стратегии"
				} else if strings.Contains(name, "FAKE TLS AUTO") {
					category = "FAKE TLS AUTO"
				} else if strings.Contains(name, "SIMPLE FAKE") {
					category = "SIMPLE FAKE"
				}
				if category == family && strings.Contains(strings.ToLower(name), query) {
					names = append(names, name)
				}
			}
			if len(names) == 0 {
				continue
			}
			sort.Slice(names, func(i, j int) bool {
				if len(names[i]) != len(names[j]) {
					return len(names[i]) < len(names[j])
				}
				return names[i] < names[j]
			})
			grid := container.NewGridWithColumns(4)
			for _, name := range names {
				label := strings.TrimSuffix(strings.TrimPrefix(name, "general ("), ")")
				if family == "Мои стратегии" {
					label = name
				} else if family != "Основные" {
					label = strings.TrimSpace(strings.TrimPrefix(label, family))
					if label == "" {
						label = "general"
					}
				}
				btn := widget.NewButton(label, func() {
					if current != name {
						if err := v.app.Services.Config.SetLastStrategyName(domain.StrategyName(name)); err != nil {
							dialog.ShowError(err, v.app.Window)
							return
						}
						v.app.State.SelectedStrategy.Set(name)
						v.restartCurrentStrategyIfRunning()
					}
					picker.Hide()
				})
				if name == current {
					btn.Importance = widget.HighImportance
				}
				grid.Add(btn)
			}
			groups.Add(widget.NewLabelWithStyle(family, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
			groups.Add(grid)
		}
		if len(groups.Objects) == 0 {
			groups.Add(widget.NewLabel("Стратегии не найдены"))
		}
		groups.Refresh()
	}
	search.OnChanged = render
	render("")
	picker.Show()
	v.app.Window.Canvas().Focus(search)
}

// createGameFilterSelect создает выпадающий список для выбора режима Game Filter
func (v *MainView) createGameFilterSelect() *widget.Select {
	// Получаем метки и значения
	labels := domain.GameFilterModeLabels()
	modeStrings := domain.AllGameFilterModeStrings()

	// Создаём список отображаемых меток
	displayLabels := make([]string, len(modeStrings))
	for i, mode := range modeStrings {
		displayLabels[i] = labels[mode]
	}

	// Маппинг label -> mode и mode -> label
	labelToMode := make(map[string]string, len(modeStrings))
	modeToLabel := make(map[string]string, len(modeStrings))
	for _, mode := range modeStrings {
		labelToMode[labels[mode]] = mode
		modeToLabel[mode] = labels[mode]
	}

	gameFilterSelect := widget.NewSelect(displayLabels, func(label string) {
		// Игнорируем изменения до завершения инициализации UI
		if !v.uiInitialized {
			return
		}

		mode, ok := labelToMode[label]
		if !ok {
			return
		}

		// Сохраняем новое значение в конфиг
		if v.app.Services.Config.GetGameFilterMode() == mode {
			return
		}
		if err := v.app.Services.Config.SetGameFilterMode(mode); err != nil {
			dialog.ShowError(err, v.app.Window)
			return
		}
		v.app.State.GameFilterMode.Set(mode)

		// Перезапускаем стратегию, если процесс запущен
		v.restartCurrentStrategyIfRunning()
	})

	// Привязываем к состоянию
	v.app.State.GameFilterMode.AddListener(binding.NewDataListener(func() {
		mode, _ := v.app.State.GameFilterMode.Get()
		if label, ok := modeToLabel[mode]; ok {
			gameFilterSelect.SetSelected(label)
		}
	}))

	// Устанавливаем начальное значение
	currentMode, _ := v.app.State.GameFilterMode.Get()
	if label, ok := modeToLabel[currentMode]; ok {
		gameFilterSelect.SetSelected(label)
	}

	return gameFilterSelect
}

// createIpsetSelect создает выпадающий список для выбора режима IPset
func (v *MainView) createIpsetSelect() *widget.Select {
	// Создаем Select с начальными опциями
	options := domain.AllIpsetModeStrings()
	ipsetSelect := widget.NewSelect(options, func(mode string) {
		// Игнорируем изменения до завершения инициализации UI
		if !v.uiInitialized {
			return
		}

		// Сохраняем новое значение в конфиг
		cfg := v.app.Services.Config
		old := cfg.GetIpsetMode()
		if old == mode {
			return
		}
		if err := cfg.SetIpsetMode(mode); err != nil {
			dialog.ShowError(err, v.app.Window)
			return
		}
		if dir := cfg.GetWorkingDir(); dir != "" {
			if err := v.app.Services.Ipset.UpdateIpsetFile(dir, mode); err != nil {
				_ = cfg.SetIpsetMode(old)
				dialog.ShowError(err, v.app.Window)
				return
			}
		}
		v.app.State.IpsetMode.Set(mode)
		// Перезапускаем стратегию, если процесс запущен
		v.restartCurrentStrategyIfRunning()
	})

	// Привязываем режим ipset
	v.app.State.IpsetMode.AddListener(binding.NewDataListener(func() {
		mode, _ := v.app.State.IpsetMode.Get()
		ipsetSelect.SetSelected(mode)
	}))

	// Устанавливаем начальное значение
	mode, _ := v.app.State.IpsetMode.Get()
	if mode != "" {
		ipsetSelect.SetSelected(mode)
	}

	return ipsetSelect
}

// createControlButtons создает кнопки управления
func (v *MainView) createControlButtons() fyne.CanvasObject {
	start := widget.NewButton("Запустить", v.handleStart)
	start.Importance = widget.SuccessImportance
	stop := widget.NewButton("Остановить", v.handleStop)
	stop.Importance = widget.DangerImportance
	refresh := func() {
		stop.SetText("Остановить")
		stop.OnTapped = v.handleStop
		if testing, _ := v.app.State.Testing.Get(); testing {
			start.Disable()
			stop.SetText("Прервать тест без перезапуска")
			stop.Enable()
			return
		}
		if v.app.Services.Process.IsRunning() {
			start.Disable()
			stop.Enable()
			return
		}
		pid, err := process.NewWindowsProcessMonitor().FindWinws()
		if err != nil {
			start.Disable()
			stop.Disable()
			return
		}
		if pid != 0 {
			start.Disable()
			stop.SetText(fmt.Sprintf("Остановить внешний (PID %d)", pid))
			stop.OnTapped = v.stopExternal
			stop.Enable()
			return
		}
		stop.Disable()
		selected, _ := v.app.State.SelectedStrategy.Get()
		if selected == "" {
			start.Disable()
		} else {
			start.Enable()
		}
	}
	v.app.State.SelectedStrategy.AddListener(binding.NewDataListener(refresh))
	v.app.State.StatusText.AddListener(binding.NewDataListener(refresh))
	v.app.State.IsRunning.AddListener(binding.NewDataListener(refresh))
	v.app.State.Testing.AddListener(binding.NewDataListener(refresh))
	refresh()
	return container.NewGridWithColumns(2, start, stop)
}

func (v *MainView) stopExternal() {
	if v.app.Services.Process.IsRunning() {
		v.app.UpdateStatus()
		return
	}
	instance, err := process.NewWindowsProcessMonitor().OpenExternal()
	if err != nil {
		dialog.ShowError(err, v.app.Window)
		v.app.UpdateStatus()
		return
	}
	confirm := dialog.NewConfirm("Остановить внешний zapret2?", fmt.Sprintf("%s\nPID %d", instance.Path, instance.PID), func(ok bool) {
		defer instance.Close()
		if ok {
			if err := instance.Stop(); err != nil {
				dialog.ShowError(err, v.app.Window)
			}
		}
		v.app.UpdateStatus()
	}, v.app.Window)
	confirm.SetConfirmText("Остановить")
	confirm.SetDismissText("Отмена")
	confirm.Show()
}

// handleStart обрабатывает запуск стратегии
func (v *MainView) handleStart() {
	// Проверяем права администратора
	if !v.app.Services.Admin.IsAdmin() {
		dialog.ShowInformation("Требуются права администратора",
			"Для работы winws требуются права администратора.\n"+
				"Пожалуйста, запустите приложение от имени администратора.",
			v.app.Window)
		return
	}

	// Получаем выбранную стратегию и настройки
	strategyName, _ := v.app.State.SelectedStrategy.Get()
	gameFilterMode, _ := v.app.State.GameFilterMode.Get()

	// Запускаем через контроллер в фоне: старт проверяет, что winws действительно
	// поднялся, и при необходимости повторяет попытку — UI блокировать нельзя.
	// Статус обновится автоматически через EventBus.
	go func() {
		if err := v.app.Services.StrategyController.StartStrategy(strategyName, gameFilterMode); err != nil {
			fyne.Do(func() {
				dialog.ShowError(err, v.app.Window)
			})
		}
	}()
}

// handleStop обрабатывает остановку процесса
func (v *MainView) handleStop() {
	// Останавливаем через контроллер (статус обновится автоматически через EventBus)
	err := v.app.Services.StrategyController.StopStrategy()
	if err != nil {
		dialog.ShowError(err, v.app.Window)
		return
	}

}

// runDiagnostics запускает диагностику
func (v *MainView) runDiagnostics() {
	// Создаем прогресс бар
	progressBar := widget.NewProgressBarInfinite()
	progressBar.Resize(fyne.NewSize(300, 30))

	// Создаем диалог с прогресс баром
	dialogContent := container.NewVBox(
		widget.NewLabel("Выполняется диагностика системы..."),
		progressBar,
	)

	dialog := dialog.NewCustomWithoutButtons("Диагностика", dialogContent, v.app.Window)
	dialog.Show()

	// Запускаем диагностику в горутине
	go func() {
		results := v.app.Services.Diagnostics.RunAll()
		pkg := &domain.DiagnosticResult{Name: "Комплект zapret2", Success: true, Message: "OK", Details: map[string]interface{}{}}
		if err := v.app.Services.Config.GetAssetsPath().Validate(); err != nil {
			pkg.Success = false
			pkg.Message = err.Error()
		}
		results = append([]*domain.DiagnosticResult{pkg}, results...)

		// Закрываем прогресс и показываем результаты
		fyne.Do(func() {
			dialog.Hide()
			v.showDiagnosticResults(results)
		})
	}()
}

// showDiagnosticResults показывает результаты диагностики
func (v *MainView) showDiagnosticResults(results []*domain.DiagnosticResult) {
	// Подсчитываем статистику
	successCount := 0
	warnCount := 0
	errorCount := 0
	for _, r := range results {
		if r.Success {
			successCount++
		} else if r.Message == "WARN" {
			warnCount++
		} else {
			errorCount++
		}
	}

	// Создаём заголовок со статистикой
	statsText := fmt.Sprintf("Всего проверок: %d | ✓ Успешно: %d | ⚠ Предупреждения: %d | ✗ Ошибки: %d",
		len(results), successCount, warnCount, errorCount)
	statsLabel := widget.NewLabel(statsText)
	statsLabel.Importance = widget.MediumImportance

	// Создаем список результатов с детальной информацией
	resultsList := container.NewVBox()

	for _, result := range results {
		// Определяем статус и цвет
		var statusIcon string
		var importance widget.Importance
		if result.Success {
			statusIcon = "✓"
			importance = widget.SuccessImportance
		} else if result.Message == "WARN" {
			statusIcon = "⚠"
			importance = widget.WarningImportance
		} else {
			statusIcon = "✗"
			importance = widget.DangerImportance
		}

		// Название проверки со статусом
		titleLabel := widget.NewLabel(fmt.Sprintf("%s %s", statusIcon, result.Name))
		titleLabel.Importance = importance
		titleLabel.TextStyle = fyne.TextStyle{Bold: true}

		// Детали результата
		detailText := ""
		if resultDetail, ok := result.Details["result"].(string); ok {
			detailText = resultDetail
		}

		// Добавляем подсказку если есть
		if hint, ok := result.Details["hint"].(string); ok && hint != "" {
			detailText += "\n💡 " + hint
		}

		detailLabel := widget.NewLabel(detailText)
		detailLabel.Wrapping = fyne.TextWrapWord

		// Создаем карточку для каждого результата
		card := widget.NewCard("", "", container.NewVBox(titleLabel, detailLabel))
		resultsList.Add(card)
	}

	// Скролл для списка результатов
	scroll := container.NewScroll(resultsList)
	scroll.SetMinSize(fyne.NewSize(600, 400))

	// Общий контейнер
	content := container.NewBorder(
		statsLabel, // top
		nil,        // bottom
		nil,        // left
		nil,        // right
		scroll,     // center
	)

	dialog.ShowCustom("Результаты диагностики", "Закрыть", content, v.app.Window)
}

// clearCache очищает кэш Discord
func (v *MainView) clearCache() {
	dialog.ShowConfirm("Подтверждение",
		"Вы уверены, что хотите очистить кэш Discord?\nDiscord будет закрыт.",
		func(confirmed bool) {
			if !confirmed {
				return
			}

			// Убиваем процессы Discord
			v.app.Services.Cache.KillDiscordProcesses()

			// Очищаем кэш
			if err := v.app.Services.Cache.ClearDiscordCache(); err != nil {
				dialog.ShowError(err, v.app.Window)
				return
			}

			dialog.ShowInformation("Успех", "Кэш Discord успешно очищен", v.app.Window)
		},
		v.app.Window)
}

// showSettings показывает окно настроек
func (v *MainView) showSettings() {
	settingsView := NewSettingsView(v.app)
	settingsView.Show()
}

// showIncludedDomains показывает окно редактирования включенных доменов
func (v *MainView) showIncludedDomains() {
	filePath := v.app.Services.Config.GetExtraListPath()
	domainListView := NewDomainListView(v.app, filePath, "Включенные домены")
	domainListView.Show()
}

// showExcludedDomains показывает окно редактирования исключенных доменов
func (v *MainView) showExcludedDomains() {
	filePath := v.app.Services.Config.GetExcludeListPath()
	domainListView := NewDomainListView(v.app, filePath, "Исключенные домены")
	domainListView.Show()
}

// showCustomIpset показывает окно редактирования пользовательских подсетей
func (v *MainView) showCustomIpset() {
	filePath := v.app.Services.Config.GetCustomIpsetPath()
	ipsetListView := NewIpsetListView(v.app, filePath, "Пользовательские подсети (IPset)")
	ipsetListView.Show()
}

// showDomainCheck показывает окно проверки домена
func (v *MainView) showDomainCheck() {
	domainCheckView := NewDomainCheckView(v.app)
	domainCheckView.Show()
}

// showAppMonitor показывает окно мониторинга приложения
func (v *MainView) showAppMonitor() {
	appMonitorView := NewAppMonitorView(v.app)
	appMonitorView.Show()
}

// showHostsEditor показывает окно редактирования файла hosts
func (v *MainView) showHostsEditor() {
	hostsView := NewHostsView(v.app)
	hostsView.Show()
}

// reloadStrategies перечитывает список стратегий и обновляет файлы в рабочей директории
func (v *MainView) reloadStrategies() {
	// Создаем прогресс бар
	progressBar := widget.NewProgressBarInfinite()
	progressBar.Resize(fyne.NewSize(300, 30))

	// Создаем диалог с прогресс баром
	dialogContent := container.NewVBox(
		widget.NewLabel("Обновление стратегий..."),
		progressBar,
	)

	progressDialog := dialog.NewCustomWithoutButtons("Обновление", dialogContent, v.app.Window)
	progressDialog.Show()

	// Запускаем обновление в горутине
	go func() {
		err := v.app.ReloadStrategies()

		fyne.Do(func() {
			progressDialog.Hide()
			if err != nil {
				dialog.ShowError(err, v.app.Window)
				return
			}
			dialog.ShowInformation("Успех", "Стратегии успешно обновлены", v.app.Window)
		})
	}()
}
