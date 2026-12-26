package process

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Only the copy of the test executable in a temporary fixture handles this mode.
func TestMain(m *testing.M) {
	if out := os.Getenv("GOZAPRET_FIXTURE_OUTPUT"); out != "" && filepath.Base(os.Args[0]) == "winws2.exe" {
		data, _ := json.Marshal(os.Args[1:])
		if err := os.WriteFile(out, data, 0600); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestExportedBatchArguments(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Тест программы")
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(bin, "winws2.exe"), data, 0700); err != nil {
		t.Fatal(err)
	}
	want := []string{"--name=Тест с пробелами", "--filter-tcp=443", "--name=A&B!"}
	batch, err := MakeBatch(want, dir, filepath.Join(dir, "hosts"), "")
	if err != nil {
		t.Fatal(err)
	}
	path, err := batch.Save(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "result.json")
	cmd := exec.Command("cmd.exe", "/d", "/c", filepath.Base(path))
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOZAPRET_FIXTURE_OUTPUT="+out)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	var got []string
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		data, err = os.ReadFile(out)
		if err == nil && json.Unmarshal(data, &got) == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q (%v)", got, want, err)
	}
}
