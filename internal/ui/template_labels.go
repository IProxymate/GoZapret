package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/IProxymate/GoZapret/internal/services/process"
)

func templateLabel(name string, args []string) (string, string) {
	var ports, conditions, actions []string
	for _, arg := range args {
		key, value, ok := strings.Cut(arg, "=")
		if !ok {
			continue
		}
		value = strings.Trim(value, "\"")
		switch key {
		case "--name":
			if value != "" {
				name = value
			}
		case "--filter-tcp", "--filter-udp":
			value = strings.NewReplacer("%GameFilterTCP%", "из Game Filter", "%GameFilterUDP%", "из Game Filter").Replace(value)
			ports = append(ports, strings.ToUpper(strings.TrimPrefix(key, "--filter-"))+" "+value)
		case "--filter-l7", "--payload":
			conditions = append(conditions, value)
		case "--hostlist", "--ipset", "--hostlist-exclude", "--ipset-exclude":
			file := filepath.Base(strings.TrimPrefix(value, "%LISTS%"))
			if strings.HasSuffix(key, "-exclude") {
				file = "кроме " + file
			}
			conditions = append(conditions, file)
		case "--lua-desync":
			action, _, _ := strings.Cut(value, ":")
			actions = append(actions, action)
		}
	}
	label := name
	if len(ports) > 0 {
		label += " · " + strings.Join(ports, " / ")
	}
	detail := []string{label}
	if len(conditions) > 0 {
		detail = append(detail, "Условия · "+strings.Join(conditions, ", "))
	}
	if len(actions) > 0 {
		detail = append(detail, "Обработка · "+strings.Join(actions, " → "))
	}
	return label, strings.Join(detail, "\n")
}

func templateOptions(t process.Template) []string {
	options := make([]string, len(t.Names))
	for i, name := range t.Names {
		label, _ := templateLabel(name, t.BlockArguments(name))
		if r := []rune(label); len(r) > 56 {
			label = string(r[:55]) + "…"
		}
		options[i] = fmt.Sprintf("%d. %s", i+1, label)
	}
	return options
}
