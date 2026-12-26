package updates

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// All metadata, archives and lists use the same certificate and redirect policy.
var updateClient = &http.Client{
	Timeout: 90 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || req.URL.Scheme != "https" || req.URL.User != nil {
			return fmt.Errorf("недопустимое перенаправление при обновлении")
		}
		return nil
	},
}

type GitHubRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name               string `json:"name"`
		Digest             string `json:"digest"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

type GitHubClient struct {
	apiURL string
	client *http.Client
}

func NewGitHubClient(apiURL string) *GitHubClient {
	return &GitHubClient{apiURL: apiURL, client: updateClient}
}

func (g *GitHubClient) get(ctx context.Context, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if req.URL.Scheme != "https" || req.URL.User != nil {
		return nil, fmt.Errorf("обновление требует HTTPS")
	}
	req.Header.Set("User-Agent", "GoZapret-Updater/1.0")
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("запрос к %s: %w", req.URL.Host, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return resp, fmt.Errorf("%s вернул HTTP %d", req.URL.Host, resp.StatusCode)
	}
	return resp, nil
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("размер ответа превышает %d байт", limit)
	}
	return data, nil
}

func (g *GitHubClient) GetLatestRelease(ctx context.Context) (*GitHubRelease, error) {
	resp, err := g.get(ctx, g.apiURL)
	// Only a missing /latest endpoint warrants trying the list of releases.
	list := resp != nil && resp.StatusCode == http.StatusNotFound && strings.HasSuffix(g.apiURL, "/latest")
	if list {
		resp, err = g.get(ctx, strings.TrimSuffix(g.apiURL, "/latest")+"?per_page=5")
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := readLimited(resp.Body, 4<<20)
	if err != nil {
		return nil, err
	}
	var releases []GitHubRelease
	if list {
		err = json.Unmarshal(data, &releases)
	} else {
		releases = make([]GitHubRelease, 1)
		err = json.Unmarshal(data, &releases[0])
	}
	if err != nil {
		return nil, fmt.Errorf("ответ GitHub: %w", err)
	}
	for i := range releases {
		r := &releases[i]
		if !r.Draft && !r.Prerelease && r.TagName != "" {
			return r, nil
		}
	}
	return nil, fmt.Errorf("нет опубликованных стабильных версий")
}
