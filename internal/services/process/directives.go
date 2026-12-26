package process

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/IProxymate/GoZapret/internal/domain"
)

var blobEntry = regexp.MustCompile(`(?m)^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*"([^"\r\n]+\.bin)"`)

// Читаем имена из локального каталога Flowseal без исполнения кода Lua.
func AvailableBlobs(root string) (map[string]string, error) {
	data, err := os.ReadFile(filepath.Join(root, "lua", "blobs.lua"))
	if err != nil {
		return nil, err
	}
	// Эти шаблоны встроены в winws2 и не требуют файлов .bin.
	names := map[string]string{
		"fake_default_http": "winws2.exe",
		"fake_default_tls":  "winws2.exe",
		"fake_default_quic": "winws2.exe",
	}
	for _, pair := range blobEntry.FindAllStringSubmatch(string(data), -1) {
		if filepath.Base(pair[2]) != pair[2] || !filepath.IsLocal(pair[2]) {
			continue
		}
		if info, e := os.Stat(filepath.Join(root, "bin", pair[2])); e == nil && info.Mode().IsRegular() && info.Size() > 0 {
			names[pair[1]] = pair[2]
		}
	}
	return names, nil
}

func (b *ArgsBuilder) prepareDirectives(c *domain.CustomStrategy, bin string, mode domain.GameFilterMode) ([]string, error) {
	root := filepath.Dir(bin)
	names, err := AvailableBlobs(root)
	if err != nil {
		return nil, err
	}
	for i, d := range c.Directives {
		switch d.Kind {
		case "hostlist", "hostlist-exclude", "ipset", "ipset-exclude":
			if info, e := os.Stat(filepath.Join(root, "lists", d.Value)); e != nil || !info.Mode().IsRegular() {
				return nil, fmt.Errorf("строка %d: отсутствует список %s", i+1, d.Value)
			}
		case "lua-desync":
			if d.Value == "quic_upgrade" {
				if info, e := os.Stat(filepath.Join(root, "lua", "quic-upgrade.lua")); e != nil || !info.Mode().IsRegular() || info.Size() == 0 {
					return nil, fmt.Errorf("строка %d: отсутствует модуль quic-upgrade.lua", i+1)
				}
			}
			for _, p := range d.Params {
				if p.Key == "blob" && names[p.Value] == "" {
					return nil, fmt.Errorf("строка %d: blob %q не найден в установленном комплекте", i+1, p.Value)
				}
			}
		}
	}
	return b.Build(c.Arguments(), bin, mode), nil
}
