package domain_check

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// RunReport deliberately omits request URLs (video URLs may contain credentials),
// raw curl errors, command lines and process output.
type RunReport struct {
	StartedAt                      time.Time
	Mode                           StrategyTestMode
	Version, TargetKey, Incomplete string
	Duration                       time.Duration
	Control                        Attempt
	Rows                           []StrategyRow
	Best                           string
	Tied                           []string
}

type StrategyRow struct {
	Name   string
	Score  int
	First  Attempt
	Repeat *Attempt
}

type Attempt struct {
	Score            int
	Duration         time.Duration
	Checks           []Observation
	Failed           bool
	PingOK, PingFail int
}

type Observation struct {
	Target, Protocol, Status, Reason string
	Connect, FirstByte               float64
}

func targetKey(targets any) string {
	data, _ := json.Marshal(targets)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func attempt(r StrategyTestResult) Attempt {
	a := Attempt{Score: r.Score, Duration: r.Duration, Failed: r.Error != nil}
	if z := r.StandardResult; z != nil {
		a.Score = z.TotalOK
		a.PingOK, a.PingFail = z.PingOK, z.PingFail
		for _, t := range z.Targets {
			for _, q := range t.Tests {
				a.Checks = append(a.Checks, Observation{t.Name, string(q.Type), q.Status, q.Reason, q.ConnectTime, q.FirstByte})
			}
		}
	}
	if z := r.DPIResult; z != nil {
		a.Score = CalculateDPIScore(z)
		for _, t := range z.Targets {
			for _, q := range t.Tests {
				a.Checks = append(a.Checks, Observation{t.TargetID, q.TestLabel, q.Status, q.Reason, q.ConnectTime, q.FirstByte})
			}
		}
	}
	return a
}

func (a Attempt) HasResponse() bool {
	if a.PingOK > 0 {
		return true
	}
	for _, q := range a.Checks {
		if q.Status == "OK" || q.Status == "LIKELY_BLOCKED" || strings.HasPrefix(q.Reason, "HTTP ") || q.Reason == "Ошибка сертификата" {
			return true
		}
	}
	return false
}

func (a Attempt) TransportFailure() bool {
	for _, q := range a.Checks {
		switch q.Reason {
		case "Ошибка DNS", "Ошибка подключения", "Таймаут":
			return true
		}
	}
	return false
}

func (a Attempt) Counts() (ok, total int) {
	for _, q := range a.Checks {
		if !q.measured() {
			continue
		}
		if q.Status == "OK" {
			ok++
		}
		total++
	}
	return
}

// Median returns the median of successful measurements in milliseconds and the sample size.
func (a Attempt) Median(firstByte bool) (float64, int) {
	var times []float64
	for _, q := range a.Checks {
		value := q.Connect
		if firstByte {
			value = q.FirstByte
		}
		if q.Status == "OK" && value > 0 {
			times = append(times, value*1000)
		}
	}
	n := len(times)
	if n == 0 {
		return 0, 0
	}
	sort.Float64s(times)
	return (times[(n-1)/2] + times[n/2]) / 2, n
}

// Stability measures agreement per target/protocol, including reproducible failures.
func (r StrategyRow) Stability() (same, total int) {
	if r.Repeat == nil || r.First.Failed || r.Repeat.Failed {
		return 0, 0
	}
	for i, q := range r.First.Checks {
		if i >= len(r.Repeat.Checks) {
			break
		}
		p := r.Repeat.Checks[i]
		if p.Target != q.Target || p.Protocol != q.Protocol || !q.measured() || !p.measured() {
			continue
		}
		if (q.Status == "OK") == (p.Status == "OK") {
			same++
		}
		total++
	}
	return
}

func (q Observation) measured() bool {
	switch q.Status {
	case "CANCELLED", "UNSUP", "UNSUPPORTED", "":
		return false
	}
	return true
}

func (r *AllStrategiesTestResult) Report(version string) RunReport {
	report := RunReport{StartedAt: r.StartedAt, Mode: r.Mode, Version: version, TargetKey: r.TargetKey, Incomplete: r.Incomplete, Duration: r.TotalTime, Control: attempt(r.Control), Best: r.BestStrategy, Tied: r.Tied}
	for _, s := range r.Results {
		row := StrategyRow{Name: s.StrategyName, Score: s.Score, First: attempt(s)}
		if s.Repeat != nil {
			repeat := attempt(*s.Repeat)
			row.Repeat = &repeat
		}
		report.Rows = append(report.Rows, row)
	}
	return report
}

func (r RunReport) Comparable(other RunReport) bool {
	return r.Incomplete == "" && other.Incomplete == "" && r.Mode == other.Mode && r.TargetKey != "" && r.TargetKey == other.TargetKey
}

// SaveReport creates an independent file for each run. Publish only complete JSON.
func SaveReport(dir string, report RunReport) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "strategy-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(report)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), strings.TrimSuffix(f.Name(), ".tmp")+".json")
}

func ReadReports(dir string) ([]RunReport, error) {
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var reports []RunReport
	for _, file := range files {
		if !file.Type().IsRegular() || !strings.HasPrefix(file.Name(), "strategy-") || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		var report RunReport
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &report); err != nil || report.StartedAt.IsZero() {
			continue
		}
		reports = append(reports, report)
	}
	sort.Slice(reports, func(i, j int) bool { return reports[i].StartedAt.After(reports[j].StartedAt) })
	return reports, nil
}
