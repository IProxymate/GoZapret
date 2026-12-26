package ui

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/IProxymate/GoZapret/internal/app"
	"github.com/IProxymate/GoZapret/internal/config"
	"github.com/IProxymate/GoZapret/internal/services/updates"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

var extCfg = config.GetExternalConfig()

// HelpView представляет функционал меню помощи
type HelpView struct {
	app *app.App
}

// NewHelpView создает новый HelpView
func NewHelpView(a *app.App) *HelpView {
	return &HelpView{
		app: a,
	}
}

// ShowAbout показывает окно "О программе"
func (v *HelpView) ShowAbout() {
	cfg := v.app.Services.Config.GetConfig()

	// Создаём отдельное окно вместо диалога
	aboutWindow := v.app.FyneApp.NewWindow("О программе")
	aboutWindow.Resize(fyne.NewSize(550, 500))
	aboutWindow.CenterOnScreen()

	// Заголовок
	titleLabel := widget.NewLabelWithStyle("GoZapret", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	subtitleLabel := widget.NewLabelWithStyle("Графический интерфейс для winws2 (zapret2)", fyne.TextAlignCenter, fyne.TextStyle{Italic: true})

	// Версия
	versionCard := widget.NewCard("", "", container.NewVBox(
		container.NewHBox(
			widget.NewLabel("Версия приложения:"),
			widget.NewLabelWithStyle(cfg.Version, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		),
		container.NewHBox(
			widget.NewLabel("Ресурсы "+cfg.AssetsVersion),
			widget.NewLabel(v.truncatePath(cfg.AssetsPath.String(), 40)),
		),
	))

	// Описание
	descriptionText := `GoZapret предоставляет удобный графический интерфейс для управления zapret - инструментом для обхода DPI-блокировок интернет-ресурсов.

Приложение позволяет легко переключаться между стратегиями обхода, настраивать параметры и диагностировать проблемы.`

	descLabel := widget.NewLabel(descriptionText)
	descLabel.Wrapping = fyne.TextWrapWord

	// Возможности
	featuresText := `• Запуск и остановка стратегий zapret
• Выбор стратегии из списка доступных
• Режим Game Filter для игрового трафика
• Управление режимами IPset (any/none/loaded)
• Диагностика системы и проверка конфликтов
• Проверка доступности доменов
• Мониторинг приложения
• Очистка кэша Discord
• Автозапуск при старте системы
• Проверка обновлений
• Редактирование списков доменов`

	featuresLabel := widget.NewLabel(featuresText)
	featuresCard := widget.NewCard("Возможности", "", featuresLabel)

	// Ссылки
	repoLink := widget.NewHyperlink("GitHub: zapret-discord-youtube", parseURL(extCfg.ZapretResourcesGitHubURL()))
	guiRepoLink := widget.NewHyperlink("GitHub: GoZapret (GUI)", parseURL(extCfg.GoZapretGitHubURL()))
	issuesLink := widget.NewHyperlink("Сообщить о проблеме", parseURL(extCfg.GoZapretIssuesURL()))
	originalLink := widget.NewHyperlink("Оригинальный zapret (bol-van)", parseURL(extCfg.OriginalZapretGitHubURL()))

	linksCard := widget.NewCard("Ссылки", "", container.NewVBox(
		guiRepoLink,
		repoLink,
		issuesLink,
		originalLink,
	))

	// Благодарности
	thanksText := `• bol-van - автор оригинального zapret
• Flowseal - адаптация для Discord/YouTube
• Сообщество - тестирование и обратная связь`
	thanksLabel := widget.NewLabel(thanksText)
	thanksCard := widget.NewCard("Благодарности", "", thanksLabel)

	// Копирайт
	copyrightLabel := widget.NewLabelWithStyle("© 2024-2025 GoZapret", fyne.TextAlignCenter, fyne.TextStyle{})

	// Кнопка закрытия
	closeButton := widget.NewButton("Закрыть", func() {
		aboutWindow.Close()
	})

	// Компоновка
	content := container.NewVBox(
		titleLabel,
		subtitleLabel,
		widget.NewSeparator(),
		versionCard,
		widget.NewSeparator(),
		descLabel,
		widget.NewSeparator(),
		featuresCard,
		linksCard,
		thanksCard,
		widget.NewSeparator(),
		copyrightLabel,
		closeButton,
	)

	scroll := container.NewScroll(content)
	aboutWindow.SetContent(container.NewPadded(scroll))
	aboutWindow.Show()
}

// truncatePath обрезает путь если он слишком длинный
func (v *HelpView) truncatePath(path string, maxLen int) string {
	if len(path) <= maxLen {
		return path
	}
	if path == "" {
		return "Не задан"
	}
	return "..." + path[len(path)-maxLen+3:]
}

// parseURL парсит URL для гиперссылки
func parseURL(urlStr string) *url.URL {
	u, _ := url.Parse(urlStr)
	return u
}

func (v *HelpView) installer() updates.Installer {
	return updates.Installer{Config: v.app.Services.Config, Controller: v.app.Services.StrategyController, Reload: v.app.ReloadStrategies}
}

func (v *HelpView) runUpdate(title string, work func(context.Context) (string, error)) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	progress := dialog.NewCustom(title, "Отменить", widget.NewProgressBarInfinite(), v.app.Window)
	progress.SetOnClosed(cancel)
	progress.Show()
	go func() {
		defer cancel()
		msg, err := work(ctx)
		fyne.Do(func() {
			progress.Hide()
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					dialog.ShowError(err, v.app.Window)
				}
				return
			}
			dialog.ShowInformation(title, msg, v.app.Window)
		})
	}()
}

