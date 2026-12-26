package ui

import (
	"testing"

	"fyne.io/fyne/v2"
)

func TestStrategiesInToolsMenu(t *testing.T) {
	view := &MainView{helpView: &HelpView{}}
	var strategies *fyne.Menu
	for _, menu := range view.buildMenu().Items {
		if menu.Label == "Стратегии" {
			t.Fatal("duplicate top-level menu")
		}
		if menu.Label == "Инструменты" {
			for _, item := range menu.Items {
				if item.Label == "Стратегии" {
					strategies = item.ChildMenu
				}
			}
		}
	}
	if strategies == nil {
		t.Fatal("missing strategies submenu")
	}
	commands := 0
	for _, item := range strategies.Items {
		if item.IsSeparator {
			continue
		}
		if item.Action == nil {
			t.Errorf("missing action for %q", item.Label)
		}
		commands++
	}
	if commands != 6 {
		t.Fatalf("expected 6 strategy commands, got %d", commands)
	}
}
