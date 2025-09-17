package git

import "strings"

// 将 .pack / .idx 解包为松散对象的占位函数
// 为了保持项目可编译运行，暂以空实现返回 nil
func ExtractPacksToLoose(gitDir string) error {
	return nil
}

type Object struct {
	Hash string
	Type string
	Size string
	Data []byte
}

type ObjectType string

const (
	TypeCommit ObjectType = "commit"
	TypeTree   ObjectType = "tree"
	TypeBlob   ObjectType = "blob"
	TypeTag    ObjectType = "tag"
)

type Tag struct {
	ObjectHash string
	Type       string
	Tag        string
	Tagger     string
	Message    string
}

func ParseTag(data []byte) *Tag {
	t := &Tag{}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "object ") {
			t.ObjectHash = strings.TrimPrefix(line, "object ")
		} else if strings.HasPrefix(line, "type ") {
			t.Type = strings.TrimPrefix(line, "type ")
		} else if strings.HasPrefix(line, "tag ") {
			t.Tag = strings.TrimPrefix(line, "tag ")
		} else if strings.HasPrefix(line, "tagger ") {
			t.Tagger = strings.TrimPrefix(line, "tagger ")
		} else if line == "" {
			if i+1 < len(lines) {
				t.Message = strings.Join(lines[i+1:], "\n")
			}
			break
		}
	}
	return t
}
