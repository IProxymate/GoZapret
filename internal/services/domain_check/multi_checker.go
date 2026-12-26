package domain_check

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/IProxymate/GoZapret/internal/config"
	"github.com/IProxymate/GoZapret/internal/utils"
)

// TestType тип теста
type TestType string

const (
	TestHTTP  TestType = "HTTP"
	TestTLS12 TestType = "TLS1.2"
	TestTLS13 TestType = "TLS1.3"
	TestPing  TestType = "Ping"
)

// TestResult результат одного теста
type TestResult struct {
	Type                   TestType
	Success                bool
	HTTPCode               int
	ResponseTime           float64
	ConnectTime, FirstByte float64
	Reason                 string
	Error                  error
	Status                 string // OK, ERROR, UNSUP, TIMEOUT
}

// TargetResult результат проверки одной цели
type TargetResult struct {
	Name       string
	URL        string
	PingTarget string
	Tests      []TestResult
	PingResult string
	IsURL      bool
}

// MultiCheckResult результат множественной проверки
type MultiCheckResult struct {
	Targets    []TargetResult
	TotalOK    int
	TotalError int
	TotalUnsup int
	PingOK     int
	PingFail   int
}

// Target цель для проверки
type Target struct {
	Video      bool
	Name       string
	URL        string // URL для HTTP проверки (пустой для ping-only)
	PingTarget string // IP/домен для ping
}

// DPITestResult результат DPI теста
type DPITestResult struct {
	TargetID               string
	Provider               string
	TestLabel              string
	Code                   string
	SizeBytes              int64
	SizeKB                 float64
	Status                 string // OK, FAIL, UNSUPPORTED, LIKELY_BLOCKED
	ExitCode               int
	ConnectTime, FirstByte float64
	Reason                 string
	Error                  error
}

// DPITargetResult результат проверки одной DPI цели
type DPITargetResult struct {
	TargetID string
	Provider string
	URL      string
	Tests    []DPITestResult
	Warned   bool // обнаружен паттерн 16-20KB freeze
}

// DPICheckResult результат DPI проверки
type DPICheckResult struct {
	Targets      []DPITargetResult
	TotalOK      int
	TotalFail    int
	TotalUnsup   int
	TotalBlocked int
	WarnDetected bool
	WarnMinKB    int
	WarnMaxKB    int
}

// StrategyTestResult результат тестирования одной стратегии
type StrategyTestResult struct {
	Confirmed      bool
	Repeat         *StrategyTestResult
	StrategyName   string
	StandardResult *MultiCheckResult
	DPIResult      *DPICheckResult
	Score          int // общий балл
	PingScore      int
	Error          error
	Duration       time.Duration
}

// MultiChecker расширенный чекер с множественными тестами
type MultiChecker struct {
	timeout       time.Duration
	maxParallel   int
	dpiTimeout    int
	dpiRangeBytes int
	dpiWarnMinKB  int
	dpiWarnMaxKB  int
}

// NewMultiChecker создает новый MultiChecker
func NewMultiChecker() *MultiChecker {
	return &MultiChecker{
		timeout:       10 * time.Second,
		maxParallel:   8,
		dpiTimeout:    5,
		dpiRangeBytes: 262144, // 256KB
		dpiWarnMinKB:  14,
		dpiWarnMaxKB:  22,
	}
}

// GetDefaultTargets возвращает список целей по умолчанию из конфигурации
func GetDefaultTargets() []Target {
	extCfg := config.GetExternalConfig()
	targets := make([]Target, 0, len(extCfg.CheckDomains)+len(extCfg.DNSServers))

	// Добавляем домены для проверки
	for _, d := range extCfg.CheckDomains {
		targets = append(targets, Target{
			Name:       d.Name,
			URL:        d.URL,
			PingTarget: d.Ping,
		})
	}

	// Добавляем DNS-серверы (только ping, без URL)
	for _, dns := range extCfg.DNSServers {
		targets = append(targets, Target{
			Name:       dns.Name,
			URL:        "",
			PingTarget: dns.IP,
		})
	}

	return targets
}

// GetDPITargets возвращает список DPI целей
func GetDPITargets() []config.DPISuiteTarget {
	return config.GetExternalConfig().GetDPISuiteTargets()
}

