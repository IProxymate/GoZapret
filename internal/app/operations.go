package app

import (
	"context"
	"fmt"
	"sync"
)

// All changes to the operation owner are serialized with process commands.
func (c *StrategyController) available() error {
	if c.closing {
		return fmt.Errorf("приложение завершает работу")
	}
	if c.operation != "" {
		return fmt.Errorf("выполняется операция «%s»", c.operation)
	}
	return nil
}
func (c *StrategyController) BeginOperation(name string) (func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.available(); err != nil {
		return nil, err
	}
	if name == "" {
		return nil, fmt.Errorf("не указана операция")
	}
	c.operation = name
	return sync.OnceFunc(func() { c.mu.Lock(); defer c.mu.Unlock(); c.operation = "" }), nil
}
func (c *StrategyController) StartDuringOperation(name, mode string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closing || c.operation == "" || c.cancelTest != nil {
		return fmt.Errorf("запуск недоступен")
	}
	return c.startLocked(name, mode)
}
func (c *StrategyController) StopDuringOperation() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closing || c.operation == "" || c.cancelTest != nil {
		return fmt.Errorf("остановка недоступна")
	}
	return c.stopLocked()
}
func (c *StrategyController) BeginTest(cancel context.CancelFunc, allowStop bool) (func() error, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.available(); err != nil {
		return nil, err
	}
	if cancel == nil {
		return nil, fmt.Errorf("не задана отмена проверки")
	}
	var prior, mode string
	if c.IsRunning() {
		if !allowStop {
			return nil, fmt.Errorf("остановите активную стратегию перед проверкой")
		}
		prior = c.GetCurrentStrategyName()
		if prior == "" {
			return nil, fmt.Errorf("не удалось определить запущенную стратегию")
		}
		mode = c.configService.GetGameFilterMode()
		if err := c.stopLocked(); err != nil {
			return nil, err
		}
	}
	c.operation = "проверка стратегий"
	c.cancelTest = cancel
	return sync.OnceValue(func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		restore := !c.closing && c.cancelTest != nil && prior != ""
		c.cancelTest = nil
		c.operation = ""
		if restore {
			return c.startLocked(prior, mode)
		}
		return nil
	}), nil
}
func (c *StrategyController) Shutdown() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closing = true
	if c.cancelTest != nil {
		c.cancelTest()
		c.cancelTest = nil
	}
}
