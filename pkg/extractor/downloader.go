package extractor

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"nekokami0527.com/neko-git-extract/pkg/utils"
)

type Downloader struct {
	baseURL    string
	client     *http.Client
	retryCount int
	mu         sync.Mutex
	destRoot   string
}

func NewDownloader(baseURL string, destRoot string) *Downloader {
	// 规范化 baseURL，确保以单个斜杠结尾
	if baseURL != "" {
		if baseURL[len(baseURL)-1] != '/' {
			baseURL = baseURL + "/"
		}
	}
	return &Downloader{
		baseURL: baseURL,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		retryCount: 3,
		destRoot:   destRoot,
	}
}

func (d *Downloader) Download(path string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	// 规范化 path，移除前导斜杠
	for len(path) > 0 && (path[0] == '/' || path[0] == '\\') {
		path = path[1:]
	}

	url := d.baseURL + path
	utils.LogDebug("GET %s -> %s", url, filepath.Join(d.destRoot, path))
	var lastErr error

	for i := 0; i < d.retryCount; i++ {
		if err := d.downloadFile(url, path); err != nil {
			lastErr = err
			time.Sleep(time.Second * time.Duration(i+1))
			continue
		}
		return nil
	}

	return fmt.Errorf("failed after %d retries: %w", d.retryCount, lastErr)
}

func (d *Downloader) downloadFile(url, path string) error {
	resp, err := d.client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	// 创建目录（写入到指定的 git 目录）
	fullPath := filepath.Join(d.destRoot, path)
	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	// 写入文件
	file, err := os.Create(fullPath)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = io.Copy(file, resp.Body)
	if err != nil {
		return err
	}
	utils.LogInfo("Downloaded %s (%s)", path, url)
	return nil
}

// CrawlGitRoot 递归抓取远程 .git 目录（Apache/Nginx 目录索引）
func (d *Downloader) CrawlGitRoot() error {
	utils.LogInfo("Crawling remote .git index: %s", d.baseURL)
	visited := map[string]bool{}
	return d.crawlPath("", visited)
}

func (d *Downloader) crawlPath(relPath string, visited map[string]bool) error {
	// 规范化路径用于 URL 与本地目录
	cleanRel := strings.TrimPrefix(strings.ReplaceAll(relPath, "\\", "/"), "/")
	if visited[cleanRel] {
		return nil
	}
	visited[cleanRel] = true
	url := d.baseURL + cleanRel
	if !strings.HasSuffix(url, "/") {
		url += "/"
	}

	resp, err := d.client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	body := string(bodyBytes)
	utils.LogDebug("Index %s bytes=%d", url, len(bodyBytes))

	// 解析 a 标签 href
	// 仅处理相对链接，不跟随外链
	hrefRe := regexp.MustCompile(`href="([^"]+)"`)
	matches := hrefRe.FindAllStringSubmatch(body, -1)
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		name := m[1]
		// 跳过父目录与排序/锚点/根目录链接
		if name == "../" || name == "/" || name == "./" || name == "" || strings.HasPrefix(name, "?") || strings.HasPrefix(name, "#") {
			continue
		}
		// 跳过绝对/协议链接
		if strings.HasPrefix(name, "http://") || strings.HasPrefix(name, "https://") || strings.HasPrefix(name, "//") || strings.Contains(name, "://") {
			continue
		}
		// 归一化
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}

		// 目录
		if strings.HasSuffix(name, "/") {
			nextRel := filepath.ToSlash(filepath.Join(cleanRel, name))
			// 创建本地目录
			localDir := filepath.Join(d.destRoot, nextRel)
			if err := os.MkdirAll(localDir, 0755); err != nil {
				return err
			}
			utils.LogDebug("Dir: %s", nextRel)
			if err := d.crawlPath(nextRel, visited); err != nil {
				return err
			}
			continue
		}

		// 文件
		fileRel := filepath.ToSlash(filepath.Join(cleanRel, name))
		if err := d.Download(fileRel); err != nil {
			// 记录但不中断整体抓取
			utils.LogError("download %s failed: %v", fileRel, err)
		}
	}
	return nil
}
