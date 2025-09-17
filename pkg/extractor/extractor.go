package extractor

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"nekokami0527.com/neko-git-extract/pkg/git"
	"nekokami0527.com/neko-git-extract/pkg/utils"
)

type Extractor struct {
	URL        string
	OutputDir  string
	GitDir     string
	ProjectDir string
	downloader *Downloader
	parser     *Parser
	wg         sync.WaitGroup
	dumpAll    bool
}

func New(url, outputDir string, dumpAll bool) *Extractor {
	gitDir := filepath.Join(outputDir, ".git")
	projectDir := outputDir

	dl := NewDownloader(url, gitDir)
	return &Extractor{
		URL:        url,
		OutputDir:  outputDir,
		GitDir:     gitDir,
		ProjectDir: projectDir,
		downloader: dl,
		parser:     NewParser(gitDir, projectDir, dl),
		dumpAll:    dumpAll,
	}
}

func (e *Extractor) Extract() error {
	// 创建目录结构
	if err := e.createDirectories(); err != nil {
		return fmt.Errorf("failed to create directories: %w", err)
	}

	// 下载基本Git文件
	utils.LogInfo("Start downloading .git content")
	if err := e.downloadBasicFiles(); err != nil {
		return fmt.Errorf("failed to download basic files: %w", err)
	}

	// 先解析并下载 pack 列表（若存在），以便后续可能解析对象时能使用松散对象或本地 pack
	utils.LogInfo("Parse pack files (if any)")
	if err := e.parsePackFiles(); err != nil {
		return fmt.Errorf("failed to parse pack files: %w", err)
	}

	// 解析HEAD和refs
	utils.LogInfo("Parse HEAD and refs")
	head, err := e.parser.ParseHEAD()
	if err != nil {
		return fmt.Errorf("failed to parse HEAD: %w", err)
	}
	utils.LogInfo("HEAD -> %s", head)

	// 提取对象
	utils.LogInfo("Extract objects from HEAD commit")
	if err := e.extractObjects(head); err != nil {
		return fmt.Errorf("failed to extract objects: %w", err)
	}

	// 重建项目文件
	if e.dumpAll {
		utils.LogInfo("Dump all commits to separate folders")
		if err := e.dumpAllCommits(head); err != nil {
			return fmt.Errorf("failed to dump all commits: %w", err)
		}
		return nil
	}

	utils.LogInfo("Reconstruct working tree from HEAD")
	if err := e.reconstructProject(head); err != nil {
		return fmt.Errorf("failed to reconstruct project: %w", err)
	}

	return nil
}

func (e *Extractor) createDirectories() error {
	dirs := []string{e.OutputDir, e.GitDir, e.ProjectDir}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		utils.LogDebug("Ensure dir: %s", dir)
	}
	return nil
}

func (e *Extractor) downloadBasicFiles() error {
	// 优先尝试递归抓取完整 .git
	if err := e.downloader.CrawlGitRoot(); err == nil {
		return nil
	}
	// 回退到按文件清单抓取
	files := []string{
		"HEAD",
		"config",
		"description",
		"info/refs",
		"logs/HEAD",
		"packed-refs",
		"refs/heads/master",
		"refs/heads/main",
	}
	for _, file := range files {
		e.wg.Add(1)
		go func(f string) {
			defer e.wg.Done()
			if err := e.downloader.Download(f); err != nil {
				utils.LogError("Failed to download %s: %v", f, err)
			}
		}(file)
	}
	e.wg.Wait()
	return nil
}

func (e *Extractor) extractObjects(head string) error {
	// 从HEAD开始递归提取对象
	return e.parser.ExtractCommit(head)
}

func (e *Extractor) parsePackFiles() error {
	// 下载并解析pack文件
	packsContentPath := "objects/info/packs"
	if err := e.downloader.Download(packsContentPath); err != nil {
		return nil // 没有 packs 列表，可能不存在 pack
	}
	packsContentBytes, err := os.ReadFile(filepath.Join(e.GitDir, packsContentPath))
	if err != nil {
		return nil
	}
	hashes := utils.ExtractPackHashes(string(packsContentBytes))
	for _, h := range hashes {
		packFile := fmt.Sprintf("objects/pack/pack-%s.pack", h)
		idxFile := fmt.Sprintf("objects/pack/pack-%s.idx", h)
		if err := e.downloader.Download(packFile); err != nil {
			utils.LogError("Failed to download %s: %v", packFile, err)
			continue
		}
		if err := e.downloader.Download(idxFile); err != nil {
			utils.LogError("Failed to download %s: %v", idxFile, err)
			continue
		}
	}
	// 将所有 pack 解包为松散对象
	if err := git.ExtractPacksToLoose(e.GitDir); err != nil {
		utils.LogError("Failed to extract packs: %v", err)
	}
	return nil
}

func (e *Extractor) downloadAndParsePack(hash string) error {
	// 已移除 pack 解析逻辑的调用
	return nil
}

func (e *Extractor) reconstructProject(head string) error {
	// 从 commit 开始按路径写出
	return e.parser.ReconstructFromCommit(head)
}

func (e *Extractor) dumpAllCommits(head string) error {
	commits := e.parser.CollectCommits(head)
	utils.LogInfo("Total commits to dump: %d", len(commits))
	for _, c := range commits {
		dest := filepath.Join(e.OutputDir, c)
		if err := os.MkdirAll(dest, 0755); err != nil {
			return err
		}
		utils.LogInfo("Reconstruct commit %s -> %s", c, dest)
		if err := e.parser.ReconstructFromCommitToPath(c, dest); err != nil {
			return err
		}
	}
	return nil
}