// CheckAll проверяет все цели параллельно
func (c *MultiChecker) CheckAll(targets []Target) *MultiCheckResult {
	return c.CheckAllContext(context.Background(), targets)
}

func (c *MultiChecker) CheckAllContext(ctx context.Context, targets []Target) *MultiCheckResult {
	result := &MultiCheckResult{
		Targets: make([]TargetResult, len(targets)),
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	sem := make(chan struct{}, c.maxParallel)
	for i, target := range targets {
		wg.Add(1)
		go func(idx int, t Target) {
			defer wg.Done()

			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			targetResult := c.checkTarget(ctx, t)

			mu.Lock()
			result.Targets[idx] = targetResult

			// Подсчитываем статистику
			for _, test := range targetResult.Tests {
				switch test.Status {
				case "OK":
					result.TotalOK++
				case "ERROR", "TIMEOUT":
					result.TotalError++
				case "UNSUP":
					result.TotalUnsup++
				}
			}

			if targetResult.PingResult != "" && targetResult.PingResult != "n/a" {
				if targetResult.PingResult == "Timeout" || strings.HasPrefix(targetResult.PingResult, "Error") {
					result.PingFail++
				} else {
					result.PingOK++
				}
			}
			mu.Unlock()
		}(i, target)
	}

	wg.Wait()
	return result
}

// CheckDPI выполняет DPI проверку (TCP 16-20 freeze detection)
func (c *MultiChecker) CheckDPI(targets []config.DPISuiteTarget) *DPICheckResult {
	return c.CheckDPIContext(context.Background(), targets)
}

func (c *MultiChecker) CheckDPIContext(ctx context.Context, targets []config.DPISuiteTarget) *DPICheckResult {
	result := &DPICheckResult{
		Targets:   make([]DPITargetResult, len(targets)),
		WarnMinKB: c.dpiWarnMinKB,
		WarnMaxKB: c.dpiWarnMaxKB,
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	// Семафор для ограничения параллельности
	sem := make(chan struct{}, c.maxParallel)

	for i, target := range targets {
		wg.Add(1)
		go func(idx int, t config.DPISuiteTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }() // release

			targetResult := c.checkDPITarget(ctx, t)

			mu.Lock()
			result.Targets[idx] = targetResult

			// Подсчитываем статистику
			for _, test := range targetResult.Tests {
				switch test.Status {
				case "OK":
					result.TotalOK++
				case "FAIL":
					result.TotalFail++
				case "UNSUPPORTED":
					result.TotalUnsup++
				case "LIKELY_BLOCKED":
					result.TotalBlocked++
					result.WarnDetected = true
				}
			}

			if targetResult.Warned {
				result.WarnDetected = true
			}
			mu.Unlock()
		}(i, target)
	}

	wg.Wait()
	return result
}

// checkDPITarget проверяет одну DPI цель
func (c *MultiChecker) checkDPITarget(ctx context.Context, target config.DPISuiteTarget) DPITargetResult {
	result := DPITargetResult{
		TargetID: target.ID,
		Provider: target.Provider,
		URL:      target.URL,
		Tests:    []DPITestResult{},
	}

	tests := []struct {
		Label string
		Args  []string
	}{
		{"HTTP", []string{"--http1.1"}},
		{"TLS1.2", []string{"--tlsv1.2", "--tls-max", "1.2"}},
		{"TLS1.3", []string{"--tlsv1.3", "--tls-max", "1.3"}},
	}

	rangeSpec := fmt.Sprintf("0-%d", c.dpiRangeBytes-1)

	var testMu sync.Mutex
	var wg sync.WaitGroup

	for _, tt := range tests {
		wg.Add(1)
		go func(testLabel string, args []string) {
			defer wg.Done()
			testResult := c.runDPICurlTest(ctx, target.URL, testLabel, args, rangeSpec)

			testMu.Lock()
			// Проверяем паттерн 16-20KB freeze
			if testResult.SizeKB >= float64(c.dpiWarnMinKB) && testResult.SizeKB <= float64(c.dpiWarnMaxKB) && testResult.ExitCode != 0 && testResult.Status == "FAIL" {
				testResult.Status = "LIKELY_BLOCKED"
				result.Warned = true
			}

			result.Tests = append(result.Tests, testResult)
			testMu.Unlock()
		}(tt.Label, tt.Args)
	}

	wg.Wait()

	// Сортируем тесты в правильном порядке
	sortedTests := make([]DPITestResult, 0, len(result.Tests))
	for _, label := range []string{"HTTP", "TLS1.2", "TLS1.3"} {
		for _, t := range result.Tests {
			if t.TestLabel == label {
				sortedTests = append(sortedTests, t)
				break
			}
		}
	}
	result.Tests = sortedTests

	return result
}

// runDPICurlTest выполняет DPI curl тест
func (c *MultiChecker) runDPICurlTest(ctx context.Context, url, testLabel string, extraArgs []string, rangeSpec string) DPITestResult {
	result := DPITestResult{
		TestLabel: testLabel,
		Status:    "FAIL",
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(c.dpiTimeout+5)*time.Second)
	defer cancel()

	args := []string{"--disable", "--noproxy", "*",
		"-L",
		"--range", rangeSpec,
		"-m", strconv.Itoa(c.dpiTimeout),
		"-w", "%{http_code} %{size_download} %{time_connect} %{time_starttransfer}",
		"-o", "nul",
		"-sS",
	}
	args = append(args, extraArgs...)
	args = append(args, "--", url)

	output, err := utils.OutputHiddenContext(ctx, "curl", args...)
	outputStr := strings.TrimSpace(string(output))

	parts := strings.Fields(outputStr)
	if len(parts) >= 2 {
		result.Code = parts[0]
		if size, err := strconv.ParseInt(parts[1], 10, 64); err == nil {
			result.SizeBytes = size
			result.SizeKB = float64(size) / 1024.0
		}
	}

	if len(parts) == 4 {
		result.ConnectTime, _ = strconv.ParseFloat(parts[2], 64)
		result.FirstByte, _ = strconv.ParseFloat(parts[3], 64)
	}
	if err != nil {
		status, reason, exit := curlFailure(ctx, err)
		result.Reason, result.ExitCode, result.Error = reason, exit, err
		if status == "CANCELLED" {
			result.Status = status
		}
		if status == "UNSUP" {
			result.Status = "UNSUPPORTED"
		}
		return result
	}
	result.Reason = "HTTP " + result.Code
	// Определяем успех
	if result.Code != "" && result.Code != "ERR" && result.Code != "NA" {
		code, _ := strconv.Atoi(result.Code)
		if code >= 200 && code < 400 {
			result.Status = "OK"
			result.Reason = ""
		}
	}

	return result
}

// checkTarget проверяет одну цель
func (c *MultiChecker) checkTarget(ctx context.Context, target Target) TargetResult {
	result := TargetResult{
		Name:       target.Name,
		URL:        target.URL,
		PingTarget: target.PingTarget,
		IsURL:      target.URL != "",
		Tests:      []TestResult{},
	}

	if target.Video {
		result.URL = ""
		result.Tests = []TestResult{c.videoFragment(ctx, target.URL)}
		return result
	}
	var wg sync.WaitGroup

	// HTTP тесты (если есть URL)
	if target.URL != "" {
		testTypes := []struct {
			Type TestType
			Args []string
		}{
			{TestHTTP, []string{"--http1.1"}},
			{TestTLS12, []string{"--tlsv1.2", "--tls-max", "1.2"}},
			{TestTLS13, []string{"--tlsv1.3", "--tls-max", "1.3"}},
		}

		var testMu sync.Mutex
		for _, tt := range testTypes {
			wg.Add(1)
			go func(testType TestType, args []string) {
				defer wg.Done()
				testResult := c.runCurlTest(ctx, target.URL, testType, args)
				testMu.Lock()
				result.Tests = append(result.Tests, testResult)
				testMu.Unlock()
			}(tt.Type, tt.Args)
		}
	}

	// Ping тест
	if target.PingTarget != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result.PingResult = c.runPingTest(ctx, target.PingTarget)
		}()
	} else {
		result.PingResult = "n/a"
	}

	wg.Wait()

	// Сортируем тесты в правильном порядке
	sortedTests := make([]TestResult, 0, len(result.Tests))
	for _, tt := range []TestType{TestHTTP, TestTLS12, TestTLS13} {
		for _, t := range result.Tests {
			if t.Type == tt {
				sortedTests = append(sortedTests, t)
				break
			}
		}
	}
	result.Tests = sortedTests

	return result
}

