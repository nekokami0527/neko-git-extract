package git

import (
	"encoding/hex"
	"unicode/utf8"
)

type TreeEntry struct {
	Mode string
	Name string
	Hash string
}

type Tree struct {
	Entries []TreeEntry
}

func ParseTree(data []byte) *Tree {
	tree := &Tree{}
	// 逐步解析二进制（模式、名称、NUL、20字节哈希）
	i := 0
	for i < len(data) {
		// 读取模式（以空格结束）
		j := i
		for j < len(data) && data[j] != ' ' {
			j++
		}
		if j >= len(data) {
			break
		}
		mode := string(data[i:j])
		// 读取名称（以NUL结束）
		i = j + 1
		j = i
		for j < len(data) && data[j] != 0 {
			j++
		}
		if j >= len(data) {
			break
		}
		nameBytes := data[i:j]
		name := string(nameBytes)
		if !utf8.Valid(nameBytes) {
			name = string([]rune(string(nameBytes)))
		}
		// 读取20字节哈希
		i = j + 1
		if i+20 > len(data) {
			break
		}
		hash := hex.EncodeToString(data[i : i+20])
		i += 20
		tree.Entries = append(tree.Entries, TreeEntry{Mode: mode, Name: name, Hash: hash})
	}

	return tree
}
