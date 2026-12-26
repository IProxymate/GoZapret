package config

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/IProxymate/GoZapret/internal/domain"
)

const schemaVersion = 1

// writeMu serializes transactions (including staging and external operations).
// Readers only need mu to snapshot the last successfully published value.
type Manager struct {
	writeMu    sync.Mutex
	mu         sync.RWMutex
	configPath string
	config     *domain.Config
	workspace  *WorkspaceManager
	version    string
	loadErr    error
	recovered  bool
}

func NewManager(configPath, version string) *Manager {
	m := &Manager{configPath: configPath, workspace: NewWorkspaceManager(filepath.Dir(configPath)), version: version}
	m.config = m.defaultConfig()
	return m
}

func (m *Manager) Load() error {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	m.recovered = false
	m.loadErr = m.load()
	return m.loadErr
}

func (m *Manager) CanSyncAutostart() bool {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	return m.loadErr == nil && !m.recovered
}

func (m *Manager) load() error {
	data, err := os.ReadFile(m.configPath)
	if os.IsNotExist(err) {
		m.publish(*m.defaultConfig())
		return nil
	}
	if err != nil {
		return err
	}
	var c *domain.Config
	if err = json.Unmarshal(data, &c); err != nil || c == nil {
		// Preserve corrupt data before allowing any future write.
		backup := m.configPath + ".broken-" + time.Now().Format("20060102-150405.000000000")
		if e := writeAtomic(backup, data); e != nil {
			return fmt.Errorf("не удалось сохранить повреждённую конфигурацию: %w", e)
		}
		slog.Warn("Повреждённая конфигурация сохранена, используются исходные настройки", "path", backup, "error", err)
		m.recovered = true
		m.publish(*m.defaultConfig())
		return nil
	}
	if c.ConfigVersion > schemaVersion || c.ConfigVersion < 0 {
		return fmt.Errorf("неподдерживаемая версия конфигурации %d", c.ConfigVersion)
	}
	c.ConfigVersion = schemaVersion
	c.Version = m.version
	c.SetGameFilterMode(c.GetGameFilterMode())
	if c.IpsetMode == "" {
		c.IpsetMode = domain.DefaultIpsetMode.String()
	}
	if c.AssetsPath != "" {
		if err := c.AssetsPath.Validate(); err != nil {
			slog.Warn("Требуется выбрать комплект zapret2", "error", err)
			c.AssetsPath, c.LastAssetsPath, c.AssetsVersion, c.WorkingDir = "", "", "", ""
		} else if c.Engine.YoutubeWS == "" {
			c.Engine, _ = packageOptions(c.AssetsPath)
		}
	}
	if err := validate(c); err != nil {
		return err
	}
	m.publish(*c)
	return nil
}

func (m *Manager) defaultConfig() *domain.Config {
	return &domain.Config{
		AutoStart: domain.DefaultAutoStart, GameFilterMode: domain.DefaultGameFilterMode.String(),
		IpsetMode: domain.DefaultIpsetMode.String(), Version: m.version, ConfigVersion: schemaVersion, UpdatedAt: time.Now(),
	}
}

func validate(c *domain.Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if !slices.Contains(domain.AllIpsetModeStrings(), c.IpsetMode) {
		return fmt.Errorf("неверный режим IPSet %q", c.IpsetMode)
	}
	if !slices.Contains(domain.AllGameFilterModeStrings(), c.GetGameFilterMode().String()) {
		return fmt.Errorf("неверный режим Game Filter %q", c.GameFilterMode)
	}
	return c.Engine.Defaults().Validate()
}

func (m *Manager) Save() error { return m.UpdateConfig(func(*domain.Config) {}) }

// writeAtomic stages on the same volume. Never truncate a previously valid file.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".gozapret-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (m *Manager) publish(c domain.Config) {
	m.mu.Lock()
	m.config = &c
	m.mu.Unlock()
}

func (m *Manager) commit(c domain.Config) error {
	if m.loadErr != nil {
		return fmt.Errorf("конфигурация не загружена: %w", m.loadErr)
	}
	c.UpdatedAt = time.Now()
	if err := validate(&c); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err = m.workspace.EnsureHostsDirectory(); err != nil {
		return err
	}
	if err = writeAtomic(m.configPath, data); err != nil {
		return err
	}
	m.publish(c)
	return nil
}

func (m *Manager) GetConfig() *domain.Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	snapshot := *m.config
	return &snapshot
}

func (m *Manager) UpdateConfig(updateFn func(*domain.Config)) error {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	candidate := m.GetConfig()
	updateFn(candidate)
	return m.commit(*candidate)
}
