package extractor

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"nekokami0527.com/neko-git-extract/pkg/git"
	"nekokami0527.com/neko-git-extract/pkg/utils"
)

type Parser struct {
	gitDir     string
	projectDir string
	objects    map[string]*git.Object
	downloader *Downloader
}

func NewParser(gitDir, projectDir string, downloader *Downloader) *Parser {
	return &Parser{
		gitDir:     gitDir,
		projectDir: projectDir,
		objects:    make(map[string]*git.Object),
		downloader: downloader,
	}
}

func (p *Parser) ParseHEAD() (string, error) {
	headPath := filepath.Join(p.gitDir, "HEAD")
	data, err := os.ReadFile(headPath)
	if err != nil {
		return "", err
	}

	content := string(data)
	if strings.HasPrefix(content, "ref: ") {
		refPath := strings.TrimSpace(content[5:])
		refFullPath := filepath.Join(p.gitDir, refPath)

		refData, err := os.ReadFile(refFullPath)
		if err == nil {
			return strings.TrimSpace(string(refData)), nil
		}
		// 若 loose ref 不存在，尝试 packed-refs
		packed := filepath.Join(p.gitDir, "packed-refs")
		if packedData, perr := os.ReadFile(packed); perr == nil {
			lines := strings.Split(string(packedData), "\n")
			for _, line := range lines {
				if len(line) == 0 || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "^") {
					continue
				}
				parts := strings.SplitN(line, " ", 2)
				if len(parts) == 2 && strings.TrimSpace(parts[1]) == refPath {
					return strings.TrimSpace(parts[0]), nil
				}
			}
		}
		return "", err
	}

	return strings.TrimSpace(content), nil
}

func (p *Parser) ExtractCommit(hash string) error {
	if _, exists := p.objects[hash]; exists {
		return nil
	}

	obj, err := p.parseObject(hash)
	if err != nil {
		return err
	}

	utils.LogDebug("Object %s type=%s", hash, obj.Type)

	p.objects[hash] = obj

	switch obj.Type {
	case "commit":
		commit := git.ParseCommit(obj.Data)
		utils.LogInfo("Commit %s tree=%s parents=%d", hash, commit.Tree, len(commit.Parents))
		for _, parent := range commit.Parents {
			if err := p.ExtractCommit(parent); err != nil {
				return err
			}
		}
		if commit.Tree != "" {
			return p.ExtractTree(commit.Tree)
		}
	case "tree":
		return p.ExtractTree(hash)
	case "tag":
		tag := git.ParseTag(obj.Data)
		if tag.ObjectHash != "" {
			return p.ExtractCommit(tag.ObjectHash)
		}
	}

	return nil
}

func (p *Parser) ExtractTree(hash string) error {
	if _, exists := p.objects[hash]; exists {
		return nil
	}

	obj, err := p.parseObject(hash)
	if err != nil {
		return err
	}

	p.objects[hash] = obj

	if obj.Type != "tree" {
		return fmt.Errorf("expected tree object, got %s", obj.Type)
	}

	tree := git.ParseTree(obj.Data)
	utils.LogInfo("Tree %s entries=%d", hash, len(tree.Entries))
	for _, entry := range tree.Entries {
		switch entry.Mode {
		case "40000": // directory
			if err := p.ExtractTree(entry.Hash); err != nil {
				return err
			}
		case "100644", "100755", "120000": // file
			if err := p.ExtractBlob(entry.Hash, entry.Name); err != nil {
				return err
			}
		}
	}

	return nil
}

func (p *Parser) ExtractBlob(hash, name string) error {
	if _, exists := p.objects[hash]; exists {
		return nil
	}

	obj, err := p.parseObject(hash)
	if err != nil {
		return err
	}

	p.objects[hash] = obj
	utils.LogDebug("Blob %s size=%d name=%s", hash, len(obj.Data), name)
	return nil
}

