package process

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/IProxymate/GoZapret/internal/domain"
)

const (
	// startupFailureWindow — падение в этом окне после старта считаем неудачным
	// запуском: WinDivert отваливается в первые доли секунды.
	startupFailureWindow = 2 * time.Second
	// maxStartAttempts — число попыток запуска при транзиентной ошибке WinDivert.
	maxStartAttempts = 5
	// driverSettleDelay — пауза после исчезновения winws.exe из системы: ядро
	// освобождает WFP-объекты WinDivert уже после завершения процесса.
	driverSettleDelay = time.Second
)

// transientDriverErrorMarkers — признаки FWP_E_IN_USE (0x8032000A): WFP-объекты
// предыдущего экземпляра WinDivert ещё не освобождены ядром. Ошибка временная,
// запуск нужно просто повторить.
var transientDriverErrorMarkers = []string{
	"referenced by other objects",
	"ссылаются другие объекты",
}

// launchOutcome — результат завершения запущенного процесса winws
type launchOutcome struct {
	err    error
	stderr string
	// stopped — процесс завершён по нашему запросу или системой, это не ошибка
	stopped bool
}

// launch — один запущенный экземпляр winws и канал его завершения
type launch struct {
	result    *StartResult
	startedAt time.Time
	done      chan launchOutcome
}

// AdminChecker интерфейс для проверки прав администратора
type AdminChecker interface {
	IsAdmin() bool
}

// ErrorCallback функция обратного вызова при ошибке процесса
type ErrorCallback func(strategyName string, errorMsg string)

// Manager координирует работу с процессами
type Manager struct {
	exited         chan struct{}
	retry          chan struct{}
	mu             sync.Mutex
	currentProcess *domain.ProcessInfo
	executor       *ProcessExecutor
	monitor        *WindowsProcessMonitor
	batParser      *BatParser
	argsBuilder    *ArgsBuilder
	adminChecker   AdminChecker
	configManager  ConfigManager
	errorCallback  ErrorCallback
}

// NewManager создает новый менеджер процессов
func NewManager(
	executor *ProcessExecutor,
	monitor *WindowsProcessMonitor,
	batParser *BatParser,
	argsBuilder *ArgsBuilder,
	adminChecker AdminChecker,
	configManager ConfigManager,
) *Manager {
	return &Manager{
		executor:      executor,
		monitor:       monitor,
		batParser:     batParser,
		argsBuilder:   argsBuilder,
		adminChecker:  adminChecker,
		configManager: configManager,
	}
}

// StartStrategy запускает стратегию
func (m *Manager) StartStrategy(strategy *domain.Strategy, assetsPath domain.AssetsPath, gameFilterMode domain.GameFilterMode) error {
	slog.Info("Начало запуска стратегии", "strategy", strategy.Name, "gameFilterMode", gameFilterMode)

	if err := strategy.Validate(); err != nil {
		slog.Error("Ошибка валидации стратегии", "strategy", strategy.Name, "error", err)
		return err
	}

	if err := assetsPath.Validate(); err != nil {
		slog.Error("Ошибка валидации пути к ресурсам", "path", assetsPath, "error", err)
		return err
	}

	if !m.adminChecker.IsAdmin() {
		slog.Warn("Нет прав администратора для запуска стратегии")
		return domain.ErrAdminRightsRequired
	}

	if m.IsRunning() || m.monitor.IsWinwsRunning() {
		slog.Warn("Попытка запуска стратегии при уже запущенном процессе")
		return domain.ErrProcessAlreadyRunning
	}

	// Получаем рабочую директорию
	workDir := m.getWorkingBinDir()
	if workDir == "" {
		slog.Error("Рабочая директория не подготовлена")
		return fmt.Errorf("рабочая директория не подготовлена, необходимо сначала задать путь к ресурсам")
	}

	args, err := m.argsBuilder.Prepare(strategy, m.batParser, assetsPath, workDir, gameFilterMode)
	if err != nil {
		return err
	}

	// Запускаем процесс и возвращаем управление сразу — ждать здесь нельзя,
	// иначе кнопка «Запуск» подвисает. За тем, поднялся ли winws на самом деле,
	// следит superviseLaunch в фоне.
	winwsPath := filepath.Join(workDir, domain.WinwsExecutable)

	m.mu.Lock()
	if m.retry != nil || m.currentProcess != nil && m.currentProcess.Status.IsActive() {
		m.mu.Unlock()
		return domain.ErrProcessAlreadyRunning
	}
	current, err := m.spawnLocked(winwsPath, args, strategy.Name)
	m.mu.Unlock()
	if err != nil {
		return err
	}

	go m.superviseLaunch(current, winwsPath, args, strategy.Name)

	return nil
}

