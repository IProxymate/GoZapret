package process

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/IProxymate/GoZapret/internal/domain"
)

// BatParser отвечает за парсинг BAT-файлов
type BatParser struct{}

// NewBatParser создает новый парсер BAT-файлов
func NewBatParser() *BatParser {
	return &BatParser{}
}

// Parse парсит bat файл и извлекает аргументы
func (p *BatParser) Parse(batFile domain.BatFileName, assetsPath domain.AssetsPath) ([]string, error) {
	batPath := filepath.Join(assetsPath.String(), batFile.String())

	data, err := os.ReadFile(batPath)
	if err != nil {
		return nil, domain.ErrBatFileNotFound
	}

	args, err := p.extractWinwsArgs(string(data))
	if err != nil {
		return nil, domain.ErrBatFileParseFailed
	}

	return args, nil
}

// extractWinwsArgs извлекает аргументы winws из содержимого bat файла
func (p *BatParser) extractWinwsArgs(content string) ([]string, error) {
	lines := strings.Split(content, "\n")
	foundWinws := false
	var commandLines []string

	for _, line := range lines {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "::") || strings.HasPrefix(line, "@") || line == "" {
			continue
		}

		if !foundWinws {
			if !strings.HasPrefix(strings.ToLower(line), "start ") {
				continue
			}
			index := strings.Index(strings.ToLower(line), domain.WinwsExecutable)
			if index < 0 {
				continue
			}
			line = strings.TrimPrefix(line[index+len(domain.WinwsExecutable):], "\"")
			foundWinws = true
		}

		continued := strings.HasSuffix(line, "^")
		commandLines = append(commandLines, strings.TrimSpace(strings.TrimSuffix(line, "^")))
		if !continued {
			break
		}
	}

	if !foundWinws {
		return nil, fmt.Errorf("команда winws не найдена в bat файле")
	}

	fullCommand := strings.Join(commandLines, " ")
	fullCommand = strings.TrimSpace(fullCommand)
	fullCommand = p.unescapeBatSequences(fullCommand)

	return strings.Fields(fullCommand), nil
}

// unescapeBatSequences убирает escape-последовательности Windows BAT-файлов.
// Порядок замен важен: сначала все "^^" временно заменяются на placeholder,
// затем обрабатываются остальные escape-последовательности, после чего placeholder
// заменяется обратно на "^". Это позволяет корректно интерпретировать "^^" как один
// символ "^", не мешая обработке других экранированных символов.
func (p *BatParser) unescapeBatSequences(s string) string {
	const placeholder = "\x00"
	s = strings.ReplaceAll(s, "^^", placeholder)
	s = strings.ReplaceAll(s, "^!", "!")
	s = strings.ReplaceAll(s, "^&", "&")
	s = strings.ReplaceAll(s, "^|", "|")
	s = strings.ReplaceAll(s, "^<", "<")
	s = strings.ReplaceAll(s, "^>", ">")
	s = strings.ReplaceAll(s, placeholder, "^")
	return s
}
