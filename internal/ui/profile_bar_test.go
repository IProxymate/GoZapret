package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/IProxymate/GoZapret/internal/config"
)

func TestProfileBarConfirmation(t *testing.T) {
	before := config.Profile{Domains: "example.org", Exclusions: "local", Networks: "192.0.2.0/24", ExcludedNetworks: "192.0.2.3"}
	next := before
	next.Strategy = "new"
	next.IpsetMode = "none"
	if len(changedLists(before, next)) != 0 || profileMatches(before, next) {
		t.Fatal("changing strategy or settings should switch directly")
	}
	next.Domains = "example.net"
	if len(changedLists(before, next)) != 1 {
		t.Fatal("equal list sizes must still prompt when content differs")
	}
	if len(changedLists(before, config.Profile{})) != 4 {
		t.Fatal("clearing all lists should include each in the confirmation")
	}
}

func TestProfileBarMatchAfterResolution(t *testing.T) {
	current := config.Profile{Name: "current", Strategy: "alpha"}
	target := config.Profile{Name: "saved", Strategy: "alpha", StrategyID: "custom"}
	if !profileMatches(current, target) {
		t.Fatal("snapshot name and resolved profile ID should not affect equality")
	}
	target.Domains = "example.org"
	if profileMatches(current, target) {
		t.Fatal("profile is inactive after list edits")
	}
}

func TestProfileActionHint(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("profiles")
	defer w.Close()
	clicks := 0
	b := hintIcon("Сохранить текущий профиль", theme.DocumentSaveIcon(), func() { clicks++ })
	w.SetContent(withHints(container.NewCenter(b)))
	w.Resize(fyne.NewSize(400, 200))
	w.Show()
	b.MouseIn(&desktop.MouseEvent{})
	if b.Text != "" || b.Icon == nil || b.tip == nil || clicks != 0 {
		t.Fatal("expected icon and hover hint")
	}
	test.Tap(b)
	if clicks != 1 || b.tip != nil {
		t.Fatal("icon action")
	}
	b.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	b.Disable()
	b.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if clicks != 2 {
		t.Fatal("disabled action or keyboard activation", clicks)
	}
}