// runCurlTest выполняет curl тест
func (c *MultiChecker) runCurlTest(ctx context.Context, url string, testType TestType, extraArgs []string) TestResult {
	result := TestResult{
		Type:   testType,
		Status: "ERROR",
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	args := []string{"--disable", "--noproxy", "*",
		"-I",
		"-sS",
		"-m", "5",
		"-o", "nul",
		"-w", "%{http_code};%{time_total};%{time_connect};%{time_starttransfer}",
	}
	args = append(args, extraArgs...)
	args = append(args, "--", url)

	output, err := utils.OutputHiddenContext(ctx, "curl", args...)

	if err != nil {
		result.Status, result.Reason, _ = curlFailure(ctx, err)
		result.Error = fmt.Errorf("%s: %w", result.Reason, err)
		return result
	}
	parts := strings.Split(strings.TrimSpace(string(output)), ";")
	if len(parts) == 4 {
		result.ConnectTime, _ = strconv.ParseFloat(parts[2], 64)
		result.FirstByte, _ = strconv.ParseFloat(parts[3], 64)
		if code, err := strconv.Atoi(parts[0]); err == nil {
			result.HTTPCode = code
		}
		if respTime, err := strconv.ParseFloat(parts[1], 64); err == nil {
			result.ResponseTime = respTime
		}
	}

	// Определяем успех
	if result.HTTPCode >= 200 && result.HTTPCode < 400 {
		result.Success = true
		result.Status = "OK"
	} else if result.HTTPCode == 0 {
		result.Status = "ERROR"
		result.Reason = "Нет ответа"
		result.Error = errors.New(result.Reason)
	} else {
		result.Status = "ERROR"
		result.Reason = fmt.Sprintf("HTTP %d", result.HTTPCode)
		result.Error = errors.New(result.Reason)
	}

	return result
}

// runPingTest выполняет ping тест
func (c *MultiChecker) runPingTest(ctx context.Context, target string) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	output, err := utils.OutputHiddenContext(ctx, "ping", "-n", "3", "-w", "1000", target)
	if err != nil {
		if ctx.Err() == context.Canceled {
			return "n/a"
		}
		return "Timeout"
	}

	// Парсим среднее время из вывода ping
	outputStr := string(output)

	// Ищем строку со средним временем (Average = XXms или Среднее = XXмс)
	lines := strings.Split(outputStr, "\n")
	for _, line := range lines {
		lineLower := strings.ToLower(line)
		if strings.Contains(lineLower, "average") || strings.Contains(lineLower, "среднее") {
			// Ищем число перед "ms" или "мс"
			parts := strings.Fields(line)
			for _, part := range parts {
				part = strings.TrimSuffix(part, "ms")
				part = strings.TrimSuffix(part, "мс")
				part = strings.TrimSuffix(part, ",")
				if ms, err := strconv.Atoi(part); err == nil && ms > 0 {
					return fmt.Sprintf("%d ms", ms)
				}
			}
		}
	}

	// Альтернативный парсинг - ищем время в строках ответа
	for _, line := range lines {
		if strings.Contains(line, "time=") || strings.Contains(line, "время=") {
			// Извлекаем время
			for _, part := range strings.Fields(line) {
				if strings.HasPrefix(part, "time=") || strings.HasPrefix(part, "время=") {
					timeStr := strings.TrimPrefix(part, "time=")
					timeStr = strings.TrimPrefix(timeStr, "время=")
					timeStr = strings.TrimSuffix(timeStr, "ms")
					timeStr = strings.TrimSuffix(timeStr, "мс")
					if ms, err := strconv.Atoi(timeStr); err == nil {
						return fmt.Sprintf("%d ms", ms)
					}
				}
			}
		}
	}

	// Проверяем на потерю пакетов
	if strings.Contains(outputStr, "100%") || strings.Contains(outputStr, "Received = 0") {
		return "Timeout"
	}

	return "OK"
}