func (p *Parser) parseObject(hash string) (*git.Object, error) {
	// 尝试从objects目录读取
	objPath := filepath.Join(p.gitDir, "objects", hash[:2], hash[2:])
	data, err := os.ReadFile(objPath)
	if err != nil {
		// 若本地不存在，尝试下载该对象
		if p.downloader != nil {
			rel := filepath.ToSlash(filepath.Join("objects", hash[:2], hash[2:]))
			if derr := p.downloader.Download(rel); derr == nil {
				data, err = os.ReadFile(objPath)
			}
		}
		if err != nil {
			return nil, err
		}
	}

	// 解压zlib数据
	reader, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	decompressed, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}

	// 解析对象头
	headerEnd := strings.Index(string(decompressed), "\x00")
	if headerEnd == -1 {
		return nil, fmt.Errorf("invalid object format")
	}

	header := string(decompressed[:headerEnd])
	parts := strings.Split(header, " ")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid object header")
	}

	objType := parts[0]
	size := parts[1]
	content := decompressed[headerEnd+1:]

	obj := &git.Object{
		Hash: hash,
		Type: objType,
		Size: size,
		Data: content,
	}
	utils.LogDebug("Parsed object %s type=%s size=%s", hash, objType, size)
	return obj, nil
}

// 从指定的 commit 开始，按真实路径重建工作区
func (p *Parser) ReconstructFromCommit(commitHash string) error {
	obj, err := p.parseObject(commitHash)
	if err != nil {
		return err
	}
	if obj.Type != "commit" {
		return fmt.Errorf("expected commit object, got %s", obj.Type)
	}
	commit := git.ParseCommit(obj.Data)
	if commit.Tree == "" {
		return fmt.Errorf("commit has no tree")
	}
	return p.writeTreeToPath(commit.Tree, p.projectDir)
}

// 收集从指定提交可达的所有提交（包含自身），返回拓扑顺序（从给定提交回溯到根）
func (p *Parser) CollectCommits(start string) []string {
	visited := map[string]bool{}
	order := []string{}
	var dfs func(h string)
	dfs = func(h string) {
		if visited[h] {
			return
		}
		visited[h] = true
		obj, err := p.parseObject(h)
		if err != nil || obj.Type != "commit" {
			return
		}
		c := git.ParseCommit(obj.Data)
		for _, ph := range c.Parents {
			dfs(ph)
		}
		order = append(order, h)
	}
	dfs(start)
	// 目前顺序为从根到 start 的逆后序，保持即可用于 dump
	return order
}

// 将指定提交重建到给定路径
func (p *Parser) ReconstructFromCommitToPath(commitHash string, destPath string) error {
	obj, err := p.parseObject(commitHash)
	if err != nil {
		return err
	}
	if obj.Type != "commit" {
		return fmt.Errorf("expected commit object, got %s", obj.Type)
	}
	commit := git.ParseCommit(obj.Data)
	if commit.Tree == "" {
		return fmt.Errorf("commit has no tree")
	}
	return p.writeTreeToPath(commit.Tree, destPath)
}

func (p *Parser) saveBlobToPath(destPath string, data []byte, mode string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}
	perm := os.FileMode(0644)
	if mode == "100755" {
		perm = 0755
	}
	return os.WriteFile(destPath, data, perm)
}

func (p *Parser) writeTreeToPath(treeHash string, basePath string) error {
	obj, err := p.parseObject(treeHash)
	if err != nil {
		return err
	}
	if obj.Type != "tree" {
		return fmt.Errorf("expected tree object, got %s", obj.Type)
	}
	tree := git.ParseTree(obj.Data)
	for _, entry := range tree.Entries {
		switch entry.Mode {
		case "40000":
			// 目录
			nextBase := filepath.Join(basePath, entry.Name)
			if err := os.MkdirAll(nextBase, 0755); err != nil {
				return err
			}
			utils.LogDebug("MkDir %s", nextBase)
			if err := p.writeTreeToPath(entry.Hash, nextBase); err != nil {
				return err
			}
		case "100644", "100755":
			// 文件
			blob, err := p.parseObject(entry.Hash)
			if err != nil {
				return err
			}
			if blob.Type != "blob" {
				return fmt.Errorf("expected blob object, got %s", blob.Type)
			}
			dest := filepath.Join(basePath, entry.Name)
			utils.LogDebug("Write %s (%d bytes)", dest, len(blob.Data))
			if err := p.saveBlobToPath(dest, blob.Data, entry.Mode); err != nil {
				return err
			}
		case "120000":
			// 符号链接，内容为目标路径（文本）
			blob, err := p.parseObject(entry.Hash)
			if err != nil {
				return err
			}
			dest := filepath.Join(basePath, entry.Name)
			utils.LogDebug("Symlink-like write %s (%d bytes)", dest, len(blob.Data))
			if err := p.saveBlobToPath(dest, blob.Data, "100644"); err != nil {
				return err
			}
		}
	}
	return nil
}
