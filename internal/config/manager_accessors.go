package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/ipset"
)

// --- Пути к файлам (делегирование в WorkspaceManager) ---

// GetHostsDir возвращает путь к директории hosts
func (m *Manager) GetHostsDir() string {
	return m.workspace.GetHostsDir()
}

// GetExtraListPath возвращает путь к файлу list-extra.txt
func (m *Manager) GetExtraListPath() string {
	return m.workspace.GetExtraListPath()
}

// GetExcludeListPath возвращает путь к файлу list-extra-exclude.txt
func (m *Manager) GetExcludeListPath() string {
	return m.workspace.GetExcludeListPath()
}

// GetCustomIpsetPath возвращает путь к файлу ipset-include-user.txt
func (m *Manager) GetCustomIpsetPath() string {
	return m.workspace.GetCustomIpsetPath()
}

// --- AssetsPath ---

// GetAssetsPath возвращает путь к ресурсам
func (m *Manager) GetAssetsPath() domain.AssetsPath {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config.AssetsPath
}

// SetAssetsPath устанавливает путь к ресурсам
func (m *Manager) SetAssetsPath(path domain.AssetsPath) error {
	return m.UpdateConfig(func(c *domain.Config) {
		if c.AssetsPath != path {
			if c.Engine.YoutubeWS == "" && path != "" {
				options, mode := packageOptions(path)
				c.Engine = options
				c.SetGameFilterMode(mode)
			}
			c.LastAssetsPath = ""
			c.AssetsVersion = ""
		}
		c.AssetsPath = path
	})
}

// --- Рабочая директория ---

// GetWorkingDir возвращает рабочую директорию
func (m *Manager) GetWorkingDir() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config.WorkingDir
}

// SetWorkingDir устанавливает рабочую директорию
func (m *Manager) SetWorkingDir(dir string) error {
	return m.UpdateConfig(func(c *domain.Config) { c.WorkingDir = dir })
}

// PrepareWorkingDirectory подготавливает рабочую директорию
func (m *Manager) PrepareWorkingDirectory() error {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	c := m.GetConfig()
	if c.AssetsPath == "" {
		return fmt.Errorf("путь к ресурсам не задан")
	}
	c.WorkingDir = m.workspace.EnsureWorkingDir(c.WorkingDir)
	if err := m.prepareFiles(c.AssetsPath, c.WorkingDir, c.Engine, c.IpsetMode); err != nil {
		return err
	}
	c.LastAssetsPath = c.AssetsPath
	return m.commit(*c)
}

// --- Стратегии ---

// GetLastStrategyName возвращает имя последней стратегии
func (m *Manager) GetLastStrategyName() domain.StrategyName {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config.LastStrategyName
}

// SetLastStrategyName устанавливает имя последней стратегии
func (m *Manager) SetLastStrategyName(name domain.StrategyName) error {
	return m.UpdateConfig(func(c *domain.Config) { c.LastStrategyName = name })
}

// --- Автозапуск ---

// GetAutoStart возвращает состояние автозапуска
func (m *Manager) GetAutoStart() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config.AutoStart
}

// SetAutoStart устанавливает состояние автозапуска
func (m *Manager) SetAutoStart(enabled bool) error {
	return m.UpdateConfig(func(c *domain.Config) { c.AutoStart = enabled })
}

// AutostartSetter интерфейс для установки автозапуска
type AutostartSetter interface {
	SetAutoStart(enabled bool) error
	IsAutoStartEnabled() (bool, error)
}

// SetAutoStartWithService устанавливает состояние автозапуска через сервис
func (m *Manager) SetAutoStartWithService(enabled bool, autostartService AutostartSetter) error {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	c := m.GetConfig()
	c.AutoStart = enabled
	return m.commitAutostart(*c, autostartService)
}

// --- Настройки ---

// GetGameFilterMode возвращает режим Game Filter
func (m *Manager) GetGameFilterMode() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config.GetGameFilterMode().String()
}

// SetGameFilterMode устанавливает режим Game Filter
func (m *Manager) SetGameFilterMode(mode string) error {
	return m.UpdateConfig(func(c *domain.Config) { c.SetGameFilterMode(domain.GameFilterMode(mode)) })
}

