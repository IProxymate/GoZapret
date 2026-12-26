package process

import (
	"fmt"
	"github.com/IProxymate/GoZapret/internal/domain"
	"os"
	"path/filepath"
	"strings"
)

type Template struct {
	header []string
	blocks map[string][]string
	Names  []string
}

// ReadTemplate retains unedited options from the installed package.
func (p *BatParser) ReadTemplate(file domain.BatFileName, assets domain.AssetsPath) (Template, error) {
	var t Template
	if file.Validate() != nil || !filepath.IsLocal(file.String()) || filepath.Base(file.String()) != file.String() {
		return t, domain.ErrBatFileNotFound
	}
	args, err := p.Parse(file, assets)
	if err != nil {
		return t, fmt.Errorf("шаблон %s: %w", file, err)
	}
	t.blocks = make(map[string][]string)
	first := -1
	for i, a := range args {
		if strings.HasPrefix(a, "--name=") || strings.HasPrefix(a, "--filter-") {
			first = i
			break
		}
	}
	if first < 0 {
		return t, fmt.Errorf("в %s нет поддерживаемых блоков правил", file)
	}
	t.header = args[:first]
	for i := first; i < len(args); {
		j := i
		name := ""
		for j < len(args) && args[j] != "--new" {
			if strings.HasPrefix(args[j], "--name=") {
				name = strings.Trim(strings.TrimPrefix(args[j], "--name="), "\"")
			}
			j++
		}
		if j == i {
			return t, fmt.Errorf("пустой блок в %s", file)
		}
		if name == "" {
			name = args[i]
		}
		key := name
		for n := 2; t.blocks[key] != nil; n++ {
			key = fmt.Sprintf("%s (%d)", name, n)
		}
		t.blocks[key] = args[i:j]
		t.Names = append(t.Names, key)
		i = j + 1
	}
	return t, nil
}

// BlockArguments restores quoted values for display. Keep the original lookup
// keys so JSON strategies saved with abbreviated block names still resolve.
func (t Template) BlockArguments(name string) []string {
	return NewArgsBuilder(nil).parseQuotedArgs(strings.Join(t.blocks[name], " "))
}

func (t Template) compile(c *domain.CustomStrategy) ([]string, error) {
	out := append([]string(nil), t.header...)
	first := true
	for _, r := range c.Rules {
		if r.Disabled {
			continue
		}
		block, ok := t.blocks[r.Source]
		if !ok {
			return nil, fmt.Errorf("в %s отсутствует правило %q", c.Template, r.Source)
		}
		block, err := replaceProcessing(block, r.Processing)
		if err != nil {
			return nil, fmt.Errorf("блок %s: %w", r.Source, err)
		}
		if !first {
			out = append(out, "--new")
		}
		first = false
		for _, a := range block {
			if (r.TCP != "" || r.UDP != "") && (strings.HasPrefix(a, "--filter-tcp=") || strings.HasPrefix(a, "--filter-udp=")) {
				continue
			}
			out = append(out, a)
		}
		if r.TCP != "" {
			out = append(out, "--filter-tcp="+r.TCP)
		}
		if r.UDP != "" {
			out = append(out, "--filter-udp="+r.UDP)
		}
		if r.Include != "" {
			out = append(out, "--hostlist=\"%LISTS%"+r.Include+"\"")
		}
		if r.Exclude != "" {
			out = append(out, "--hostlist-exclude=\"%LISTS%"+r.Exclude+"\"")
		}
	}
	return out, nil
}

func (b *ArgsBuilder) Prepare(s *domain.Strategy, p *BatParser, assets domain.AssetsPath, bin string, mode domain.GameFilterMode) ([]string, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	var raw []string
	var err error
	if c := s.Custom; c != nil {
		if c.Draft {
			return nil, fmt.Errorf("черновик не готов к запуску")
		}
		if c.Schema == 2 {
			return b.prepareDirectives(c, bin, mode)
		}
		tpl, e := p.ReadTemplate(c.Template, assets)
		if e != nil {
			return nil, e
		}
		raw, err = tpl.compile(c)
		if err != nil {
			return nil, err
		}
		if err := tpl.validateProcessingFiles(c.Rules, filepath.Dir(bin)); err != nil {
			return nil, err
		}
		for _, r := range c.Rules {
			if r.Disabled {
				continue
			}
			for _, f := range []string{r.Include, r.Exclude} {
				if f != "" {
					info, e := os.Stat(filepath.Join(filepath.Dir(bin), "lists", f))
					if e != nil || !info.Mode().IsRegular() {
						return nil, fmt.Errorf("правило %s: отсутствует список %s", r.Source, f)
					}
				}
			}
		}
	} else {
		raw, err = p.Parse(s.BatFile, assets)
	}
	if err != nil {
		return nil, err
	}
	args := b.Build(raw, bin, mode)
	if len(args) == 0 {
		return nil, domain.ErrBatFileParseFailed
	}
	return args, nil
}
