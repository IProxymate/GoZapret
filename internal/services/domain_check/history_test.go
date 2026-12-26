package domain_check

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sample(name string, score int) StrategyTestResult {
	return StrategyTestResult{StrategyName: name, Score: score, StandardResult: &MultiCheckResult{
		TotalOK: score, Targets: []TargetResult{{Name: "site", Tests: []TestResult{{Type: TestHTTP, Status: "OK", Success: true}}}},
	}}
}

func TestConfirmNextWhenLeaderDrops(t *testing.T) {
	r := AllStrategiesTestResult{Control: sample("base", 50), Baseline: 50}
	calls := []int{0, 0, 0}
	r.run(context.Background(), 3, func(i int, repeat bool) StrategyTestResult {
		calls[i]++
		scores := []int{95, 90, 70}
		if repeat {
			scores = []int{60, 89, 70}
		}
		return sample([]string{"A", "B", "C"}[i], scores[i])
	})
	if r.BestStrategy != "B" || r.BestScore != 89 || calls[0] != 2 || calls[1] != 2 || calls[2] != 1 {
		t.Fatalf("calls=%v result=%+v", calls, r)
	}
	row := r.Report("demo").Rows[0]
	if row.First.Score != 90 || row.Repeat == nil || row.Repeat.Score != 89 {
		t.Fatalf("original measurement lost: %+v", row)
	}
}

func TestAbortDuringConfirmation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := AllStrategiesTestResult{Control: sample("base", 1), Baseline: 1}
	r.run(ctx, 2, func(i int, repeat bool) StrategyTestResult {
		if repeat && i == 1 {
			cancel()
		}
		return sample([]string{"A", "B"}[i], 2)
	})
	if len(r.Results) != 2 || r.Results[1].Repeat == nil || r.Incomplete == "" || r.BestStrategy != "" || len(r.Tied) > 0 {
		t.Fatalf("partial run lost or ranked: %+v", r)
	}
}

func TestNoRecommendationOnLossOfNetwork(t *testing.T) {
	r := AllStrategiesTestResult{Control: sample("base", 1), Baseline: 1}
	r.run(context.Background(), 2, func(i int, repeat bool) StrategyTestResult {
		if i == 0 {
			return sample("A", 2)
		}
		offline := sample("B", 0)
		offline.StandardResult.Targets[0].Tests[0] = TestResult{Status: "ERROR", Reason: "Ошибка DNS"}
		return offline
	})
	if r.Incomplete == "" || r.BestStrategy != "" || len(r.Results) != 2 {
		t.Fatalf("expected partial result: %+v", r)
	}
}

func TestFailedStrategyDoesNotStopOnlineRun(t *testing.T) {
	r := AllStrategiesTestResult{Control: sample("base", 1), Baseline: 1}
	r.runWithControl(context.Background(), 2, func(i int, repeat bool) StrategyTestResult {
		if i == 1 {
			return sample("B", 2)
		}
		offline := sample("A", 0)
		offline.StandardResult.Targets[0].Tests[0] = TestResult{Status: "ERROR", Reason: "Ошибка DNS"}
		return offline
	}, func() bool { return true })
	if r.Incomplete != "" || r.BestStrategy != "B" {
		t.Fatal(r.Incomplete, r.BestStrategy)
	}
}

