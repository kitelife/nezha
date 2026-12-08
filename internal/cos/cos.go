// Package cos signs and performs the Tencent Cloud COS requests the file
// sharing feature needs: a put and a delete.
package cos

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Config is ~/.x-nezha/fileshare-cos.json.
type Config struct {
	SecretID  string `json:"secret_id"`
	SecretKey string `json:"secret_key"`
	Bucket    string `json:"bucket"`
	Region    string `json:"region"`
	Prefix    string `json:"prefix,omitempty"`
}

// Result describes an uploaded file.
type Result struct {
	Name string
	Size int64
	URL  string
}

// ReadConfig reads the COS configuration at path without validating it. A
// missing file is an empty configuration, so the settings page can show the
// form before anything is configured.
func ReadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, nil
		}
		return Config{}, fmt.Errorf("读取 COS 配置失败: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("解析 COS 配置失败: %w", err)
	}
	return cfg, nil
}

// WriteConfig writes cfg to path, creating its directory when needed.
func WriteConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建 COS 配置目录失败: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("编码 COS 配置失败: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("写入 COS 配置失败: %w", err)
	}
	return nil
}

// LoadConfig reads the COS configuration at path.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, fmt.Errorf("未找到 COS 配置文件 %s", path)
		}
		return Config{}, fmt.Errorf("读取 COS 配置失败: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("解析 COS 配置失败: %w", err)
	}
	if cfg.SecretID == "" || cfg.SecretKey == "" || cfg.Bucket == "" || cfg.Region == "" {
		return Config{}, fmt.Errorf("COS 配置不完整，请填写 secret_id、secret_key、bucket 和 region")
	}
	return cfg, nil
}

// Upload puts the file at filePath into the bucket and returns its public
// URL.
func Upload(ctx context.Context, cfg Config, filePath string) (Result, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return Result{}, fmt.Errorf("读取文件信息失败: %w", err)
	}
	if info.IsDir() {
		return Result{}, fmt.Errorf("不支持上传文件夹: %s", filePath)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return Result{}, fmt.Errorf("读取文件失败: %w", err)
	}

	name := path.Base(filepathToSlash(filePath))
	objectKey := name
	if prefix := strings.TrimRight(cfg.Prefix, "/"); prefix != "" {
		objectKey = prefix + "/" + name
	}

	host := fmt.Sprintf("%s.cos.%s.myqcloud.com", cfg.Bucket, cfg.Region)
	cosPath := "/" + objectKey
	now := time.Now().Unix()
	end := now + 86400

	headers := map[string]string{
		"host":      host,
		"x-cos-acl": "default",
	}
	authorization := Sign(cfg.SecretID, cfg.SecretKey, http.MethodPut, cosPath, headers, nil, now, end)

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, "https://"+host+escapePath(cosPath), bytes.NewReader(data))
	if err != nil {
		return Result{}, fmt.Errorf("创建上传请求失败: %w", err)
	}
	req.Host = host
	req.Header.Set("Authorization", authorization)
	req.Header.Set("x-cos-acl", "default")
	req.ContentLength = int64(len(data))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("上传请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return Result{}, fmt.Errorf("上传失败 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return Result{
		Name: name,
		Size: info.Size(),
		URL:  "https://" + host + "/" + objectKey,
	}, nil
}

// Delete removes the object whose public URL is fileURL.
func Delete(ctx context.Context, cfg Config, fileURL string) error {
	host := fmt.Sprintf("%s.cos.%s.myqcloud.com", cfg.Bucket, cfg.Region)
	prefix := "https://" + host + "/"
	objectKey, ok := strings.CutPrefix(fileURL, prefix)
	if !ok {
		return fmt.Errorf("无法解析文件 URL: %s", fileURL)
	}
	cosPath := "/" + objectKey
	now := time.Now().Unix()
	end := now + 86400
	headers := map[string]string{"host": host}
	authorization := Sign(cfg.SecretID, cfg.SecretKey, http.MethodDelete, cosPath, headers, nil, now, end)

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, "https://"+host+escapePath(cosPath), nil)
	if err != nil {
		return fmt.Errorf("创建删除请求失败: %w", err)
	}
	req.Host = host
	req.Header.Set("Authorization", authorization)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("删除请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("删除失败 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// Sign builds the q-sign-algorithm=sha1 Authorization header value.
func Sign(secretID, secretKey, method, uriPath string, headers, params map[string]string, startTime, endTime int64) string {
	keyTime := fmt.Sprintf("%d;%d", startTime, endTime)
	signKey := hex.EncodeToString(hmacSHA1([]byte(secretKey), []byte(keyTime)))

	headerKeys := sortedKeys(headers)
	headerList := strings.Join(headerKeys, ";")

	httpString := method + "\n" + uriPath + "\n" + encodeParams(params) + "\n" + encodeHeaders(headerKeys, headers) + "\n"
	httpStringHash := hex.EncodeToString(sha1Sum([]byte(httpString)))

	stringToSign := "sha1\n" + keyTime + "\n" + httpStringHash + "\n"
	signature := hex.EncodeToString(hmacSHA1([]byte(signKey), []byte(stringToSign)))

	paramKeys := sortedKeys(params)
	return "q-sign-algorithm=sha1" +
		"&q-ak=" + secretID +
		"&q-sign-time=" + keyTime +
		"&q-key-time=" + keyTime +
		"&q-header-list=" + headerList +
		"&q-url-param-list=" + strings.Join(paramKeys, ";") +
		"&q-signature=" + signature
}

func hmacSHA1(key, data []byte) []byte {
	mac := hmac.New(sha1.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

func sha1Sum(data []byte) []byte {
	sum := sha1.Sum(data)
	return sum[:]
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func encodeHeaders(keys []string, headers map[string]string) string {
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+url.QueryEscape(headers[key]))
	}
	return strings.Join(parts, "&")
}

func encodeParams(params map[string]string) string {
	keys := sortedKeys(params)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+url.QueryEscape(params[key]))
	}
	return strings.Join(parts, "&")
}

func escapePath(value string) string {
	segments := strings.Split(value, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}

func filepathToSlash(value string) string {
	return strings.ReplaceAll(value, "\\", "/")
}
