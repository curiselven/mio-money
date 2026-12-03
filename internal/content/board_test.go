//go:build darwin || linux

package content

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func cardAt(t *testing.T, lib Library, name string) BoardCard {
	t.Helper()
	cards, err := lib.Board(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, card := range cards {
		if card.Path == name {
			return card
		}
	}
	t.Fatalf("看板缺少 %s", name)
	return BoardCard{}
}

// 防止三列互移时跨平台、丢掉子目录、套用默认目录名或改写正文。
func TestBoardMoves(t *testing.T) {
	lib, s := fixture(t)
	const body = "\ufeff# 纸舟\r\n\r\n试航\n"
	const suffix = "/系列/试航/纸舟.md"
	s.Mappings = nil
	dirs := map[string]string{"topics": "构想", "drafts": "在写", "published": "归档"}
	for _, platform := range []string{"wechat", "x"} {
		for key, dir := range dirs {
			s.Mappings = append(s.Mappings, Mapping{platform + "/" + dir, key})
		}
		put(t, s.Root, platform+"/构想"+suffix, body)
	}
	for _, platform := range []string{"wechat", "x"} {
		name := platform + "/构想" + suffix
		original, err := os.Stat(filepath.Join(s.Root, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, status := range []string{"drafts", "topics", "published", "drafts", "published", "topics"} {
			card := cardAt(t, lib, name)
			dest := platform + "/" + dirs[status] + suffix
			got, err := s.Move(t.Context(), name, status, card.Targets[status].Path, card.Revision)
			if err != nil || got != dest {
				t.Fatalf("%s -> %s: %s %v", name, dest, got, err)
			}
			if _, err := os.Stat(filepath.Join(s.Root, name)); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("源文件仍在 %s (%v)", name, err)
			}
			info, err := os.Stat(filepath.Join(s.Root, dest))
			if err != nil || !os.SameFile(original, info) || !original.ModTime().Equal(info.ModTime()) {
				t.Fatalf("没有原样移动 %s: %v", dest, err)
			}
			if bytes, err := os.ReadFile(filepath.Join(s.Root, dest)); err != nil || string(bytes) != body {
				t.Fatalf("正文变了 %s", dest)
			}
			name = dest
		}
	}
}

// 防止缺失、单文件、歧义或重叠映射让卡片落入其他平台或错误的状态。
func TestBoardMappingScope(t *testing.T) {
	lib, s := fixture(t)
	const name = "x/topics/系列/card.md"
	put(t, s.Root, name, "# 卡片")
	card := cardAt(t, lib, name)
	s.Mappings = slices.DeleteFunc(s.Mappings, func(m Mapping) bool { return m.Path == "x/drafts" })
	put(t, s.Root, "x/单篇.md", "# 单篇")
	s.Mappings = append(s.Mappings, Mapping{"x/单篇.md", "drafts"})
	check := func(reason string) {
		t.Helper()
		target := cardAt(t, lib, name).Targets["drafts"]
		if target.Path != "" || !strings.Contains(target.Reason, reason) {
			t.Fatalf("%+v", target)
		}
		if _, err := s.Move(t.Context(), name, "drafts", "wechat/drafts/系列/card.md", card.Revision); err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("移动错误 %v", err)
		}
	}
	check("还没配置草稿目录")
	s.Mappings = append(s.Mappings, Mapping{"x/写作", "drafts"}, Mapping{"x/在写", "drafts"})
	check("多个草稿目录")
	s.Mappings = append(s.Mappings[:len(s.Mappings)-1], Mapping{"x/写作/系列", "inbox"})
	check("其他映射")
	s.Mappings = []Mapping{{"x", "topics"}, {"wechat", "drafts"}}
	check("没有平台前缀")
}

// 防止同名竞争覆盖胜出的文章，两个不同来源同时放下也只能有一次成功。
func TestBoardCollision(t *testing.T) {
	lib, s := fixture(t)
	const dest = "x/drafts/card.md"
	names := []string{"x/topics/card.md", "x/published/card.md"}
	for _, name := range names {
		put(t, s.Root, name, name)
	}
	result := make(chan error, 2)
	cards := []BoardCard{cardAt(t, lib, names[0]), cardAt(t, lib, names[1])}
	for _, card := range cards {
		go func() {
			_, err := s.Move(t.Context(), card.Path, "drafts", dest, card.Revision)
			result <- err
		}()
	}
	var wins int
	for range cards {
		if err := <-result; err == nil {
			wins++
		} else if !strings.Contains(err.Error(), "目标文件夹已有同名文件") {
			t.Fatalf("同名错误 %v", err)
		}
	}
	data, err := os.ReadFile(filepath.Join(s.Root, dest))
	if wins != 1 || err != nil || !slices.Contains(names, string(data)) {
		t.Fatalf("wins=%d, target=%q, err=%v", wins, data, err)
	}
	for _, name := range names {
		if name != string(data) {
			body, err := os.ReadFile(filepath.Join(s.Root, name))
			if err != nil || string(body) != name {
				t.Fatal("另一篇文章丢失", err)
			}
		}
	}
}

// 防止陈旧看板移动已被删除或外部编辑的文件，即使编辑者恢复了原修改时间。
func TestBoardStaleCard(t *testing.T) {
	lib, s := fixture(t)
	const name = "wechat/topics/boat.md"
	put(t, s.Root, name, "初稿")
	card := cardAt(t, lib, name)
	filename := filepath.Join(s.Root, name)
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	put(t, s.Root, name, "终稿")
	if err := os.Chtimes(filename, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	move := func() error {
		_, err := s.Move(t.Context(), name, "drafts", card.Targets["drafts"].Path, card.Revision)
		return err
	}
	if err := move(); err == nil || !strings.Contains(err.Error(), "修改") {
		t.Fatal(err)
	}
	if err := os.Remove(filename); err != nil {
		t.Fatal(err)
	}
	if err := move(); err == nil || !strings.Contains(err.Error(), "刷新") {
		t.Fatal(err)
	}
}

// 防止通过伪造路径、链接、关闭模块或过期的映射将文件移出允许的目录。
func TestBoardMoveBoundaries(t *testing.T) {
	const name = "x/topics/系列/card.md"
	const dest = "x/drafts/系列/card.md"
	for _, tc := range []string{"源符号链接", "源目录链接", "硬链接", "目标目录链接", "目标子目录链接", "目标文件链接", "穿越", "非 Markdown", "收集箱", "伪造目标", "映射变化", "文库变化", "关闭模块"} {
		t.Run(tc, func(t *testing.T) {
			lib, s := fixture(t)
			put(t, s.Root, name, "# 原文")
			card := cardAt(t, lib, name)
			outside := t.TempDir()
			put(t, outside, "原文.md", "# 外部")
			link := func(target, alias string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(filepath.Join(s.Root, alias)), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, filepath.Join(s.Root, alias)); err != nil {
					t.Fatal(err)
				}
			}
			src, target := name, dest
			switch tc {
			case "源符号链接":
				src, target = "x/topics/系列/alias.md", "x/drafts/系列/alias.md"
				link("card.md", src)
			case "源目录链接":
				src, target = "x/topics/alias/card.md", "x/drafts/alias/card.md"
				link("系列", path.Dir(src))
			case "硬链接":
				if err := os.Link(filepath.Join(s.Root, src), filepath.Join(outside, "别名.md")); err != nil {
					t.Fatal(err)
				}
			case "目标目录链接":
				link(outside, "x/drafts")
			case "目标子目录链接":
				link(outside, "x/drafts/系列")
			case "目标文件链接":
				link(filepath.Join(outside, "原文.md"), dest)
			case "穿越":
				src = "x/topics/../topics/系列/card.md"
			case "非 Markdown":
				src, target = "x/topics/系列/card.txt", "x/drafts/系列/card.txt"
				put(t, s.Root, src, "# 原文")
			case "收集箱":
				src = "x/inbox.md"
				put(t, s.Root, src, "# 原文")
			case "伪造目标":
				target = "wechat/drafts/系列/card.md"
			case "映射变化":
				s.Mappings = append(s.Mappings, Mapping{"x/topics/系列", "inbox"})
			case "文库变化":
				s.Root = t.TempDir()
				put(t, s.Root, name, "# 原文")
			case "关闭模块":
				s.Content = false
			}
			before, other := tree(t, s.Root), tree(t, outside)
			if _, err := s.Move(t.Context(), src, "drafts", target, card.Revision); err == nil {
				t.Fatal("接受了无效移动")
			}
			if !maps.Equal(before, tree(t, s.Root)) || !maps.Equal(other, tree(t, outside)) {
				t.Fatal("拒绝移动却修改了目录或文件")
			}
		})
	}
}
