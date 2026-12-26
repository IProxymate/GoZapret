package process

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/IProxymate/GoZapret/internal/domain"
)

// BatchExport is a snapshot. Only list and binary data that differ from the
// pristine package are copied, after the caller has confirmed their names.
type BatchExport struct {
	Script string
	Folder string
	Files  []string
	data   [][]byte
}

func MakeBatch(args []string, root, hosts string, assets domain.AssetsPath) (BatchExport, error) {
	e := BatchExport{Folder: "gz-" + domain.NewStrategyID()[:12]}
	if !filepath.IsAbs(root) || !filepath.IsAbs(hosts) || len(args) == 0 {
		return e, fmt.Errorf("не настроена рабочая папка")
	}
	var cmd strings.Builder
	cmd.WriteString(`start "" ".\winws2.exe"`)
	copied := map[string]string{}
	for _, arg := range args {
		if !strings.HasPrefix(arg, "--") || strings.ContainsAny(arg, "\"\r\n\x00%") || strings.HasSuffix(arg, "\\") {
			return e, fmt.Errorf("неподдерживаемый аргумент BAT: %q", arg)
		}
		for _, base := range []string{root, hosts} {
			prefix := filepath.Clean(base) + string(filepath.Separator)
			idx := strings.Index(arg, prefix)
			if idx < 0 {
				continue
			}
			tail := arg[idx+len(prefix):]
			if !filepath.IsLocal(tail) || strings.Contains(tail, ":") {
				return e, fmt.Errorf("неподдерживаемый путь %q", tail)
			}
			src := filepath.Join(base, tail)
			if _, ok := copied[src]; !ok {
				local := "..\\" + tail
				data, err := os.ReadFile(src)
				if err != nil {
					return e, err
				}
				original, err := os.ReadFile(filepath.Join(assets.String(), tail))
				if base == hosts || err != nil || !bytes.Equal(data, original) {
					ext := strings.ToLower(filepath.Ext(src))
					if ext != ".bin" && ext != ".txt" {
						return e, fmt.Errorf("файл %s отличается от комплекта", tail)
					}
					name := fmt.Sprintf("%02d-%s", len(e.Files)+1, filepath.Base(src))
					e.Files = append(e.Files, name)
					e.data = append(e.data, data)
					local = "..\\" + e.Folder + "\\" + name
				}
				copied[src] = local
			}
			arg = arg[:idx] + copied[src]
			break
		}
		if strings.Contains(arg, ":\\") || strings.Contains(arg, "\\\\") {
			return e, fmt.Errorf("внешний путь в аргументе %q", arg)
		}
		cmd.WriteString(" \"" + arg + "\"")
	}
	if len(utf16.Encode([]rune(cmd.String()))) > 8190 {
		return e, fmt.Errorf("команда превышает ограничение длины BAT")
	}
	e.Script = "@echo off\r\nsetlocal DisableDelayedExpansion\r\nchcp 65001 >nul\r\npushd \"%~dp0bin\" || exit /b 1\r\nif not exist \"winws2.exe\" (popd & exit /b 1)\r\n" + cmd.String() + "\r\nset rc=%errorlevel%\r\npopd\r\nexit /b %rc%\r\n"
	return e, nil
}

func (e BatchExport) Save(dir string) (string, error) {
	path := filepath.Join(dir, e.Folder+".bat")
	folder := filepath.Join(dir, e.Folder)
	if len(e.Files) > 0 {
		if err := os.Mkdir(folder, 0700); err != nil {
			return "", err
		}
		for i, name := range e.Files {
			if err := os.WriteFile(filepath.Join(folder, name), e.data[i], 0600); err != nil {
				os.RemoveAll(folder)
				return "", err
			}
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		_, err = f.WriteString(e.Script)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(path)
		}
	}
	if err != nil && len(e.Files) > 0 {
		os.RemoveAll(folder)
	}
	return path, err
}
