package utils

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxZipEntries     = 10_000
	maxExtractedBytes = 512 << 20
)

// ExtractZip writes into a new private directory owned by the caller.
// The caller removes the entire directory if unpacking or validation fails.
func ExtractZip(archivePath, extractDir string) (string, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	if len(reader.File) == 0 || len(reader.File) > maxZipEntries {
		return "", fmt.Errorf("недопустимое количество файлов ZIP")
	}
	var rootDir string
	remaining := uint64(maxExtractedBytes)
	for i, file := range reader.File {
		name := strings.TrimSuffix(strings.ReplaceAll(file.Name, "\\", "/"), "/")
		if name == "." || !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) ||
			strings.Contains(name, ":") || (!file.FileInfo().IsDir() && !file.Mode().IsRegular()) {
			return "", fmt.Errorf("недопустимый путь ZIP: %s", name)
		}
		top, _, nested := strings.Cut(name, "/")
		if i == 0 && (nested || file.FileInfo().IsDir()) {
			rootDir = top
		}
		if top != rootDir {
			rootDir = ""
		}
		if file.UncompressedSize64 > remaining {
			return "", fmt.Errorf("превышен размер распакованного архива")
		}
		remaining -= file.UncompressedSize64
	}
	for _, file := range reader.File {
		target := filepath.Join(extractDir, strings.ReplaceAll(file.Name, "\\", "/"))
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return "", err
			}
			continue
		}
		if err := extractFile(file, target); err != nil {
			return "", err
		}
	}
	return filepath.Join(extractDir, rootDir), nil
}

func extractFile(file *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	src, err := file.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	n, err := io.Copy(dst, io.LimitReader(src, int64(file.UncompressedSize64)+1))
	if closeErr := dst.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if n != int64(file.UncompressedSize64) {
		return fmt.Errorf("неверный размер файла %s", file.Name)
	}
	return nil
}
