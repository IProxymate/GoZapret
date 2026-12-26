package ui

import (
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/IProxymate/GoZapret/internal/domain"
	dc "github.com/IProxymate/GoZapret/internal/services/domain_check"
	"path/filepath"
	"strings"
)

func (v *DomainCheckView) CompareStrategies(s []domain.Strategy) {
	v.snapshots = s
	win := v.app.FyneApp.NewWindow("Сравнение стратегий")
	win.SetContent(v.createStrategyTestTab(win))
	win.Resize(fyne.NewSize(930, 670))
	win.Show()
}
func (v *DomainCheckView) historyDir() string {
	return filepath.Join(filepath.Dir(v.app.Services.Config.GetHostsDir()), "history")
}

func reportRows(r dc.RunReport, previous *dc.RunReport) fyne.CanvasObject {
	rows := container.NewVBox()
	rows.Add(widget.NewLabel("Успешные запросы  ·  медиана подключения / первого байта (мс, число замеров)  ·  совпадения"))
	for _, row := range r.Rows {
		summary := func(a dc.Attempt) string {
			if a.Failed {
				return "Ошибка процесса"
			}
			ok, n := a.Counts()
			median := func(first bool) string {
				ms, k := a.Median(first)
				if k == 0 {
					return "—"
				}
				return fmt.Sprintf("%.0f (%d)", ms, k)
			}
			return fmt.Sprintf("%d/%d   ·   %s / %s", ok, n, median(false), median(true))
		}
		stable := "нет повтора"
		if same, n := row.Stability(); n > 0 {
			stable = fmt.Sprintf("%d/%d", same, n)
		} else if row.Repeat != nil {
			stable = "нет данных"
		}
		title := fmt.Sprintf("%s    %d    ·    %s    ·    %s", row.Name, row.Score, summary(row.First), stable)
		var details strings.Builder
		if previous != nil && previous.Comparable(r) {
			for _, old := range previous.Rows {
				if old.Name == row.Name {
					fmt.Fprintf(&details, "Ранее %d, изменение %+d\n", old.Score, row.Score-old.Score)
					for i, q := range row.First.Checks {
						if i < len(old.First.Checks) {
							p := old.First.Checks[i]
							if p.Target == q.Target && q.Protocol == p.Protocol && q.Status != p.Status {
								fmt.Fprintf(&details, "%s %s   %s → %s\n", q.Target, q.Protocol, p.Status, q.Status)
							}
						}
					}
				}
			}
		}
		render := func(name string, a dc.Attempt) {
			fmt.Fprintf(&details, "%s   %d   ·   %s\n", name, a.Score, summary(a))
			for _, q := range a.Checks {
				fmt.Fprintf(&details, "%s   %s   %s   %s\n", q.Target, q.Protocol, q.Status, q.Reason)
			}
		}
		render("Первый замер", row.First)
		if row.Repeat != nil {
			render("Повтор", *row.Repeat)
		}
		label := widget.NewLabel(details.String())
		label.Wrapping = fyne.TextWrapWord
		rows.Add(widget.NewAccordion(widget.NewAccordionItem(title, label)))
	}
	return rows
}
func (v *DomainCheckView) showHistory(win fyne.Window) {
	go func() {
		runs, err := dc.ReadReports(v.historyDir())
		fyne.Do(func() { v.renderHistory(win, runs, err) })
	}()
}
func (v *DomainCheckView) renderHistory(win fyne.Window, runs []dc.RunReport, err error) {
	if err != nil {
		dialog.ShowError(err, win)
		return
	}
	if len(runs) == 0 {
		dialog.ShowInformation("История", "Сохранённых проверок пока нет.", win)
		return
	}
	names := make([]string, len(runs))
	for i, r := range runs {
		names[i] = fmt.Sprintf("%d. %s · %s · %s %s", i+1, r.StartedAt.Local().Format("02.01.06 15:04"), r.Version, r.Mode, r.Incomplete)
	}
	rows := container.NewVScroll(container.NewVBox())
	rows.SetMinSize(fyne.NewSize(750, 390))
	selectRun := widget.NewSelect(names, func(name string) {
		for i, r := range runs {
			if names[i] != name {
				continue
			}
			var prev *dc.RunReport
			info := fmt.Sprintf("Контрольный замер %d", r.Control.Score)
			for j := i + 1; j < len(runs); j++ {
				if r.Comparable(runs[j]) && runs[j].Incomplete == "" {
					prev = &runs[j]
					info += " · сравнение с " + names[j]
					break
				}
			}
			rows.Content = container.NewVBox(widget.NewLabel(info), reportRows(r, prev))
			rows.ScrollToTop()
			rows.Refresh()
			break
		}
	})
	selectRun.SetSelectedIndex(0)
	dialog.ShowCustom("История проверок", "Закрыть", container.NewBorder(selectRun, nil, nil, nil, rows), win)
}
