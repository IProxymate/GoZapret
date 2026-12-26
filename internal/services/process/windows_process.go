package process

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"errors"
	"golang.org/x/sys/windows"
	"unsafe"
)

// STILL_ACTIVE константа Windows для активного процесса
const STILL_ACTIVE = 259

// WindowsProcessMonitor отвечает за мониторинг процессов Windows
type WindowsProcessMonitor struct{}

// NewWindowsProcessMonitor создает новый монитор процессов
func NewWindowsProcessMonitor() *WindowsProcessMonitor {
	return &WindowsProcessMonitor{}
}

// IsProcessRunning проверяет, запущен ли процесс по PID
func (m *WindowsProcessMonitor) IsProcessRunning(pid int) bool {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION, false, uint32(pid))
	if err != nil {
		slog.Debug("Не удалось открыть процесс", "pid", pid, "error", err)
		return false
	}
	defer windows.CloseHandle(handle)

	var exitCode uint32
	err = windows.GetExitCodeProcess(handle, &exitCode)
	if err != nil {
		slog.Debug("Не удалось получить статус выхода процесса", "pid", pid, "error", err)
		return false
	}

	// Если exitCode != STILL_ACTIVE, процесс завершен
	if exitCode != STILL_ACTIVE {
		slog.Debug("Процесс завершен", "pid", pid, "exitCode", exitCode)
		return false
	}

	slog.Debug("Процесс активен", "pid", pid)
	return true
}

// IsWinwsRunning проверяет, запущен ли процесс winws2.exe в системе
func (m *WindowsProcessMonitor) IsWinwsRunning() bool {
	pid, err := m.FindWinws()
	return pid != 0 || err != nil
}

// DetectWinws enumerates local processes without depending on tasklist language or encoding.
func (m *WindowsProcessMonitor) FindWinws() (uint32, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "winws2.exe") {
			return entry.ProcessID, nil
		}
	}
	if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return 0, nil
	}
	return 0, err
}

// ExternalInstance holds the exact process selected for interactive stopping.
type ExternalInstance struct {
	PID    uint32
	Path   string
	handle windows.Handle
}

func (m *WindowsProcessMonitor) OpenExternal() (*ExternalInstance, error) {
	pid, err := m.FindWinws()
	if err != nil {
		return nil, err
	}
	if pid == 0 {
		return nil, fmt.Errorf("внешний zapret2 уже остановлен")
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return nil, fmt.Errorf("открытие PID %d: %w", pid, err)
	}
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	if err = windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	path := windows.UTF16ToString(buf[:size])
	if !strings.EqualFold(filepath.Base(path), "winws2.exe") {
		windows.CloseHandle(h)
		return nil, fmt.Errorf("процесс изменился")
	}
	return &ExternalInstance{pid, path, h}, nil
}

func (p *ExternalInstance) Close() { windows.CloseHandle(p.handle) }
func (p *ExternalInstance) Stop() error {
	if err := windows.TerminateProcess(p.handle, 1); err != nil {
		return err
	}
	state, err := windows.WaitForSingleObject(p.handle, 5000)
	if err != nil {
		return err
	}
	if state != windows.WAIT_OBJECT_0 {
		return fmt.Errorf("PID %d ещё не завершился", p.PID)
	}
	return nil
}
