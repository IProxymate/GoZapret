package app

import (
	"fyne.io/fyne/v2/test"
	"log/slog"
	"testing"

	"github.com/IProxymate/GoZapret/internal/domain"
)

type catalogConfig struct{ ConfigService }

func (catalogConfig) GetAssetsPath() domain.AssetsPath { return "resources" }
func (catalogConfig) GetVersion() string               { return "2.0.0" }

func (catalogConfig) GetLastStrategyName() domain.StrategyName { return "general" }

type catalogService struct {
	StrategyService
	loaded domain.AssetsPath
}

func (s *catalogService) LoadFromPath(p domain.AssetsPath) error { s.loaded = p; return nil }
func (*catalogService) GetAll() []domain.Strategy                { return []domain.Strategy{{Name: "general"}} }
func (*catalogService) ReadVersionFromServiceBat(domain.AssetsPath) (string, error) {
	return "2.0.0", nil
}

// The catalog configuration exposes no workspace preparation or process operations.
func TestReloadStrategiesOnlyReadsCatalog(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()
	cfg := catalogConfig{}
	catalog := &catalogService{}
	controller := NewStrategyController(slog.Default(), cfg, catalog, nil, NewEventBus())
	a := App{Logger: slog.Default(), State: NewState(), Services: &Services{Config: cfg, Strategy: catalog, StrategyController: controller}}

	if err := a.ReloadStrategies(); err != nil {
		t.Fatal(err)
	}
	if catalog.loaded != cfg.GetAssetsPath() {
		t.Fatal("resource catalog was not reloaded")
	}
}
