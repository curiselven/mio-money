package content

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
)

type Mapping struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

type Settings struct {
	Assets   bool      `json:"assets"`
	Content  bool      `json:"content"`
	Root     string    `json:"root"`
	Mappings []Mapping `json:"mappings"`
}

func Defaults() Settings {
	return Settings{Assets: true, Mappings: []Mapping{
		{"knowledge/inbox", "inbox"}, {"knowledge/raw", "inbox"}, {"x/inbox.md", "inbox"},
		{"wechat/topics", "topics"}, {"wechat/drafts", "drafts"}, {"wechat/published", "published"},
		{"x/topics", "topics"}, {"x/drafts", "drafts"}, {"x/published", "published"},
	}}
}

func (s Settings) Validate() error {
	if !s.Assets && !s.Content {
		return errors.New("请至少开启一个模块")
	}
	seen := map[string]string{}
	for _, m := range s.Mappings {
		switch m.Status {
		case "inbox", "topics", "drafts", "published":
		default:
			return errors.New("请选择收集箱、选题、草稿或已发")
		}
		if !validPath(m.Path) || excluded(m.Path) {
			return fmt.Errorf("扫描路径 %q 不可用，请填写文库内的相对目录或 Markdown 文件", m.Path)
		}
		if status, ok := seen[m.Path]; ok && status != m.Status {
			return fmt.Errorf("扫描路径 %q 只能对应一种状态", m.Path)
		}
		seen[m.Path] = m.Status
	}
	return nil
}

func validPath(name string) bool {
	return name != "." && fs.ValidPath(name) && filepath.IsLocal(filepath.FromSlash(name)) && !strings.ContainsAny(name, "\\:\x00")
}

func hidden(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

func excluded(name string) bool {
	name = strings.ToLower(name)
	if hidden(name) || path.Base(name) == "readme.md" {
		return true
	}
	for part := range strings.SplitSeq(path.Dir(name), "/") {
		if strings.HasPrefix(part, "_") || part == "assets" {
			return true
		}
	}
	if base := path.Base(name); base == "assets" || (strings.HasPrefix(base, "_") && path.Ext(base) != ".md") {
		return true
	}
	for _, dir := range []string{"shared", "wechat/briefs", "wechat/materials", "wechat/plans", "wechat/system", "wechat/analytics", "wechat/playbooks", "x/system", "x/ledger"} {
		if name == dir || strings.HasPrefix(name, dir+"/") {
			return true
		}
	}
	return false
}
