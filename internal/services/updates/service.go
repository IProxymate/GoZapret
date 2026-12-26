package updates

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/IProxymate/GoZapret/internal/config"
)

type DownloadResult struct {
	FilePath string
	FileName string
}

type Service struct {
	githubClient *GitHubClient
	ipsetURL     string
}

func NewService(apiURL string) *Service {
	return &Service{githubClient: NewGitHubClient(apiURL), ipsetURL: config.GetExternalConfig().IpsetListURL()}
}

func (s *Service) CheckForUpdates(ctx context.Context, current string) (*VersionInfo, error) {
	return checkVersion(ctx, s.githubClient, current)
}

func (s *Service) DownloadRelease(ctx context.Context, version *VersionInfo, dir string) (*DownloadResult, error) {
	release, err := s.githubClient.GetLatestRelease(ctx)
	if err != nil {
		return nil, err
	}
	if version.Latest != release.TagName {
		return nil, fmt.Errorf("релиз изменился, повторите проверку обновлений")
	}
	ok, err := newer(version.Current, release.TagName)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("новых версий нет")
	}
	name := "zapret-discord-youtube-" + release.TagName + ".zip"
	for _, asset := range release.Assets {
		if asset.Name != name {
			continue
		}
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, err
		}
		if err := s.downloadFile(ctx, asset.BrowserDownloadURL, path, asset.Digest); err != nil {
			return nil, err
		}
		return &DownloadResult{FilePath: path, FileName: name}, nil
	}
	return nil, fmt.Errorf("в релизе отсутствует %s", name)
}

const maxArchiveSize = 128 << 20

func (s *Service) downloadFile(ctx context.Context, address, path, digest string) error {
	resp, err := s.githubClient.get(ctx, address)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxArchiveSize {
		return fmt.Errorf("слишком большой архив")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxArchiveSize+1))
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if written == 0 || written > maxArchiveSize {
		return fmt.Errorf("недопустимый размер архива")
	}
	if digest != fmt.Sprintf("sha256:%x", h.Sum(nil)) {
		return fmt.Errorf("контрольная сумма ZIP не совпадает с релизом")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
