package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/strategy"
)

// Settings contains only the fields edited by the settings window.
type Settings struct {
	AssetsPath domain.AssetsPath
	Engine     domain.EngineOptions
	AutoStart  bool
}

func (m *Manager) ApplySettings(s Settings, auto AutostartSetter) error {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	c := m.GetConfig()
	if s.AutoStart == c.AutoStart {
		auto = nil
	} else if auto == nil {
		return errors.New("служба автозапуска недоступна")
	}
	c.AutoStart = s.AutoStart
	if err := s.Engine.Validate(); err != nil {
		return err
	}
	rebuild := s.AssetsPath != c.AssetsPath || c.WorkingDir == "" || c.Engine.DiscordBlob != s.Engine.DiscordBlob || c.Engine.GameBlob != s.Engine.GameBlob
	if c.AssetsPath != s.AssetsPath && s.AssetsPath != "" && c.Engine.YoutubeWS == "" && s.Engine == c.Engine.Defaults() {
		options, mode := packageOptions(s.AssetsPath)
		s.Engine = options
		c.SetGameFilterMode(mode)
	}
	c.Engine = s.Engine
	if s.AssetsPath == "" {
		if c.AssetsPath != "" {
			return errors.New("выберите папку ресурсов")
		}
		return m.commitAutostart(*c, auto)
	}
	if rebuild {
		return m.install(c, s.AssetsPath, auto)
	}
	return m.commitAutostart(*c, auto)
}

// install stages a complete package before publishing the settings.
// Callers hold writeMu but readers still see the previous configuration.
func (m *Manager) install(c *domain.Config, path domain.AssetsPath, auto AutostartSetter) error {
	if _, err := strategy.NewLoader(strategy.NewDescriptionGenerator()).LoadFromPath(path); err != nil {
		return fmt.Errorf("каталог стратегий: %w", err)
	}
	if err := m.workspace.EnsureHostsDirectory(); err != nil {
		return err
	}
	work, err := os.MkdirTemp(filepath.Dir(m.configPath), "working-")
	if err != nil {
		return err
	}
	if err = m.prepareFiles(path, work, c.Engine, c.IpsetMode); err == nil {
		c.AssetsPath, c.LastAssetsPath, c.WorkingDir = path, path, work
		c.AssetsVersion, _ = strategy.NewVersionReader().ReadFromServiceBat(path)
		err = m.commitAutostart(*c, auto)
	}
	if err != nil {
		return errors.Join(err, os.RemoveAll(work))
	}
	return nil
}

func setAndVerify(auto AutostartSetter, enabled bool) error {
	if err := auto.SetAutoStart(enabled); err != nil {
		return err
	}
	state, err := auto.IsAutoStartEnabled()
	if err != nil {
		return err
	}
	if state != enabled {
		return fmt.Errorf("Windows не применила настройку автозапуска (фактическое состояние %t)", state)
	}
	return nil
}

func (m *Manager) commitAutostart(c domain.Config, auto AutostartSetter) error {
	if auto == nil {
		return m.commit(c)
	}
	before, err := auto.IsAutoStartEnabled()
	if err != nil {
		return fmt.Errorf("проверка автозапуска: %w", err)
	}
	if before == c.AutoStart {
		return m.commit(c)
	}
	if err = setAndVerify(auto, c.AutoStart); err == nil {
		err = m.commit(c)
	}
	if err == nil {
		return nil
	}
	if actual, e := auto.IsAutoStartEnabled(); e != nil || actual != before {
		if restoreErr := setAndVerify(auto, before); restoreErr != nil {
			return errors.Join(err, fmt.Errorf("не удалось восстановить автозапуск Windows: %w", restoreErr))
		}
	}
	return err
}
