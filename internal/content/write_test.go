package content

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"
	"unicode/utf8"
)

// 防止覆盖在 Obsidian 刚改的内容，即使外部编辑器保留了时间戳或只改了时间戳。
func TestSaveChecksHashAndTime(t *testing.T) {
	_, src := fixture(t)
	s := src.Settings
	name := "wechat/drafts/boat.md"
	disk := filepath.Join(s.Root, name)
	for _, byHash := range []bool{true, false} {
		put(t, s.Root, name, "纸舟")
		edit, err := s.OpenEdit(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		stamp, err := time.Parse(time.RFC3339Nano, edit.Modified)
		if err != nil {
			t.Fatal(err)
		}
		want := "纸舟"
		if byHash {
			want = "纸桥"
			put(t, s.Root, name, want)
		} else {
			stamp = stamp.Add(time.Second)
		}
		if err := os.Chtimes(disk, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		if err := s.Save(t.Context(), name, "风车", edit.Revision); !errors.Is(err, ErrConflict) {
			t.Fatalf("conflict: %v", err)
		}
		data, err := os.ReadFile(disk)
		if err != nil || string(data) != want {
			t.Fatalf("overwritten: %q %v", data, err)
		}
	}
}

// 防止写到一半留下损坏或半截文件，并确保 BOM、换行、权限和 frontmatter 能原样往返。
func TestAtomicMarkdown(t *testing.T) {
	lib, src := fixture(t)
	name := "x/inbox.md"
	disk := filepath.Join(src.Root, name)
	for _, format := range []struct{ bom, nl string }{{"", "\n"}, {"\ufeff", "\r\n"}} {
		body := "---\nshelf: A\n---\n# 纸舟\n"
		encode := func(text string) string { return format.bom + strings.ReplaceAll(text, "\n", format.nl) }
		put(t, src.Root, name, encode(body))
		if err := os.Chmod(disk, 0640); err != nil {
			t.Fatal(err)
		}
		edit, err := src.OpenEdit(t.Context(), name)
		if err != nil || edit.Body != body {
			t.Fatal(edit, err)
		}
		if format.nl == "\r\n" {
			if _, err := src.PlanUpdate(t.Context(), name, strings.Repeat("\n", MaxBody/2)); !errors.Is(err, errSize) {
				t.Fatalf("encoded size: %v", err)
			}
		}
		next := body + "试航\n"
		if err := src.Save(t.Context(), name, next, edit.Revision); err != nil {
			t.Fatal(err)
		}
		dir, err := os.OpenRoot(filepath.Dir(disk))
		if err != nil {
			t.Fatal(err)
		}
		info, err := dir.Stat("inbox.md")
		if err != nil || info.Mode().Perm() != 0640 {
			t.Fatal(info, err)
		}
		stop := errors.New("模拟写入中断")
		if err := atomicWrite(dir, "inbox.md", io.MultiReader(strings.NewReader("半截"), iotest.ErrReader(stop)), info, func() error { return nil }); !errors.Is(err, stop) {
			t.Fatal(err)
		}
		dir.Close()
		data, err := os.ReadFile(disk)
		if err != nil || string(data) != encode(next) {
			t.Fatalf("file %q %v", data, err)
		}
		files, err := os.ReadDir(filepath.Dir(disk))
		if err != nil || len(files) != 1 || files[0].Name() != "inbox.md" {
			t.Fatal(files, err)
		}
		rows, err := lib.List(t.Context())
		if err != nil || len(rows) != 1 || rows[0].Title != "纸舟" || rows[0].Words != 4 {
			t.Fatal(rows, err)
		}
	}
}

// 防止桌面保存或确认提议时改掉未编辑行的换行，并校验新增行在多数和平票时的换行。
func TestSaveMixedLineEndings(t *testing.T) {
	_, src := fixture(t)
	const name = "x/inbox.md"
	for _, tc := range []struct{ original, edit, want string }{
		{"\ufeff纸\r\n叠\n舟\r\n帆\r\n岸", "纸\n桥\n叠\n船\n帆\n岸", "\ufeff纸\r\n桥\r\n叠\n船\r\n帆\r\n岸"},
		{"纸\r\n叠\n舟\n帆\r\n岸", "纸\n桥\n叠\n船\n帆\n岸\n", "纸\r\n桥\n叠\n船\n帆\r\n岸\n"},
		{"纸\n\r\n叠\n\n舟\r\n", "纸\n\n桥\n叠\n\n船", "纸\n\r\n桥\n叠\n\n船"},
		{"纸\n折\r\n折\n岸", "桥\n折\n折\n折\n船", "桥\n折\r\n折\n折\n船"},
	} {
		for _, proposal := range []bool{false, true} {
			put(t, src.Root, name, tc.original)
			if proposal {
				plan, err := src.PlanUpdate(t.Context(), name, tc.edit)
				if err != nil {
					t.Fatal(err)
				}
				if err := src.Apply(t.Context(), plan, ""); err != nil {
					t.Fatal(err)
				}
			} else {
				edit, err := src.OpenEdit(t.Context(), name)
				if err != nil {
					t.Fatal(err)
				}
				if err := src.Save(t.Context(), name, tc.edit, edit.Revision); err != nil {
					t.Fatal(err)
				}
			}
			got, err := os.ReadFile(filepath.Join(src.Root, name))
			if err != nil || string(got) != tc.want {
				t.Fatalf("proposal=%t: got %q, want %q (%v)", proposal, got, tc.want, err)
			}
		}
	}
}

// 防止写操作逃出文库或映射目录，包括父目录链接、隐藏路径和清单已去重的硬链接。
func TestWriteScope(t *testing.T) {
	_, src := fixture(t)
	s := src.Settings
	outside := t.TempDir()
	put(t, outside, "leaf.md", "外部")
	put(t, s.Root, "wechat/drafts/a.md", "原文")
	part := "wechat/drafts/"
	for _, link := range []struct{ name, target string }{{"file.md", filepath.Join(outside, "leaf.md")}, {"linked", outside}} {
		if err := os.Symlink(link.target, filepath.Join(s.Root, part, link.name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(s.Root, part, "a.md"), filepath.Join(s.Root, part, "z.md")); err != nil {
		t.Fatal(err)
	}
	names := []string{part + "../topics/q.md", filepath.Join(outside, "leaf.md"), part + "file.md", part + "linked/leaf.md", part + "z.md", part + "x.txt", "other/a.md", part + "_old/a.md", part + ".a.md", part + "assets/a.md", part + "x\\y.md", part + "a:b.md", part + "a\x00.md"}
	for _, name := range []string{part + "x.txt", "other/a.md", part + "_old/a.md", part + ".a.md", part + "assets/a.md"} {
		put(t, s.Root, name, "原文")
	}
	before, external := tree(t, s.Root), tree(t, outside)
	edit, err := s.OpenEdit(t.Context(), part+"a.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := s.Save(t.Context(), name, "替换", edit.Revision); err == nil {
			t.Fatalf("saved %q", name)
		}
		if _, err := s.PlanCreate(CreateInput{Status: "drafts", Title: "纸舟", Dir: name}); err == nil {
			t.Fatalf("create in %q", name)
		}
	}
	if !maps.Equal(before, tree(t, s.Root)) || !maps.Equal(external, tree(t, outside)) {
		t.Fatal("file tree changed")
	}
}

// 防止新建覆盖已有文章、向单文件收集箱追加文字，或在缺失目录自动建树。
func TestCreateScopeAndCollision(t *testing.T) {
	_, src := fixture(t)
	s := src.Settings
	put(t, s.Root, "x/inbox.md", "随记")
	if _, err := s.PlanCreate(CreateInput{Status: "inbox", Title: "纸桥"}); err == nil || err.Error() != "请先在设置里为收集箱配置一个目录" {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Root, "knowledge")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	for _, dir := range []string{"knowledge/inbox", "knowledge/raw", "wechat/published"} {
		if err := os.MkdirAll(filepath.Join(s.Root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	dirs, err := s.Directories("inbox")
	if err != nil || !slices.Equal(dirs, []string{"knowledge/inbox", "knowledge/raw"}) {
		t.Fatal(dirs, err)
	}
	p, err := s.PlanCreate(CreateInput{Status: "inbox", Title: "纸舟", Body: "折一个角"})
	if err != nil || path.Dir(p.Path) != dirs[0] {
		t.Fatal(p, err)
	}
	if err := s.Apply(t.Context(), p, ""); err != nil {
		t.Fatal(err)
	}
	p.After = "覆盖"
	if err := s.Apply(t.Context(), p, ""); !errors.Is(err, errExists) {
		t.Fatal(err)
	}
	doc, err := (Library{src}).Read(t.Context(), p.Path)
	if err != nil || doc.Body != "折一个角" {
		t.Fatal(doc, err)
	}
	s.Mappings = append(s.Mappings, Mapping{Path: p.Path, Status: "published"})
	if err := s.Apply(t.Context(), p, ""); err == nil {
		t.Fatal("overrode more specific mapping")
	}
	if _, err := s.PlanCreate(CreateInput{Status: "published", Title: "纸舟"}); err == nil {
		t.Fatal("created published")
	}
}

// 防止文件名清洗不严导致写到意外位置，截断时也不能切开中文字符。
func TestFilename(t *testing.T) {
	name := filename("../纸/舟\\:\x00\n"+strings.Repeat("帆", 100), time.Date(2026, 12, 3, 8, 9, 10, 0, time.UTC))
	if !strings.HasPrefix(name, "20261203-080910-纸舟") || !strings.HasSuffix(name, ".md") || strings.ContainsAny(name, "/\\:\x00\n") || len(name) > 91 || !utf8.ValidString(name) {
		t.Fatal(name)
	}
}
