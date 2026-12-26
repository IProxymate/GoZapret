package app

import (
	"context"
	"github.com/IProxymate/GoZapret/internal/domain"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
)

type failedConfig struct{ ConfigService }

func (failedConfig) CanSyncAutostart() bool    { return false }
func (failedConfig) GetConfig() *domain.Config { return &domain.Config{AutoStart: true} }

type autostartProbe struct {
	writes int
	value  bool
}

func (*autostartProbe) IsAutoStartEnabled() (bool, error) { return false, nil }
func (p *autostartProbe) SetAutoStart(bool) error         { p.writes++; return nil }
func (p *autostartProbe) Set(v bool) error                { p.value = v; return nil }
func TestFailedConfigLeavesAutostartAlone(t *testing.T) {
	p := &autostartProbe{value: true}
	s := Services{Config: failedConfig{}, Autostart: p}
	s.SyncAutostart(p, slog.Default())
	if p.writes != 0 || p.value {
		t.Fatal("autostart must reflect Windows after config failure")
	}
}

type opProcess struct {
	ProcessManager
	running bool
	starts  int
}

func (p *opProcess) IsRunning() bool             { return p.running }
func (p *opProcess) IsWinwsProcessRunning() bool { return false }
func (p *opProcess) GetCurrentProcess() *domain.ProcessInfo {
	return &domain.ProcessInfo{Strategy: "previous"}
}
func (p *opProcess) StopProcess() error { p.running = false; return nil }
func (p *opProcess) StartStrategy(s *domain.Strategy, _ domain.AssetsPath, _ domain.GameFilterMode) error {
	p.running = true
	p.starts++
	return nil
}

type opConfig struct{ catalogConfig }

func (opConfig) GetGameFilterMode() string                     { return "disabled" }
func (opConfig) SetLastStrategyName(domain.StrategyName) error { return nil }

type opService struct{ catalogService }

func (opService) GetByName(n domain.StrategyName) (*domain.Strategy, error) {
	return &domain.Strategy{Name: n}, nil
}

func TestTestLifecycle(t *testing.T) {
	for _, action := range []string{"restore", "manual stop", "shutdown"} {
		t.Run(action, func(t *testing.T) {
			p := &opProcess{running: true}
			c := NewStrategyController(slog.Default(), opConfig{}, &opService{}, p, NewEventBus())
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if _, err := c.BeginTest(cancel, false); err == nil {
				t.Fatal("stopped without confirmation")
			}
			finish, err := c.BeginTest(cancel, true)
			if err != nil || p.running {
				t.Fatal(err)
			}
			if _, err := c.BeginTest(cancel, true); err == nil {
				t.Fatal("duplicate test")
			}
			if err = c.StartStrategy("other", "disabled"); err == nil {
				t.Fatal("allowed concurrent start")
			}
			switch action {
			case "manual stop":
				if err = c.StopStrategy(); err != nil {
					t.Fatal(err)
				}
			case "shutdown":
				c.Shutdown()
			}
			if action != "restore" && ctx.Err() == nil {
				t.Fatal("missing cancellation")
			}
			if err = finish(); err != nil {
				t.Fatal(err)
			}
			_ = finish()
			if p.running != (action == "restore") || p.starts > 1 {
				t.Fatal(p.running, p.starts)
			}
		})
	}
}
func TestConcurrentSubscriptions(t *testing.T) {
	b := NewEventBus()
	var count atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			off := b.Subscribe(EventStatusChanged, func(Event) { count.Add(1) })
			b.Publish(Event{Type: EventStatusChanged})
			off()
			off()
		}()
	}
	wg.Wait()
	n := count.Load()
	b.Publish(Event{Type: EventStatusChanged})
	if n < 32 || count.Load() != n {
		t.Fatal(n)
	}
}
