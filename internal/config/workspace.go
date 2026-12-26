package config

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/IProxymate/GoZapret/internal/domain"
)

// WorkspaceManager управляет рабочей директорией и файлами
type WorkspaceManager struct {
	configDir string
}

// NewWorkspaceManager создаёт новый менеджер рабочего пространства
func NewWorkspaceManager(configDir string) *WorkspaceManager {
	return &WorkspaceManager{
		configDir: configDir,
	}
}

// GetHostsDir возвращает путь к директории hosts
func (w *WorkspaceManager) GetHostsDir() string {
	return filepath.Join(w.configDir, domain.HostsDirName)
}

// GetExtraListPath возвращает путь к файлу list-general-user.txt
func (w *WorkspaceManager) GetExtraListPath() string {
	return filepath.Join(w.GetHostsDir(), domain.ListExtraFile)
}

// GetExcludeListPath возвращает путь к файлу list-exclude-user.txt
func (w *WorkspaceManager) GetExcludeListPath() string {
	return filepath.Join(w.GetHostsDir(), domain.ListExcludeFile)
}

// GetCustomIpsetPath возвращает путь к файлу ipset-include-user.txt
func (w *WorkspaceManager) GetCustomIpsetPath() string {
	return filepath.Join(w.GetHostsDir(), domain.IpsetIncludeUserFile)
}

// EnsureHostsDirectory создает директорию hosts и файлы списков доменов
func (w *WorkspaceManager) EnsureHostsDirectory() error {
	hostsDir := w.GetHostsDir()

	// Создаем директорию hosts
	if err := os.MkdirAll(hostsDir, 0755); err != nil {
		return fmt.Errorf("ошибка создания директории hosts: %w", err)
	}

	// Миграция: переименовываем старые файлы в новые
	migrations := [][2]string{
		{domain.LegacyListExtraFile, domain.ListExtraFile},
		{domain.LegacyListExcludeFile, domain.ListExcludeFile},
		// ipset-exclude-user.txt переименован в ipset-include-user.txt (по факту это
		// include-список). Более новое имя мигрируем первым, чтобы при наличии обоих
		// файлов сохранилось актуальное содержимое.
		{domain.LegacyIpsetExcludeUserFile, domain.IpsetIncludeUserFile},
		{domain.LegacyIpsetCustomFile, domain.IpsetIncludeUserFile},
	}

	for _, m := range migrations {
		oldPath := filepath.Join(hostsDir, m[0])
		newPath := filepath.Join(hostsDir, m[1])
		if _, err := os.Stat(oldPath); err == nil {
			// Старый файл существует
			if _, err := os.Stat(newPath); os.IsNotExist(err) {
				// Новый файл НЕ существует — переименовываем
				if err := os.Rename(oldPath, newPath); err != nil {
					slog.Warn("Ошибка миграции файла", "old", oldPath, "new", newPath, "error", err)
				} else {
					slog.Info("Файл мигрирован", "old", m[0], "new", m[1])
				}
			}
		}
	}

	// Создаем пустые файлы, если они не существуют
	filesToCreate := []string{
		domain.ListExtraFile,
		domain.ListExcludeFile,
		domain.IpsetIncludeUserFile,
	}

	for _, filename := range filesToCreate {
		filePath := filepath.Join(hostsDir, filename)
		if _, err := os.Stat(filePath); os.IsNotExist(err) {
			if err := os.WriteFile(filePath, []byte(""), 0644); err != nil {
				return fmt.Errorf("ошибка создания файла %s: %w", filename, err)
			}
			slog.Debug("Создан файл", "path", filePath)
		}
	}

	return nil
}

// EnsureWorkingDir создаёт и возвращает путь к рабочей директории
func (w *WorkspaceManager) EnsureWorkingDir(currentWorkingDir string) string {
	if currentWorkingDir != "" {
		os.MkdirAll(currentWorkingDir, 0755)
		return currentWorkingDir
	}

	workingDir := filepath.Join(w.configDir, domain.WorkingDirName)
	os.MkdirAll(workingDir, 0755)
	return workingDir
}

// PrepareWorkingDirectory подготавливает рабочую директорию с файлами из ресурсов
func (w *WorkspaceManager) PrepareWorkingDirectory(assetsPath domain.AssetsPath, workingDir string) error {
	slog.Info("Подготовка рабочей директории", "assetsPath", assetsPath, "workingDir", workingDir)

	if assetsPath == "" {
		return fmt.Errorf("путь к ресурсам не задан")
	}

	if err := assetsPath.Validate(); err != nil {
		return fmt.Errorf("невалидный путь к ресурсам: %w", err)
	}

	workPath, err := filepath.Abs(workingDir)
	if err != nil {
		return err
	}
	for _, pair := range [][2]string{{assetsPath.String(), workPath}, {workPath, assetsPath.String()}} {
		rel, err := filepath.Rel(pair[0], pair[1])
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("каталог ресурсов и рабочий каталог должны быть раздельными")
		}
	}
	for _, name := range []string{domain.BinDirName, domain.ListsDirName, "lua"} {
		source := filepath.Join(assetsPath.String(), name)
		target := filepath.Join(workingDir, name)
		err := filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(source, path)
			if err != nil {
				return err
			}
			dst := filepath.Join(target, rel)
			if entry.IsDir() {
				return os.MkdirAll(dst, 0755)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(dst, data, 0644)
		})
		if err != nil {
			return fmt.Errorf("копирование %s: %w", name, err)
		}
	}
	for _, name := range []string{"list-general-user.txt", "list-exclude-user.txt", "ipset-exclude-user.txt"} {
		file, err := os.OpenFile(filepath.Join(workingDir, domain.ListsDirName, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		if err = file.Close(); err != nil {
			return err
		}
	}
	return nil
}
