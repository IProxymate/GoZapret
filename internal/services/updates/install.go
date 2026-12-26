package updates

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/process"
	"github.com/IProxymate/GoZapret/internal/services/strategy"
	"github.com/IProxymate/GoZapret/internal/utils"
)

type Controller interface {
	BeginOperation(string) (func(), error)
	IsRunning() bool
	GetCurrentStrategyName() string
	StopDuringOperation() error
	StartDuringOperation(name, mode string) error
}

type Configuration interface {
	process.ConfigManager
	GetConfig() *domain.Config
	GetCustomIpsetPath() string
	GetGameFilterMode() string
	InstallPackage(domain.AssetsPath) error
}

type Installer struct {
	Config     Configuration
	Controller Controller
	Reload     func() error
}

func (i Installer) active() (string, error) {
	if !i.Controller.IsRunning() {
		return "", nil
	}
	name := i.Controller.GetCurrentStrategyName()
	if name == "" {
		return "", fmt.Errorf("не удалось определить активную стратегию")
	}
	return name, nil
}

func (i Installer) restart(name string) error {
	if name == "" {
		return nil
	}
	if err := i.Controller.StartDuringOperation(name, i.Config.GetGameFilterMode()); err != nil {
		return fmt.Errorf("запуск стратегии %q: %w", name, err)
	}
	return nil
}

// InstallArchive validates the candidate while the current process is still
// running. Once InstallPackage commits, the new directory belongs to Config.
func (i Installer) InstallArchive(ctx context.Context, archive string, version *VersionInfo) error {
	parent := filepath.Dir(i.Config.GetHostsDir())
	packages := filepath.Join(parent, "packages")
	if err := os.MkdirAll(packages, 0755); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(packages, "flowseal-*")
	if err != nil {
		return err
	}
	installed := false
	defer func() {
		if !installed {
			os.RemoveAll(dir)
		}
	}()
	path, err := utils.ExtractZip(archive, dir)
	if err != nil {
		return fmt.Errorf("распаковка: %w", err)
	}
	assets := domain.AssetsPath(path)
	if err := assets.Validate(); err != nil {
		return err
	}
	local, err := strategy.NewVersionReader().ReadFromServiceBat(assets)
	if err != nil {
		return err
	}
	actual, err := parseVersion(local)
	if err != nil {
		return err
	}
	expected, err := parseVersion(version.Latest)
	if err != nil {
		return err
	}
	if actual != expected {
		return fmt.Errorf("версия комплекта %s не совпадает с релизом %s", local, version.Latest)
	}
	release, err := i.Controller.BeginOperation("обновление")
	if err != nil {
		return err
	}
	defer release()
	cfg := i.Config.GetConfig()
	current := "0.0.0"
	if cfg.AssetsPath != "" {
		current = cfg.AssetsVersion
	}
	if current != version.Current {
		return fmt.Errorf("комплект изменился, повторите проверку обновлений")
	}
	if ok, err := newer(current, local); err != nil || !ok {
		return fmt.Errorf("версия %s не новее установленной %s", local, current)
	}
	catalog := strategy.NewService(filepath.Join(parent, "strategies"))
	if err := catalog.LoadFromPath(assets); err != nil {
		return err
	}
	active, err := i.active()
	if err != nil {
		return err
	}
	if active != "" {
		candidate, err := catalog.GetByName(domain.StrategyName(active))
		if err != nil {
			return fmt.Errorf("в новом комплекте нет активной стратегии %q: %w", active, err)
		}
		_, err = process.NewArgsBuilder(i.Config).Prepare(candidate, process.NewBatParser(), assets, filepath.Join(path, "bin"), cfg.GetGameFilterMode())
		if err != nil {
			return fmt.Errorf("стратегия %q несовместима с комплектом: %w", active, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if active != "" {
		if err := i.Controller.StopDuringOperation(); err != nil {
			return err
		}
	}
	if err := i.Config.InstallPackage(assets); err != nil {
		return errors.Join(fmt.Errorf("установка комплекта: %w", err), i.restart(active))
	}
	installed = true
	if err := i.Reload(); err != nil {
		return fmt.Errorf("комплект установлен, ошибка загрузки каталога: %w", err)
	}
	if err := i.restart(active); err != nil {
		return fmt.Errorf("комплект установлен: %w", err)
	}
	return nil
}

func (i Installer) InstallIpset(data []byte) (string, error) {
	release, err := i.Controller.BeginOperation("обновление IPSet")
	if err != nil {
		return "", err
	}
	defer release()
	cfg := i.Config.GetConfig()
	active, err := i.active()
	if err != nil {
		return "", err
	}
	changed, err := ApplyIpset(i.Config.GetHostsDir(), cfg.WorkingDir, i.Config.GetCustomIpsetPath(), cfg.IpsetMode, data)
	if err != nil {
		return "", err
	}
	if !changed {
		return "IPSet сохранён. Активный список не изменился.", nil
	}
	if active == "" {
		return "IPSet сохранён.", nil
	}
	if err := i.Controller.StopDuringOperation(); err != nil {
		return "", fmt.Errorf("IPSet сохранён, ошибка остановки: %w", err)
	}
	if err := i.restart(active); err != nil {
		return "", fmt.Errorf("IPSet сохранён: %w", err)
	}
	return "IPSet сохранён. Отправлена команда перезапуска стратегии.", nil
}
