package process

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/IProxymate/GoZapret/internal/domain"
)

// Only replace a contiguous sequence. Never move an unknown BAT option
// across an action or change the scope of a payload/range condition.
func processingSpan(block []string) (int, int, error) {
	start, end := -1, -1
	for i, arg := range block {
		kind, _, _ := strings.Cut(arg, "=")
		if !domain.IsProcessing(strings.TrimPrefix(kind, "--")) {
			continue
		}
		if start < 0 {
			start = i
		} else if i != end {
			return 0, 0, fmt.Errorf("между действиями есть дополнительные параметры BAT")
		}
		end = i + 1
	}
	if start < 0 {
		return len(block), len(block), nil
	}
	return start, end, nil
}

func (t Template) Processing(name string) ([]domain.Directive, error) {
	block, ok := t.blocks[name]
	if !ok {
		return nil, fmt.Errorf("блок %q не найден в BAT", name)
	}
	start, end, err := processingSpan(block)
	if err != nil {
		return nil, err
	}
	var result []domain.Directive
	for _, arg := range block[start:end] {
		d, err := domain.ParseDirective(arg)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", arg, err)
		}
		result = append(result, d)
	}
	return result, nil
}

func replaceProcessing(block []string, ds []domain.Directive) ([]string, error) {
	if len(ds) == 0 {
		return block, nil
	}
	if err := domain.ValidateProcessing(ds); err != nil {
		return nil, err
	}
	start, end, err := processingSpan(block)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(block[:start])
	for _, d := range ds {
		out = append(out, d.Arg())
	}
	return append(out, block[end:]...), nil
}

// Local blob names belong to this BAT, including definitions absent from blobs.lua.
func (t Template) ProcessingBlobs(root string) []string {
	names, _ := AvailableBlobs(root)
	var out []string
	for key := range names {
		out = append(out, key)
	}
	for _, arg := range t.header {
		if s, ok := strings.CutPrefix(arg, "--blob="); ok {
			key, _, _ := strings.Cut(s, ":")
			out = append(out, key)
		}
		if strings.HasPrefix(arg, `--lua-init="zero256=`) {
			out = append(out, "zero256")
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (t Template) validateProcessingFiles(rules []domain.Rule, root string) error {
	var names []string
	for _, r := range rules {
		if r.Disabled {
			continue
		}
		for _, d := range r.Processing {
			if d.Value == "quic_upgrade" && d.Kind == "lua-desync" {
				if !slices.ContainsFunc(t.header, func(s string) bool {
					return strings.HasPrefix(s, "--lua-init=") && strings.Contains(s, "quic-upgrade.lua")
				}) {
					return fmt.Errorf("блок %s: исходный BAT не подключает quic-upgrade.lua", r.Source)
				}
				if _, err := os.Stat(filepath.Join(root, "lua", "quic-upgrade.lua")); err != nil {
					return err
				}
			}
			for _, p := range d.Params {
				if p.Key != "blob" {
					continue
				}
				if names == nil {
					names = t.ProcessingBlobs(root)
				}
				if !slices.Contains(names, p.Value) {
					return fmt.Errorf("блок %s: образец %q отсутствует в BAT и папке ресурсов", r.Source, p.Value)
				}
			}
		}
	}
	return nil
}
