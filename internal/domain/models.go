package domain

import (
	"os/exec"
	"time"
)

// Strategy представляет стратегию запуска
type Strategy struct {
	Custom      *CustomStrategy `json:"custom,omitempty"`
	Name        StrategyName    `json:"name"`
	Description string          `json:"description"`
	BatFile     BatFileName     `json:"bat_file"`
	Args        []string        `json:"args,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

// Validate проверяет корректность стратегии
func (s *Strategy) Validate() error {
	if err := s.Name.Validate(); err != nil {
		return err
	}

	if s.Custom != nil {
		return s.Custom.Validate()
	}
	if err := s.BatFile.Validate(); err != nil {
		return err
	}

	if s.Description == "" {
		return ErrInvalidStrategy
	}

	return nil
}

// Config представляет конфигурацию приложения
type Config struct {
	AssetsVersion    string        `json:"assets_version"`
	ConfigVersion    int           `json:"config_version"`
	Engine           EngineOptions `json:"engine"`
	LastStrategyName StrategyName  `json:"last_strategy_name"`
	AssetsPath       AssetsPath    `json:"assets_path"`
	LastAssetsPath   AssetsPath    `json:"last_assets_path,omitempty"` // Последний путь, для которого копировались файлы
	AutoStart        bool          `json:"auto_start"`
	GameFilterMode   string        `json:"game_filter_mode"`      // "disabled", "tcp", "udp", "all"
	GameFilter       bool          `json:"game_filter,omitempty"` // deprecated: для обратной совместимости при чтении старых конфигов
	IpsetMode        string        `json:"ipset_mode"`            // "any", "none", "loaded"
	Version          string        `json:"version"`
	UpdatedAt        time.Time     `json:"updated_at"`
	WorkingDir       string        `json:"working_dir,omitempty"`
}

// GetGameFilterMode возвращает текущий режим GameFilter с учётом миграции
func (c *Config) GetGameFilterMode() GameFilterMode {
	// Если новое поле заполнено, используем его
	if c.GameFilterMode != "" {
		return GameFilterMode(c.GameFilterMode)
	}
	// Миграция со старого bool поля
	return GameFilterModeFromBool(c.GameFilter)
}

// SetGameFilterMode устанавливает режим GameFilter
func (c *Config) SetGameFilterMode(mode GameFilterMode) {
	c.GameFilterMode = mode.String()
	c.GameFilter = false // поддержка обратной совместимости
}

// Validate проверяет корректность конфигурации
func (c *Config) Validate() error {
	if c.AssetsPath != "" {
		if err := c.AssetsPath.Validate(); err != nil {
			return err
		}
	}

	if c.LastStrategyName != "" {
		if err := c.LastStrategyName.Validate(); err != nil {
			return err
		}
	}

	return nil
}

// ProcessInfo представляет информацию о запущенном процессе
type ProcessInfo struct {
	PID       ProcessID     `json:"pid"`
	Strategy  StrategyName  `json:"strategy"`
	StartedAt time.Time     `json:"started_at"`
	Status    ProcessStatus `json:"status"`
	Command   *exec.Cmd     `json:"-"`
	LastError string        `json:"last_error,omitempty"` // Последняя ошибка процесса
}

// ProcessStatus представляет статус процесса
type ProcessStatus string

const (
	ProcessStatusStarting ProcessStatus = "starting"
	ProcessStatusRunning  ProcessStatus = "running"
	ProcessStatusStopping ProcessStatus = "stopping"
	ProcessStatusStopped  ProcessStatus = "stopped"
	ProcessStatusFailed   ProcessStatus = "failed"
)

// IsActive проверяет, активен ли процесс
func (s ProcessStatus) IsActive() bool {
	return s == ProcessStatusStarting || s == ProcessStatusRunning
}

// DiagnosticResult представляет результат диагностики
type DiagnosticResult struct {
	Name      string                 `json:"name"`
	Success   bool                   `json:"success"`
	Message   string                 `json:"message"`
	Details   map[string]interface{} `json:"details,omitempty"`
	Duration  time.Duration          `json:"duration"`
	Timestamp time.Time              `json:"timestamp"`
}
