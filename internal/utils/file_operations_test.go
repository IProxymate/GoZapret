package utils

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func zipBytes(t *testing.T, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	writer := zip.NewWriter(&b)
	for _, name := range names {
		out, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write([]byte("abc")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestExtractZip(t *testing.T) {
	for _, tc := range []struct {
		name    string
		files   []string
		wantErr bool
	}{
		{"nested", []string{"package/hello.txt"}, false},
		{"traversal", []string{"package/hello.txt", "../out.txt"}, true},
		{"backslash", []string{"folder\\..\\out.txt"}, true},
		{"stream", []string{"package/file:stream"}, true},
		{"duplicate", []string{"hello", "hello"}, true},
		{"empty", nil, true},
		{"size", []string{"hello"}, true},
		{"forged", []string{"hello"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := zipBytes(t, tc.files...)
			if tc.name == "size" || tc.name == "forged" {
				i := bytes.Index(data, []byte("PK\x01\x02"))
				size := uint32(maxExtractedBytes + 1)
				if tc.name == "forged" {
					size = 1
				}
				binary.LittleEndian.PutUint32(data[i+24:], size)
			}
			archive := filepath.Join(t.TempDir(), "file.zip")
			if err := os.WriteFile(archive, data, 0600); err != nil {
				t.Fatal(err)
			}
			dest := t.TempDir()
			root, err := ExtractZip(archive, dest)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ExtractZip %q %v", root, err)
			}
			if !tc.wantErr {
				if got, err := os.ReadFile(filepath.Join(root, "hello.txt")); err != nil || string(got) != "abc" {
					t.Fatalf("file %q %v", got, err)
				}
			}
			if tc.name == "size" || tc.name == "traversal" {
				if entries, _ := os.ReadDir(dest); len(entries) > 0 {
					t.Fatal("wrote before validating metadata")
				}
			}
		})
	}
}
