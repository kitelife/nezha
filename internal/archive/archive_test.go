package archive

import (
	stdzip "archive/zip"
	"io"
	"os"
	"path/filepath"
	"testing"

	yzip "github.com/yeka/zip"
)

func readZIP(t *testing.T, path string) map[string]string {
	t.Helper()
	reader, err := stdzip.OpenReader(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer reader.Close()

	files := map[string]string{}
	for _, file := range reader.File {
		content, err := file.Open()
		if err != nil {
			t.Fatalf("open entry %s: %v", file.Name, err)
		}
		data, err := io.ReadAll(content)
		content.Close()
		if err != nil {
			t.Fatalf("read entry %s: %v", file.Name, err)
		}
		files[file.Name] = string(data)
	}
	return files
}

func TestCompressZIPDirectory(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "photos")
	if err := os.MkdirAll(filepath.Join(source, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "nested", "中文.txt"), []byte("世界"), 0o644); err != nil {
		t.Fatal(err)
	}

	output := filepath.Join(dir, "photos.zip")
	if err := CompressZIP(source, output, ""); err != nil {
		t.Fatalf("CompressZIP: %v", err)
	}

	files := readZIP(t, output)
	want := map[string]string{
		"a.txt":         "hello",
		"nested/中文.txt": "世界",
	}
	for name, content := range want {
		if files[name] != content {
			t.Errorf("entry %q = %q, want %q", name, files[name], content)
		}
	}
	if len(files) != len(want) {
		t.Errorf("got %d entries, want %d: %v", len(files), len(want), files)
	}
}

func TestCompressZIPFile(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "movie.mp4")
	if err := os.WriteFile(source, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}

	output := filepath.Join(dir, "movie.zip")
	if err := CompressZIP(source, output, ""); err != nil {
		t.Fatalf("CompressZIP: %v", err)
	}

	files := readZIP(t, output)
	if files["movie.mp4"] != "video" {
		t.Fatalf("entries = %v, want movie.mp4", files)
	}
}

func TestCompressZIPEncrypted(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(source, []byte("classified"), 0o644); err != nil {
		t.Fatal(err)
	}

	output := filepath.Join(dir, "secret.zip")
	if err := CompressZIP(source, output, "open-sesame"); err != nil {
		t.Fatalf("CompressZIP: %v", err)
	}

	reader, err := yzip.OpenReader(output)
	if err != nil {
		t.Fatalf("open %s: %v", output, err)
	}
	defer reader.Close()
	if len(reader.File) != 1 {
		t.Fatalf("got %d entries, want 1", len(reader.File))
	}
	entry := reader.File[0]
	if !entry.IsEncrypted() {
		t.Fatal("entry is not encrypted")
	}
	entry.SetPassword("open-sesame")
	content, err := entry.Open()
	if err != nil {
		t.Fatalf("open entry: %v", err)
	}
	data, err := io.ReadAll(content)
	content.Close()
	if err != nil {
		t.Fatalf("read entry: %v", err)
	}
	if string(data) != "classified" {
		t.Fatalf("entry content = %q", data)
	}
}

func TestCompressZIPMissingSource(t *testing.T) {
	output := filepath.Join(t.TempDir(), "missing.zip")
	if err := CompressZIP(filepath.Join(t.TempDir(), "nope"), output, ""); err == nil {
		t.Fatal("CompressZIP succeeded on a missing source")
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("output exists after failure: %v", err)
	}
}