func TestReportSamples(t *testing.T) {
	a := Attempt{Checks: []Observation{
		{Target: "A", Protocol: "TLS", Status: "OK", Connect: .010, FirstByte: .090},
		{Target: "B", Protocol: "HTTP", Status: "OK", Connect: .020, FirstByte: .030},
		{Status: "UNSUP"}, {Status: "CANCELLED"}, {Status: "TIMEOUT", Connect: .400},
	}}
	if ok, n := a.Counts(); ok != 2 || n != 3 {
		t.Fatalf("counts %d/%d", ok, n)
	}
	if m, n := a.Median(false); m != 15 || n != 2 {
		t.Fatalf("connect %v/%d", m, n)
	}
	if m, n := a.Median(true); m != 60 || n != 2 {
		t.Fatalf("first byte %v/%d", m, n)
	}
	row := StrategyRow{First: a}
	if _, n := row.Stability(); n != 0 {
		t.Fatal("single sample reported stable")
	}
	row.Repeat = &Attempt{Checks: []Observation{
		{Target: "A", Protocol: "TLS", Status: "TIMEOUT"},
		{Target: "B", Protocol: "HTTP", Status: "OK"},
		{Status: "ERROR"}, {Status: "ERROR"},
	}}
	if same, n := row.Stability(); same != 1 || n != 2 {
		t.Fatalf("stability %d/%d", same, n)
	}
}

func TestReportsExcludeCredentials(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "[история]")
	q := "https://video.invalid/file?secret=test"
	trial := sample("A", 1)
	trial.StandardResult.Targets[0].URL = q
	trial.StandardResult.Targets[0].Tests[0].Error = errors.New(q)
	r := AllStrategiesTestResult{Mode: TestModeStandard, StartedAt: time.Now(), TargetKey: targetKey([]Target{{URL: q}}), Control: trial, Results: []StrategyTestResult{trial}}
	first := r.Report("1")
	data, err := json.Marshal(first)
	if err != nil || strings.Contains(string(data), "secret") {
		t.Fatalf("unsafe history %v", err)
	}
	if err := SaveReport(dir, first); err != nil {
		t.Fatal(err)
	}
	r.StartedAt = r.StartedAt.Add(time.Minute)
	r.Incomplete = "Отменено"
	if err := SaveReport(dir, r.Report("2")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "strategy-broken.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadReports(dir)
	if err != nil || len(got) != 2 || got[0].Incomplete == "" || got[1].Version != "1" {
		t.Fatalf("%v %v", got, err)
	}
	if !first.Comparable(first) {
		t.Fatal("identical runs should compare")
	}
	if first.Comparable(got[0]) {
		t.Fatal("cancelled result compared")
	}
	other := first
	other.Mode = TestModeDPI
	if first.Comparable(other) {
		t.Fatal("different protocols compared")
	}
	other = first
	other.TargetKey = targetKey([]Target{{URL: "https://other.invalid"}})
	if first.Comparable(other) {
		t.Fatal("different targets compared")
	}
}

func TestCancelWhileCheckingControl(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() }))
	defer server.Close()
	tester := NewStrategyTester(nil, nil, "", "", "")
	done := make(chan *AllStrategiesTestResult, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go func() {
		done <- tester.TestAllStrategies(ctx, nil, TestModeStandard, []Target{{URL: server.URL, Video: true}})
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("control did not start")
	}
	if duplicate := tester.TestAllStrategies(ctx, nil, TestModeStandard, nil); duplicate.Incomplete == "" {
		t.Fatal("concurrent test allowed")
	}
	tester.Cancel()
	select {
	case result := <-done:
		if result.Incomplete == "" || result.BestStrategy != "" {
			t.Fatalf("cancelled result: %+v", result)
		}
		if _, total := result.Report("").Control.Counts(); total != 0 {
			t.Fatal("cancelled request counted as failure")
		}
	case <-ctx.Done():
		t.Fatal("cancellation stuck")
	}
}

func TestClassifyNetworkFailure(t *testing.T) {
	for _, c := range []struct {
		err            error
		status, reason string
	}{
		{context.Canceled, "CANCELLED", "Отменено"},
		{context.DeadlineExceeded, "TIMEOUT", "Таймаут"},
		{&net.DNSError{Err: "not found"}, "ERROR", "Ошибка DNS"},
	} {
		if status, reason := networkFailure(c.err); status != c.status || reason != c.reason {
			t.Errorf("%v: %s %s", c.err, status, reason)
		}
	}
}