// CheckSingleDomain проверяет один домен (для обратной совместимости)
func (c *MultiChecker) CheckSingleDomain(domain string) *TargetResult {
	// Нормализуем домен
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.TrimSuffix(domain, "/")

	target := Target{
		Name:       domain,
		URL:        fmt.Sprintf("https://%s", domain),
		PingTarget: domain,
	}

	result := c.checkTarget(context.Background(), target)
	return &result
}

// CalculateScore вычисляет общий балл для результата проверки
func CalculateScore(result *MultiCheckResult) (score int, pingScore int) {
	if result == nil {
		return 0, 0
	}
	score = result.TotalOK
	pingScore = result.PingOK
	return
}

// CalculateDPIScore вычисляет общий балл для DPI результата
func CalculateDPIScore(result *DPICheckResult) int {
	if result == nil {
		return 0
	}
	// Штрафуем за blocked
	return result.TotalOK - result.TotalBlocked*2
}

func (c *MultiChecker) videoFragment(ctx context.Context, address string) TestResult {
	result := TestResult{Type: "Видео", Status: "ERROR"}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || (req.URL.Scheme != "https" && req.URL.Scheme != "http") || req.URL.Hostname() == "" {
		result.Reason = "Некорректная ссылка"
		result.Error = errors.New(result.Reason)
		return result
	}
	req.Header.Set("Range", "bytes=0-16383")
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport}
	start := time.Now()
	var connected, firstByte atomic.Int64
	trace := &httptrace.ClientTrace{
		ConnectDone: func(_, _ string, err error) {
			if err == nil {
				connected.Store(int64(time.Since(start)))
			}
		},
		GotFirstResponseByte: func() { firstByte.Store(int64(time.Since(start))) },
	}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	resp, err := client.Do(req)
	if err != nil {
		result.Error = err
		result.Status, result.Reason = networkFailure(err)
		return result
	}
	defer resp.Body.Close()
	result.ConnectTime = time.Duration(connected.Load()).Seconds()
	result.FirstByte = time.Duration(firstByte.Load()).Seconds()
	result.HTTPCode = resp.StatusCode
	if (resp.StatusCode != 200 && resp.StatusCode != 206) || !strings.HasPrefix(resp.Header.Get("Content-Type"), "video/") {
		result.Reason = fmt.Sprintf("HTTP %d, сервер не вернул видео", resp.StatusCode)
		result.Error = errors.New(result.Reason)
		return result
	}
	if _, err := io.CopyN(io.Discard, resp.Body, 16384); err != nil {
		result.Error = err
		result.Status, result.Reason = networkFailure(err)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			result.Reason = "Неполный видеофрагмент"
		}
		return result
	}
	result.ResponseTime = time.Since(start).Seconds()
	result.Success = true
	result.Status = "OK"
	return result
}