// spawn запускает winws и делает его текущим процессом менеджера
func (m *Manager) spawnLocked(winwsPath string, args []string, strategyName domain.StrategyName) (*launch, error) {
	result, err := m.executor.Start(winwsPath, args)
	if err != nil {
		slog.Error("Ошибка запуска процесса", "error", err)
		return nil, err
	}

	// Сохраняем информацию о процессе
	m.currentProcess = &domain.ProcessInfo{
		PID:       domain.ProcessID(result.Cmd.Process.Pid),
		Strategy:  strategyName,
		StartedAt: time.Now(),
		Status:    domain.ProcessStatusStarting,
		Command:   result.Cmd,
	}
	current := &launch{
		result:    result,
		startedAt: time.Now(),
		done:      make(chan launchOutcome, 1),
	}

	// Запускаем мониторинг процесса
	exited := make(chan struct{})
	m.exited = exited
	go func() { defer close(exited); m.monitorProcess(result, current.done) }()

	slog.Debug("Стратегия успешно запущена", "strategy", strategyName, "pid", result.Cmd.Process.Pid)
	return current, nil
}

// superviseLaunch ждёт завершения процесса и решает, что делать дальше:
// падение сразу после старта из-за занятого WinDivert гасим повторным запуском,
// обо всём остальном сообщаем пользователю.
func (m *Manager) superviseLaunch(current *launch, winwsPath string, args []string, strategyName domain.StrategyName) {
	for attempt := 1; ; attempt++ {
		outcome := <-current.done
		if outcome.stopped {
			return
		}

		transient := time.Since(current.startedAt) < startupFailureWindow &&
			isTransientDriverError(outcome.stderr)

		if transient && attempt < maxStartAttempts {
			delay := startRetryDelay(attempt)
			slog.Warn("WinDivert занят предыдущим экземпляром, повторный запуск",
				"strategy", strategyName, "attempt", attempt, "delay", delay)
			m.mu.Lock()
			if m.currentProcess == nil || m.currentProcess.Command != current.result.Cmd || m.retry == nil {
				m.mu.Unlock()
				return
			}
			cancel := m.retry
			m.mu.Unlock()
			select {
			case <-cancel:
				return
			case <-time.After(delay):
			}
			m.mu.Lock()
			if m.retry != cancel {
				m.mu.Unlock()
				return
			}
			m.retry = nil
			if m.monitor.IsWinwsRunning() {
				m.mu.Unlock()
				m.reportProcessError(strategyName, "Обнаружен другой процесс winws2.exe")
				return
			}
			next, err := m.spawnLocked(winwsPath, args, strategyName)
			m.mu.Unlock()
			if err != nil {
				m.reportProcessError(strategyName, err.Error())
				return
			}
			current = next
			continue
		}

		m.mu.Lock()
		if m.currentProcess == nil || m.currentProcess.Command != current.result.Cmd || m.currentProcess.Status == domain.ProcessStatusStopped {
			m.mu.Unlock()
			return
		}
		m.retry = nil
		m.mu.Unlock()
		message := strings.TrimSpace(outcome.stderr)
		if message == "" && outcome.err != nil {
			message = outcome.err.Error()
		}
		slog.Error("Процесс winws завершился с ошибкой",
			"strategy", strategyName, "attempts", attempt, "error", outcome.err, "stderr", outcome.stderr)
		m.reportProcessError(strategyName, message)
		return
	}
}

