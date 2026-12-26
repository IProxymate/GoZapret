package updates

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/IProxymate/GoZapret/internal/services/ipset"
)

const maxIpsetSize = 16 << 20

func validateIpset(data []byte) error {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	count := 0
	for line := 1; scanner.Scan(); line++ {
		entry, _, _ := strings.Cut(scanner.Text(), "#")
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if ip, err := netip.ParseAddr(entry); err != nil || ip.Zone() != "" {
			if _, err := netip.ParsePrefix(entry); err != nil {
				return fmt.Errorf("IPSet, строка %d: требуется IP-адрес или CIDR", line)
			}
		}
		count++
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("список IPSet не содержит адресов")
	}
	return nil
}

func (s *Service) DownloadIpset(ctx context.Context) ([]byte, error) {
	resp, err := s.githubClient.get(ctx, s.ipsetURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := readLimited(resp.Body, maxIpsetSize)
	if err != nil {
		return nil, err
	}
	return data, validateIpset(data)
}

// ApplyIpset stages the same merge used by configuration changes. Only the
// final active file determines whether a running process needs a restart.
func ApplyIpset(hostsDir, workingDir, customPath, mode string, data []byte) (bool, error) {
	if hostsDir == "" || workingDir == "" {
		return false, fmt.Errorf("сначала выберите комплект zapret2")
	}
	if err := validateIpset(data); err != nil {
		return false, err
	}
	tmp, err := os.MkdirTemp("", "ipset-*")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(tmp)
	if err := os.Mkdir(filepath.Join(tmp, "lists"), 0700); err != nil {
		return false, err
	}
	stage := filepath.Join(tmp, "lists", "ipset-all.txt")
	if err := os.WriteFile(stage+".backup", data, 0600); err != nil {
		return false, err
	}
	if err := ipset.NewFileManager(customPath).UpdateMode(tmp, mode); err != nil {
		return false, err
	}
	active, err := os.ReadFile(stage)
	if err != nil {
		return false, err
	}
	target := filepath.Join(workingDir, "lists", "ipset-all.txt")
	files := []replacement{
		{path: filepath.Join(hostsDir, "ipset-download.txt"), content: data},
		{path: target + ".backup", content: data},
		{path: target, content: active},
	}
	if err := replaceFiles(files, os.Rename); err != nil {
		return false, err
	}
	return files[len(files)-1].changed, nil
}

type replacement struct {
	path             string
	content          []byte
	staged, original string
	changed          bool
}

func stageFile(path string, content []byte) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(path), ".ipset-*")
	if err != nil {
		return "", err
	}
	if _, err = file.Write(content); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

// Prepare every file on its target filesystem before publishing any change.
// Leave the recovery copy available if Windows also refuses restoration.
func replaceFiles(files []replacement, rename func(string, string) error) error {
	defer func() {
		for _, f := range files {
			if f.staged != "" {
				os.Remove(f.staged)
			}
			if f.original != "" {
				os.Remove(f.original)
			}
		}
	}()
	for i := range files {
		f := &files[i]
		old, err := os.ReadFile(f.path)
		if err == nil {
			if bytes.Equal(old, f.content) {
				continue
			}
			f.original, err = stageFile(f.path, old)
			if err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		f.staged, err = stageFile(f.path, f.content)
		if err != nil {
			return err
		}
		f.changed = true
	}
	for i, f := range files {
		if !f.changed {
			continue
		}
		if err := rename(f.staged, f.path); err != nil {
			for j := i - 1; j >= 0; j-- {
				previous := &files[j]
				if !previous.changed {
					continue
				}
				if previous.original == "" {
					err = errors.Join(err, os.Remove(previous.path))
					continue
				}
				if restoreErr := os.Rename(previous.original, previous.path); restoreErr != nil {
					err = errors.Join(err, fmt.Errorf("копия сохранена в %s: %w", previous.original, restoreErr))
					previous.original = ""
				}
			}
			return err
		}
	}
	return nil
}