func curlFailure(ctx context.Context, err error) (string, string, int) {
	var exit *exec.ExitError
	code := -1
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	}
	if ctx.Err() == context.Canceled {
		return "CANCELLED", "Отменено", code
	}
	if ctx.Err() == context.DeadlineExceeded || code == 28 {
		return "TIMEOUT", "Таймаут", code
	}
	switch code {
	case 4:
		return "UNSUP", "Протокол недоступен", code
	case 5, 6:
		return "ERROR", "Ошибка DNS", code
	case 7:
		return "ERROR", "Ошибка подключения", code
	case 35:
		return "ERROR", "Ошибка TLS", code
	case 51, 58, 60, 77, 83, 90, 91:
		return "ERROR", "Ошибка сертификата", code
	default:
		return "ERROR", fmt.Sprintf("Ошибка curl (%d)", code), code
	}
}

func networkFailure(err error) (string, string) {
	var dns *net.DNSError
	var cert x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var mismatch x509.HostnameError
	var netErr net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "CANCELLED", "Отменено"
	case errors.As(err, &netErr) && netErr.Timeout():
		return "TIMEOUT", "Таймаут"
	case errors.As(err, &dns):
		return "ERROR", "Ошибка DNS"
	case errors.As(err, &cert) || errors.As(err, &invalid) || errors.As(err, &mismatch):
		return "ERROR", "Ошибка сертификата"
	default:
		return "ERROR", "Ошибка подключения"
	}
}
