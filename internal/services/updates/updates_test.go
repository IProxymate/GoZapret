package updates

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		current, latest string
		want, invalid   bool
	}{
		{"1.9", "1.10", true, false}, {"1.10", "1.9", false, false}, {"v.1.2.3", "1.2.3", false, false},
		{"v1.2", "1.2.0", false, false}, {"dev", "1.0", false, true}, {"1.2", "unknown", false, true},
		{"2", "2.0.0", false, false}, {"2", "v2.0.1", true, false}, {"1.9.9", "2.0.0", true, false}, {"2.0.0", "2.0.0.1", true, false},
	} {
		got, err := newer(c.current, c.latest)
		if got != c.want || (err != nil) != c.invalid {
			t.Errorf("%s to %s: %v %v", c.current, c.latest, got, err)
		}
	}
}

func TestHTTPSOnlyAndCancellation(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1/unsafe", http.StatusFound)
	}))
	defer server.Close()
	g := NewGitHubClient(server.URL)
	if _, err := g.GetLatestRelease(context.Background()); err == nil {
		t.Fatal("untrusted certificate accepted")
	}
	if _, err := g.get(context.Background(), "http://example.invalid"); err == nil {
		t.Fatal("accepted plain HTTP")
	}
	g.client = server.Client()
	g.client.CheckRedirect = updateClient.CheckRedirect
	if _, err := g.GetLatestRelease(context.Background()); err == nil || !strings.Contains(err.Error(), "перенаправление") {
		t.Fatalf("redirect: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := g.GetLatestRelease(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}

func TestDownloadRelease(t *testing.T) {
	const name = "zapret-discord-youtube-1.10.zip"
	const payload = "data"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			http.NotFound(w, r)
		case "/releases":
			fmt.Fprintf(w, `[{"tag_name":"2.1","prerelease":true},{"tag_name":"1.10","assets":[{"name":"%s","browser_download_url":"https://%s/asset","digest":"sha256:%x"}]}]`, name, r.Host, sha256.Sum256([]byte(payload)))
		case "/asset":
			fmt.Fprint(w, payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	s := NewService(server.URL + "/releases/latest")
	s.githubClient.client = server.Client()
	ctx := context.Background()
	v, err := s.CheckForUpdates(ctx, "1.9")
	if err != nil || !v.IsNewer || v.Latest != "1.10" {
		t.Fatalf("version %+v, %v", v, err)
	}
	dir := t.TempDir()
	dest := filepath.Join(dir, name)
	if err := os.WriteFile(dest, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.downloadFile(ctx, server.URL+"/asset", dest, "bad"); err == nil {
		t.Fatal("invalid digest accepted")
	}
	if got, _ := os.ReadFile(dest); string(got) != "previous" {
		t.Fatal("destroyed existing download")
	}
	if _, err := s.DownloadRelease(ctx, v, dir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); string(got) != payload {
		t.Fatal("invalid download")
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatal("temporary files left behind")
	}
	v.Latest = "1.11"
	if _, err := s.DownloadRelease(ctx, v, dir); err == nil {
		t.Fatal("changed release accepted")
	}
}

func TestIpset(t *testing.T) {
	for _, s := range []string{"", "# comment\n", "<html>ok</html>", "1.1.1.1\nbad", "192.0.2.2/33"} {
		if validateIpset([]byte(s)) == nil {
			t.Errorf("accepted %q", s)
		}
	}
	data := []byte("# list\n192.0.2.1\n2001:db8::/32\n")
	for _, mode := range []string{"loaded", "none", "any"} {
		t.Run(mode, func(t *testing.T) {
			host, work := t.TempDir(), t.TempDir()
			if err := os.Mkdir(filepath.Join(work, "lists"), 0700); err != nil {
				t.Fatal(err)
			}
			custom := filepath.Join(host, "custom")
			if err := os.WriteFile(custom, []byte("203.0.113.1/32\n"), 0600); err != nil {
				t.Fatal(err)
			}
			changed, err := ApplyIpset(host, work, custom, mode, data)
			if err != nil || !changed {
				t.Fatalf("update %v %v", changed, err)
			}
			active := filepath.Join(work, "lists", "ipset-all.txt")
			got, err := os.ReadFile(active)
			want := map[string]string{"none": "203.0.113.113/32\n", "any": "", "loaded": string(data) + "203.0.113.1/32\n"}[mode]
			if err != nil || string(got) != want {
				t.Fatalf("got %q, %v", got, err)
			}
			changed, err = ApplyIpset(host, work, custom, mode, data)
			if err != nil || changed {
				t.Fatalf("repeat %v %v", changed, err)
			}
		})
	}
}

func TestIpsetWriteFailureRestoresOtherFiles(t *testing.T) {
	dir := t.TempDir()
	a, b, c := filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "c")
	if err := os.WriteFile(a, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	files := []replacement{{path: a, content: []byte("a")}, {path: b, content: []byte("b")}, {path: c, content: []byte("c")}}
	err := replaceFiles(files, func(src, dst string) error {
		if dst == c {
			return os.ErrPermission
		}
		return os.Rename(src, dst)
	})
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("error %v", err)
	}
	if got, _ := os.ReadFile(a); string(got) != "old" {
		t.Fatal("first file lost")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatal("extra files")
	}
}

func FuzzVersion(f *testing.F) {
	f.Add("v.1.10")
	f.Add("invalid")
	f.Fuzz(func(t *testing.T, v string) {
		if newer, err := newer(v, v); err == nil && newer {
			t.Fatal("newer than itself")
		}
	})
}