// reportProcessError уведомляет UI об ошибке процесса
func (m *Manager) reportProcessError(strategyName domain.StrategyName, message string) {
	m.mu.Lock()
	callback := m.errorCallback
	m.mu.Unlock()
	if callback != nil {
		callback(string(strategyName), message)
	}
}

// isTransientDriverError сообщает, упал ли winws из-за того, что WFP-объекты
// предыдущего экземпляра WinDivert ещё удерживаются ядром
func isTransientDriverError(stderr string) bool {
	text := strings.ToLower(stderr)
	if !strings.Contains(text, "windivert") {
		return false
	}

	for _, marker := range transientDriverErrorMarkers {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

// startRetryDelay возвращает паузу перед повторной попыткой запуска
func startRetryDelay(attempt int) time.Duration {
	return time.Duration(attempt) * 500 * time.Millisecond
}

// StopProcess останавливает текущий процесс
func (m *Manager) StopProcess() error {
	m.mu.Lock()
	if m.retry != nil {
		close(m.retry)
		m.retry = nil
		m.currentProcess.Status = domain.ProcessStatusStopped
		m.mu.Unlock()
		return nil
	}
	p := m.currentProcess
	if p == nil || p.Command == nil || !p.Status.IsActive() {
		m.mu.Unlock()
		return domain.ErrProcessNotRunning
	}
	p.Status = domain.ProcessStatusStopping
	exited := m.exited
	err := m.executor.Stop(p.Command)
	if err != nil {
		p.Status = domain.ProcessStatusRunning
	}
	m.mu.Unlock()
	if err != nil {
		return err
	}
	select {
	case <-exited:
		return nil
	case <-time.After(5 * time.Second):
		return fmt.Errorf("превышено время ожидания завершения winws2.exe")
	}
}

// IsRunning проверяет, запущен ли процесс
func (m *Manager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.retry != nil {
		return true
	}
	if m.currentProcess == nil {
		return false
	}

	slog.Debug("Проверка статуса процесса", "status", m.currentProcess.Status)

	if !m.currentProcess.Status.IsActive() {
		slog.Debug("Статус процесса не активен")
		return false
	}

	if m.currentProcess.Command != nil && m.currentProcess.Command.Process != nil {
		pid := m.currentProcess.Command.Process.Pid
		slog.Debug("Проверка процесса через OpenProcess", "pid", pid)

		if !m.monitor.IsProcessRunning(pid) {
			m.currentProcess.Status = domain.ProcessStatusStopped
			return false
		}

		// Убедимся, что статус running, если процесс действительно запущен
		if m.currentProcess.Status == domain.ProcessStatusStarting {
			m.currentProcess.Status = domain.ProcessStatusRunning
		}
	}

	isActive := m.currentProcess.Status.IsActive()
	slog.Debug("Результат проверки процесса", "active", isActive)
	return isActive
}

// GetCurrentProcess возвращает информацию о текущем процессе
func (m *Manager) GetCurrentProcess() *domain.ProcessInfo {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.currentProcess == nil {
		return nil
	}
	snapshot := *m.currentProcess
	if m.retry != nil {
		snapshot.Status = domain.ProcessStatusStarting
	}
	return &snapshot
}

// RestartStrategy перезапускает стратегию
func (m *Manager) RestartStrategy(strategy *domain.Strategy, assetsPath domain.AssetsPath, gameFilterMode domain.GameFilterMode) error {
	if m.IsRunning() {
		if err := m.StopProcess(); err != nil {
			return err
		}
		time.Sleep(driverSettleDelay)
	}
	if err := m.StartStrategy(strategy, assetsPath, gameFilterMode); err != nil {
		return fmt.Errorf("ошибка запуска стратегии: %w", err)
	}

	return nil
}

// IsWinwsProcessRunning проверяет, запущен ли процесс winws.exe в системе
func (m *Manager) IsWinwsProcessRunning() bool {
	return m.monitor.IsWinwsRunning()
}

// SetErrorCallback устанавливает callback для уведомления об ошибках процесса
func (m *Manager) SetErrorCallback(callback ErrorCallback) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.errorCallback = callback
}

// GetLastError возвращает последнюю ошибку процесса
func (m *Manager) GetLastError() string {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.currentProcess != nil {
		return m.currentProcess.LastError
	}
	return ""
}

// getWorkingBinDir возвращает путь к директории bin в рабочей директории
func (m *Manager) getWorkingBinDir() string {
	if m.configManager == nil {
		return ""
	}

	workingDir := m.configManager.GetWorkingDir()
	if workingDir == "" {
		return ""
	}

	return filepath.Join(workingDir, "bin")
}

// isSystemShutdownError проверяет, является ли ошибка результатом системного завершения
// (выход из системы, перезагрузка, спящий режим)
func (m *Manager) isSystemShutdownError(err error) bool {
	if err == nil {
		return false
	}

	errStr := err.Error()
	// 0x40010004 - STATUS_THREAD_IS_TERMINATING (системное завершение сессии)
	// 0xC000013A - STATUS_CONTROL_C_EXIT (Ctrl+C или SIGTERM)
	// exit status 1 при корректном завершении через taskkill
	systemExitCodes := []string{
		"exit status 0x40010004",
		"exit status 0xc000013a",
		"exit status 1073807364", // десятичное значение 0x40010004
	}

	for _, code := range systemExitCodes {
		if errStr == code {
			return true
		}
	}

	return false
}

// monitorProcess мониторит процесс в отдельной горутине и отдаёт результат
// завершения в done (буферизованный канал). Решение, показывать ли ошибку
// пользователю, принимает superviseLaunch.
func (m *Manager) monitorProcess(result *StartResult, done chan<- launchOutcome) {
	err := result.Cmd.Wait()
	stderrOutput := result.Stderr.String()

	m.mu.Lock()

	// Процесс мог быть уже замещён следующим запуском — тогда чужое состояние не трогаем
	proc := m.currentProcess
	if proc == nil || proc.Command != result.Cmd {
		m.mu.Unlock()
		slog.Debug("Завершился неактуальный процесс winws, состояние не меняем",
			"pid", result.Cmd.Process.Pid, "exit_code", err)
		done <- launchOutcome{err: err, stderr: stderrOutput, stopped: true}
		return
	}

	if err == nil {
		proc.Status = domain.ProcessStatusStopped
		m.mu.Unlock()
		done <- launchOutcome{stopped: true}
		return
	}

	// Если процесс был остановлен нами (StopProcess/RestartStrategy),
	// статус уже Stopping — это не ошибка
	if proc.Status == domain.ProcessStatusStopping {
		slog.Debug("Процесс winws завершён по запросу пользователя", "exit_code", err.Error())
		proc.Status = domain.ProcessStatusStopped
		m.mu.Unlock()
		done <- launchOutcome{err: err, stderr: stderrOutput, stopped: true}
		return
	}

	// Проверяем, является ли это системным завершением (не ошибкой)
	if m.isSystemShutdownError(err) {
		slog.Debug("Процесс winws завершён системой (выход из системы/перезагрузка/спящий режим)", "exit_code", err.Error())
		proc.Status = domain.ProcessStatusStopped
		m.mu.Unlock()
		done <- launchOutcome{err: err, stderr: stderrOutput, stopped: true}
		return
	}

	proc.Status = domain.ProcessStatusFailed
	if time.Since(proc.StartedAt) < startupFailureWindow && isTransientDriverError(stderrOutput) {
		m.retry = make(chan struct{})
	}
	if stderrOutput != "" {
		proc.LastError = stderrOutput
	} else {
		proc.LastError = err.Error()
	}
	m.mu.Unlock()

	done <- launchOutcome{err: err, stderr: stderrOutput}
}
