package cos

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHMACSHA1(t *testing.T) {
	got := hex.EncodeToString(hmacSHA1(
		[]byte("key"),
		[]byte("The quick brown fox jumps over the lazy dog"),
	))
	want := "de7c9b85b8b78aa6bc8a7a36f70a90701c9db4d9"
	if got != want {
		t.Fatalf("hmacSHA1 = %s, want %s", got, want)
	}
}

func TestSignIsDeterministic(t *testing.T) {
	headers := map[string]string{
		"host":      "examplebucket-1250000000.cos.ap-guangzhou.myqcloud.com",
		"x-cos-acl": "default",
	}
	first := Sign("secret-id", "secret-key", "put", "/share/file.txt", headers, nil, 1700000000, 1700086400)
	second := Sign("secret-id", "secret-key", "put", "/share/file.txt", headers, nil, 1700000000, 1700086400)
	if first != second {
		t.Fatal("Sign is not deterministic")
	}
	for _, part := range []string{
		"q-sign-algorithm=sha1",
		"q-ak=secret-id",
		"q-sign-time=1700000000;1700086400",
		"q-key-time=1700000000;1700086400",
		"q-header-list=host;x-cos-acl",
		"q-url-param-list=",
	} {
		if !strings.Contains(first, part) {
			t.Errorf("Sign missing %q: %s", part, first)
		}
	}
	if len(first) <= len("q-signature=") || !strings.Contains(first, "q-signature=") {
		t.Errorf("Sign has no signature: %s", first)
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fileshare-cos.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadConfig(t *testing.T) {
	path := writeConfig(t, `{
		"secret_id": "id",
		"secret_key": "key",
		"bucket": "bucket-1250000000",
		"region": "ap-guangzhou",
		"prefix": "share"
	}`)

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.SecretID != "id" || cfg.SecretKey != "key" || cfg.Bucket != "bucket-1250000000" ||
		cfg.Region != "ap-guangzhou" || cfg.Prefix != "share" {
		t.Fatalf("LoadConfig = %+v", cfg)
	}
}

func TestLoadConfigIncomplete(t *testing.T) {
	path := writeConfig(t, `{"secret_id": "id"}`)

	if _, err := LoadConfig(path); err == nil || !strings.Contains(err.Error(), "不完整") {
		t.Fatalf("LoadConfig error = %v, want 不完整", err)
	}
}

func TestLoadConfigMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent.json")

	if _, err := LoadConfig(path); err == nil || !strings.Contains(err.Error(), "未找到") {
		t.Fatalf("LoadConfig error = %v, want 未找到", err)
	}
}