// GetIpsetMode возвращает режим ipset
func (m *Manager) GetIpsetMode() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config.IpsetMode
}

// SetIpsetMode устанавливает режим ipset
func (m *Manager) SetIpsetMode(mode string) error {
	return m.UpdateConfig(func(c *domain.Config) { c.IpsetMode = mode })
}

// --- Версия ---

// GetVersion возвращает версию Zapret
func (m *Manager) GetVersion() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config.AssetsVersion
}

// SetVersion устанавливает версию Zapret
func (m *Manager) SetVersion(version string) error {
	return m.UpdateConfig(func(c *domain.Config) { c.AssetsVersion = version })
}

// --- LastAssetsPath ---

// GetLastAssetsPath возвращает последний путь к ресурсам
func (m *Manager) GetLastAssetsPath() domain.AssetsPath {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config.LastAssetsPath
}

// SetLastAssetsPath устанавливает последний путь к ресурсам
func (m *Manager) SetLastAssetsPath(path domain.AssetsPath) error {
	return m.UpdateConfig(func(c *domain.Config) { c.LastAssetsPath = path })
}

func packageOptions(path domain.AssetsPath) (domain.EngineOptions, domain.GameFilterMode) {
	o := domain.EngineOptions{}.Defaults()
	mode := domain.GameFilterDisabled
	for _, name := range []string{"game_filter", "youtube_ws"} {
		data, err := os.ReadFile(filepath.Join(path.String(), "utils", name+".enabled"))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
			switch key {
			case "mode":
				if name == "youtube_ws" {
					o.YoutubeWS = value
				} else {
					for _, known := range domain.AllGameFilterModeStrings() {
						if value == known {
							mode = domain.GameFilterMode(value)
						}
					}
				}
			case "tcp":
				o.TCP = value
			case "udp":
				o.UDP = value
			}
		}
	}
	if o.Validate() != nil {
		o = domain.EngineOptions{}.Defaults()
	}
	return o, mode
}

func (m *Manager) GetEngineOptions() domain.EngineOptions {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config.Engine.Defaults()
}

func (m *Manager) SetEngineOptions(o domain.EngineOptions) error {
	if err := o.Validate(); err != nil {
		return err
	}
	return m.UpdateConfig(func(c *domain.Config) { c.Engine = o })
}

func (m *Manager) prepareFiles(assetsPath domain.AssetsPath, workingDir string, engine domain.EngineOptions, mode string) error {
	// Файловые операции без блокировки
	if err := m.workspace.PrepareWorkingDirectory(assetsPath, workingDir); err != nil {
		return err
	}

	data, err := os.ReadFile(filepath.Join(m.GetHostsDir(), "ipset-download.txt"))
	if err == nil {
		if err = os.WriteFile(filepath.Join(workingDir, "lists", "ipset-all.txt.backup"), data, 0644); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	for target, name := range map[string]string{"ACTIVE_DISCORD_UDP.bin": engine.DiscordBlob, "ACTIVE_GAME_UDP.bin": engine.GameBlob} {
		if name == "" {
			continue
		}
		if filepath.Base(name) != name || !strings.EqualFold(filepath.Ext(name), ".bin") {
			return fmt.Errorf("некорректный файл: %s", name)
		}
		data, err := os.ReadFile(filepath.Join(assetsPath.String(), "bin", name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(workingDir, "bin", target), data, 0644); err != nil {
			return err
		}
	}
	if mode == "" {
		mode = domain.DefaultIpsetMode.String()
	}
	return ipset.NewFileManager(m.GetCustomIpsetPath()).UpdateMode(workingDir, mode)
}

// InstallPackage prepares a fresh working copy before switching the saved paths.
func (m *Manager) InstallPackage(path domain.AssetsPath) error {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	c := m.GetConfig()
	if c.Engine.YoutubeWS == "" {
		options, mode := packageOptions(path)
		c.Engine = options
		c.SetGameFilterMode(mode)
	}
	return m.install(c, path, nil)
}