func (v *HelpView) CheckAllUpdates() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	progress := dialog.NewCustom("Проверка обновлений", "Отменить", widget.NewProgressBarInfinite(), v.app.Window)
	progress.SetOnClosed(cancel)
	progress.Show()
	go func() {
		defer cancel()
		cfg := v.app.Services.Config.GetConfig()
		current := cfg.AssetsVersion
		if cfg.AssetsPath == "" {
			current = "0.0.0"
		}
		var appVersion *updates.VersionInfo
		var appErr error
		var checks sync.WaitGroup
		checks.Add(1)
		go func() {
			defer checks.Done()
			appVersion, appErr = v.app.Services.SelfUpdate.CheckForUpdates(ctx)
		}()
		resources, resourceErr := v.app.Services.Update.CheckForUpdates(ctx, current)
		checks.Wait()
		if ctx.Err() == context.Canceled {
			return
		}
		fyne.Do(func() {
			progress.Hide()
			body := container.NewVBox()
			add := func(name string, version *updates.VersionInfo, err error) {
				label := widget.NewLabel("")
				label.Wrapping = fyne.TextWrapWord
				switch {
				case err != nil:
					label.SetText(fmt.Sprintf("%s · %v", name, err))
				case version.IsNewer:
					label.SetText(fmt.Sprintf("%s · %s → %s", name, version.Current, version.Latest))
				default:
					label.SetText(fmt.Sprintf("%s · %s. Новых версий нет.", name, version.Current))
				}
				body.Add(label)
			}
			add("GoZapret", appVersion, appErr)
			body.Add(widget.NewHyperlink("Открыть релизы GoZapret на GitHub", parseURL(extCfg.GoZapretGitHubURL()+"/releases")))
			body.Add(widget.NewSeparator())
			add("Ресурсы Flowseal", resources, resourceErr)
			d := dialog.NewCustom("Обновления", "Закрыть", body, v.app.Window)
			if resources != nil && resources.IsNewer {
				body.Add(widget.NewButton("Установить ресурсы "+resources.Latest, func() {
					d.Hide()
					v.runUpdate("Установка ресурсов", func(ctx context.Context) (string, error) {
						dir, err := os.MkdirTemp("", "zapret-update-*")
						if err != nil {
							return "", err
						}
						defer os.RemoveAll(dir)
						download, err := v.app.Services.Update.DownloadRelease(ctx, resources, dir)
						if err != nil {
							return "", err
						}
						if err = v.installer().InstallArchive(ctx, download.FilePath, resources); err != nil {
							return "", err
						}
						v.app.State.GameFilterMode.Set(v.app.Services.Config.GetGameFilterMode())
						return "Установлен комплект " + resources.Latest, nil
					})
				}))
				body.Add(widget.NewButton("Скачать ZIP отдельно…", func() {
					dialog.ShowFolderOpen(func(dir fyne.ListableURI, err error) {
						if err != nil {
							dialog.ShowError(err, v.app.Window)
							return
						}
						if dir == nil {
							return
						}
						d.Hide()
						v.runUpdate("Загрузка архива", func(ctx context.Context) (string, error) {
							result, err := v.app.Services.Update.DownloadRelease(ctx, resources, dir.Path())
							if err != nil {
								return "", err
							}
							return result.FilePath, nil
						})
					}, v.app.Window)
				}))
			}
			d.Resize(fyne.NewSize(460, 340))
			d.Show()
		})
	}()
}

func (v *HelpView) UpdateIpsetList() {
	v.runUpdate("Обновление IPSet", func(ctx context.Context) (string, error) {
		data, err := v.app.Services.Update.DownloadIpset(ctx)
		if err != nil {
			return "", err
		}
		if err = ctx.Err(); err != nil {
			return "", err
		}
		return v.installer().InstallIpset(data)
	})
}
