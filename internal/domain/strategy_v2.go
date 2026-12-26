package domain

import (
	"fmt"
	"slices"
	"strings"
)

// Вторая версия хранит упорядоченные аргументы без зависимости от BAT.
func (c CustomStrategy) validateDirectives() error {
	if c.Template != "" || len(c.Rules) != 0 {
		return fmt.Errorf("нельзя смешивать шаблон BAT с собственными аргументами")
	}
	if len(c.Directives) > 256 {
		return fmt.Errorf("слишком много аргументов (максимум 256)")
	}
	group := 1
	ports, action := false, false
	check := func() error {
		if c.Draft {
			return nil
		}
		if !ports {
			return fmt.Errorf("блок %d: добавьте фильтр портов TCP или UDP", group)
		}
		if !action {
			return fmt.Errorf("блок %d: выберите способ обработки пакетов в меню «Добавить действие»", group)
		}
		return nil
	}
	for i, d := range c.Directives {
		if err := d.Validate(); err != nil {
			return fmt.Errorf("строка %d: %w", i+1, err)
		}
		switch d.Kind {
		case "new":
			if err := check(); err != nil {
				return err
			}
			group++
			ports = false
			action = false
		case "filter-tcp", "filter-udp":
			ports = true
		case "lua-desync":
			action = true
		}
	}
	return check()
}

// Аргументы перехвата выводятся из всех блоков. Фильтры payload и range
// должны сохранять положение относительно действий Lua.
func (c CustomStrategy) Arguments() []string {
	var args []string
	for _, proto := range []string{"tcp", "udp"} {
		var ports []string
		seen := make(map[string]bool)
		for _, d := range c.Directives {
			if d.Kind == "filter-"+proto {
				for _, p := range strings.Split(d.Value, ",") {
					if !seen[p] {
						seen[p] = true
						ports = append(ports, p)
					}
				}
			}
		}
		if len(ports) > 0 {
			args = append(args, "--wf-"+proto+"-out="+strings.Join(ports, ","))
		}
	}
	files := []string{"blobs.lua", "zapret-lib.lua", "zapret-antidpi.lua"}
	if slices.ContainsFunc(c.Directives, func(d Directive) bool {
		return d.Kind == "lua-desync" && d.Value == "quic_upgrade"
	}) {
		files = append(files, "quic-upgrade.lua")
	}
	for _, file := range files {
		args = append(args, "--lua-init=@\"%LUA%"+file+"\"")
	}
	for _, d := range c.Directives {
		args = append(args, d.Arg())
	}
	return args
}
