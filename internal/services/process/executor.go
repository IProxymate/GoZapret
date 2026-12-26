package process

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"

	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/utils"
)

// ProcessExecutor отвечает за запуск и остановку процессов
type ProcessExecutor struct{}

// NewProcessExecutor создает новый исполнитель процессов
func NewProcessExecutor() *ProcessExecutor {
	return &ProcessExecutor{}
}

// StartResult содержит результат запуска процесса
type StartResult struct {
	Cmd    *exec.Cmd
	Stderr *bytes.Buffer
}

// Start запускает процесс winws
func (e *ProcessExecutor) Start(winwsPath string, args []string) (*StartResult, error) {
	slog.Debug("Запуск winws2.exe", "executable", winwsPath, "args", args)

	ctx := context.Background()
	cmd := utils.NewHiddenCommandContext(ctx, winwsPath, args...)

	cmd.Dir = filepath.Dir(winwsPath)
	// Захватываем stderr для получения ошибок
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: %w", domain.ErrProcessStartFailed, err)
	}

	return &StartResult{
		Cmd:    cmd,
		Stderr: &stderr,
	}, nil
}

// Stop останавливает процесс
func (e *ProcessExecutor) Stop(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}

	return cmd.Process.Kill()
}
