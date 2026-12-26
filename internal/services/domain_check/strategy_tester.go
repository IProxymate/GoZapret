package domain_check

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/process"
	"github.com/IProxymate/GoZapret/internal/utils"
)

// StrategyTestMode режим тестирования
type StrategyTestMode string

const (
	TestModeStandard StrategyTestMode = "standard"
	TestModeDPI      StrategyTestMode = "dpi"
)

// StrategyTestProgress прогресс тестирования
type StrategyTestProgress struct {
	CurrentStrategy string
	CurrentIndex    int
	TotalStrategies int
	Confirming      bool
	Phase           string // "starting", "testing", "stopping"
}

// AllStrategiesTestResult результат тестирования всех стратегий
type AllStrategiesTestResult struct {
	StartedAt    time.Time
	Mode         StrategyTestMode
	Incomplete   string
	Control      StrategyTestResult
	TargetKey    string
	Results      []StrategyTestResult
	Baseline     int
	Tied         []string
	BestStrategy string
	BestScore    int
	TotalTime    time.Duration
}

// StrategyTester тестер стратегий
type StrategyTester struct {
	batParser      *process.BatParser
	argsBuilder    *process.ArgsBuilder
	multiChecker   *MultiChecker
	workingBinDir  string
	assetsPath     domain.AssetsPath
	gameFilterMode domain.GameFilterMode

	// Для отслеживания прогресса
	progressCallback func(StrategyTestProgress)
	cancelFunc       context.CancelFunc
	mu               sync.Mutex
}

// NewStrategyTester создает новый тестер стратегий
func NewStrategyTester(
	batParser *process.BatParser,
	argsBuilder *process.ArgsBuilder,
	workingBinDir string,
	assetsPath domain.AssetsPath,
	gameFilterMode domain.GameFilterMode,
) *StrategyTester {
	return &StrategyTester{
		batParser:      batParser,
		argsBuilder:    argsBuilder,
		multiChecker:   NewMultiChecker(),
		workingBinDir:  workingBinDir,
		assetsPath:     assetsPath,
		gameFilterMode: gameFilterMode,
	}
}

// SetProgressCallback устанавливает callback для отслеживания прогресса
func (t *StrategyTester) SetProgressCallback(callback func(StrategyTestProgress)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.progressCallback = callback
}

// Cancel отменяет текущее тестирование
func (t *StrategyTester) Cancel() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cancelFunc != nil {
		t.cancelFunc()
	}
}

// TestAllStrategies тестирует все стратегии последовательно
func (t *StrategyTester) TestAllStrategies(
	ctx context.Context,
	strategies []*domain.Strategy,
	mode StrategyTestMode,
	targets []Target,
) *AllStrategiesTestResult {
	startTime := time.Now()
	result := &AllStrategiesTestResult{StartedAt: startTime, Mode: mode}
	t.mu.Lock()
	if t.cancelFunc != nil {
		t.mu.Unlock()
		result.Incomplete = "Уже идёт тестирование"
		return result
	}
	ctx, cancel := context.WithCancel(ctx)
	t.cancelFunc = cancel
	t.mu.Unlock()
	defer func() {
		result.TotalTime = time.Since(startTime)
		cancel()
		t.mu.Lock()
		t.cancelFunc = nil
		t.mu.Unlock()
	}()

	if len(targets) == 0 {
		targets = GetDefaultTargets()
	}
	if mode == TestModeStandard {
		result.TargetKey = targetKey(targets)
		result.Control.StandardResult = t.multiChecker.CheckAllContext(ctx, targets)
		result.Control.Score, result.Control.PingScore = CalculateScore(result.Control.StandardResult)
	} else {
		dpiTargets := GetDPITargets()
		result.TargetKey = targetKey(dpiTargets)
		result.Control.DPIResult = t.multiChecker.CheckDPIContext(ctx, dpiTargets)
		result.Control.Score = CalculateDPIScore(result.Control.DPIResult)
	}
	result.Baseline = result.Control.Score
	result.Control.Duration = time.Since(startTime)
	result.runWithControl(ctx, len(strategies), func(i int, confirming bool) StrategyTestResult {
		return t.testSingleStrategy(ctx, strategies[i], mode, targets, i+1, len(strategies), confirming)
	}, func() bool {
		// The trial process has exited. Verify loss of connectivity independently.
		var control StrategyTestResult
		if mode == TestModeStandard {
			control.StandardResult = t.multiChecker.CheckAllContext(ctx, targets)
		} else {
			control.DPIResult = t.multiChecker.CheckDPIContext(ctx, GetDPITargets())
		}
		return attempt(control).HasResponse()
	})
	return result
}

// run confirms only candidates that can still tie or beat the best confirmed score.
// The number of additional measurements is bounded by the initial sample size.
func (r *AllStrategiesTestResult) run(ctx context.Context, count int, measure func(int, bool) StrategyTestResult) {
	r.runWithControl(ctx, count, measure, func() bool { return false })
}
func (r *AllStrategiesTestResult) runWithControl(ctx context.Context, count int, measure func(int, bool) StrategyTestResult, connected func() bool) {
	cancelled := func() bool {
		if ctx.Err() != nil {
			r.Incomplete = "Проверка отменена"
			return true
		}
		return false
	}
	if cancelled() {
		return
	}
	if count == 0 || len(attempt(r.Control).Checks) == 0 {
		r.Incomplete = "Нет доступных проверок"
		return
	}
	online := attempt(r.Control).HasResponse()
	noNetwork := func(sample StrategyTestResult) bool {
		if sample.Error != nil {
			return false
		}
		a := attempt(sample)
		if a.HasResponse() {
			online = true
			return false
		}
		if online && a.TransportFailure() {
			if connected() {
				return false
			}
			if cancelled() {
				return true
			}
			r.Incomplete = "Нет ответов от всех целей. Проверьте подключение"
			return true
		}
		return false
	}
	order := make([]int, 0, count)
	for i := 0; i < count; i++ {
		if cancelled() {
			return
		}
		trial := measure(i, false)
		r.Results = append(r.Results, trial)
		if cancelled() || noNetwork(trial) {
			return
		}
		if trial.Error == nil && trial.Score > r.Baseline {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return r.Results[order[i]].Score > r.Results[order[j]].Score })
	threshold := r.Baseline
	for _, i := range order {
		candidate := &r.Results[i]
		if cancelled() {
			return
		}
		if candidate.Score < threshold {
			break
		}
		repeat := measure(i, true)
		candidate.Repeat = &repeat
		if cancelled() || noNetwork(repeat) {
			return
		}
		if repeat.Error != nil {
			continue
		}
		candidate.Confirmed = true
		candidate.Score = min(candidate.Score, repeat.Score)
		threshold = max(threshold, candidate.Score)
	}
	if !online {
		r.Incomplete = "Нет ответа от целей для сравнения"
		return
	}
	if !cancelled() {
		rankStrategies(r)
	}
}

func rankStrategies(result *AllStrategiesTestResult) {
	result.Tied = nil
	result.BestStrategy = ""
	result.BestScore = 0
	if result.Incomplete != "" {
		return
	}
	sort.SliceStable(result.Results, func(i, j int) bool {
		a, b := result.Results[i], result.Results[j]
		if (a.Error == nil) != (b.Error == nil) {
			return a.Error == nil
		}
		if a.Confirmed != b.Confirmed {
			return a.Confirmed
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		return a.StrategyName < b.StrategyName
	})
	for _, r := range result.Results {
		if !r.Confirmed || r.Error != nil || r.Score <= result.Baseline {
			break
		}
		if len(result.Tied) == 0 {
			result.BestScore = r.Score
		}
		if r.Score != result.BestScore {
			break
		}
		result.Tied = append(result.Tied, r.StrategyName)
	}
	if len(result.Tied) == 1 {
		result.BestStrategy = result.Tied[0]
	}

}

// testSingleStrategy тестирует одну стратегию
func (t *StrategyTester) testSingleStrategy(
	ctx context.Context,
	strategy *domain.Strategy,
	mode StrategyTestMode,
	targets []Target,
	currentIndex int,
	totalStrategies int,
	confirming bool,
) StrategyTestResult {
	startTime := time.Now()
	result := StrategyTestResult{
		StrategyName: strategy.Name.String(),
	}

	progress := StrategyTestProgress{CurrentStrategy: result.StrategyName, CurrentIndex: currentIndex, TotalStrategies: totalStrategies, Confirming: confirming, Phase: "starting"}
	t.notifyProgress(progress)
	// Запускаем winws с этой стратегией
	var stderr bytes.Buffer
	cmd, err := t.startWinws(ctx, strategy, &stderr)
	if err != nil {
		result.Error = fmt.Errorf("ошибка запуска стратегии: %w", err)
		result.Duration = time.Since(startTime)
		return result
	}

	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done); cancel() }()
	defer func() { cancel(); _ = cmd.Process.Kill(); <-done }()
	checker := t.multiChecker
	select {
	case <-runCtx.Done():
		<-done
		result.Error = fmt.Errorf("ядро завершилось: %s (%v)", stderr.String(), runCtx.Err())
		result.Duration = time.Since(startTime)
		return result
	case <-time.After(time.Second):
	}
	// Уведомляем о фазе тестирования
	progress.Phase = "testing"
	t.notifyProgress(progress)

	// Выполняем тесты
	switch mode {
	case TestModeStandard:
		if len(targets) == 0 {
			targets = GetDefaultTargets()
		}
		result.StandardResult = checker.CheckAllContext(runCtx, targets)
		result.Score, result.PingScore = CalculateScore(result.StandardResult)
	case TestModeDPI:
		dpiTargets := GetDPITargets()
		result.DPIResult = checker.CheckDPIContext(runCtx, dpiTargets)
		result.Score = CalculateDPIScore(result.DPIResult)
	}

	// Уведомляем о фазе остановки
	progress.Phase = "stopping"
	t.notifyProgress(progress)

	// Останавливаем winws
	if runCtx.Err() != nil {
		<-done
		result.Error = fmt.Errorf("проверка прервана: %s (%v)", stderr.String(), runCtx.Err())
	}

	result.Duration = time.Since(startTime)
	return result
}

// startWinws запускает winws с указанной стратегией
func (t *StrategyTester) startWinws(ctx context.Context, strategy *domain.Strategy, stderr *bytes.Buffer) (*exec.Cmd, error) {
	if process.NewWindowsProcessMonitor().IsWinwsRunning() {
		return nil, fmt.Errorf("обнаружен другой процесс winws2.exe")
	}
	args, err := t.argsBuilder.Prepare(strategy, t.batParser, t.assetsPath, t.workingBinDir, t.gameFilterMode)
	if err != nil {
		return nil, err
	}

	// Запускаем процесс
	winwsPath := filepath.Join(t.workingBinDir, domain.WinwsExecutable)

	cmd := utils.NewHiddenCommandContext(ctx, winwsPath, args...)
	cmd.Dir = t.workingBinDir
	cmd.Stderr = stderr

	// Запускаем в фоне (не ждём завершения)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ошибка запуска winws: %w", err)
	}

	slog.Debug("Запущен winws для тестирования", "strategy", strategy.Name, "pid", cmd.Process.Pid)
	return cmd, nil
}

// notifyProgress уведомляет о прогрессе
func (t *StrategyTester) notifyProgress(progress StrategyTestProgress) {
	t.mu.Lock()
	callback := t.progressCallback
	t.mu.Unlock()

	if callback != nil {
		callback(progress)
	}
}
