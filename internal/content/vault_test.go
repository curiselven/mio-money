package content

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type fixtureSettings struct{ Settings }

func (s *fixtureSettings) ModuleSettings(context.Context) (Settings, error) { return s.Settings, nil }

func fixture(t *testing.T) (Library, *fixtureSettings) {
	t.Helper()
	s := &fixtureSettings{Defaults()}
	s.Content = true
	s.Root = t.TempDir()
	return Library{s}, s
}

func put(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := fs.WalkDir(os.DirFS(root), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		var data []byte
		if info.Mode().IsRegular() {
			data, err = os.ReadFile(filepath.Join(root, name))
		}
		result[name] = fmt.Sprintf("%v %v %x", info.Mode(), info.ModTime(), sha256.Sum256(data))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// 防止扫描或预览写入文库、误列附件、漏显映射内的插图或无标题条目，或按正文标记改变看板状态。
func TestReadOnlyCatalog(t *testing.T) {
	lib, s := fixture(t)
	source := "---\nstatus: published\n---\n# 纸舟\n小河"
	put(t, s.Root, "wechat/topics/river.md", source)
	put(t, s.Root, "x/drafts/无标题.md", "待补正文")
	put(t, s.Root, "wechat/published/boat.md", "船帆\n====")
	put(t, s.Root, "knowledge/raw/notes.md", "# 素材\n![色块](<assets/paper%20tile.png>)")
	put(t, s.Root, "knowledge/raw/assets/paper tile.png", "\x89PNG\r\n\x1a\n")
	put(t, s.Root, "knowledge/raw/assets/guide.md", "# 附件说明")
	put(t, s.Root, "x/inbox.md", "# 片段\n![[knowledge/raw/assets/paper tile.png|示例色块]]")
	put(t, s.Root, "knowledge/inbox/card.md", "# 卡片")
	for _, name := range []string{"shared/private.md", "wechat/briefs/brief.md", "x/ledger/record.md", "wechat/topics/_backups/old.md", "wechat/topics/.obsidian/config.md", "x/drafts/README.md"} {
		put(t, s.Root, name, "跳过")
	}
	s.Mappings = append(s.Mappings, Mapping{"knowledge/raw/notes.md", "inbox"})
	before := tree(t, s.Root)
	entries, err := lib.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, e := range entries {
		counts[e.Status]++
		doc, err := lib.Read(t.Context(), e.Path)
		if err != nil || doc.Entry != e {
			t.Fatalf("preview %s: %+v %v", e.Path, doc, err)
		}
		switch e.Path {
		case "wechat/topics/river.md":
			if e.Title != "纸舟" || e.Status != "topics" || e.Words != 4 || doc.Body != source {
				t.Fatalf("mapped entry = %+v", doc)
			}
		case "x/drafts/无标题.md":
			if e.Title != "无标题" {
				t.Fatalf("fallback = %q", e.Title)
			}
		}
	}
	if !reflect.DeepEqual(counts, map[string]int{"inbox": 3, "topics": 1, "drafts": 1, "published": 1}) {
		t.Fatalf("counts = %v", counts)
	}
	image, err := lib.Image(t.Context(), "knowledge/raw/notes.md", "assets/paper tile.png")
	if err != nil || !strings.HasPrefix(image, "data:image/png;base64,") {
		t.Fatalf("image %q: %v", image, err)
	}
	embedded, err := lib.Image(t.Context(), "x/inbox.md", "knowledge/raw/assets/paper tile.png")
	if err != nil || embedded != image {
		t.Fatalf("vault-relative image: %v", err)
	}
	if !reflect.DeepEqual(before, tree(t, s.Root)) {
		t.Fatal("scan or preview changed the vault")
	}
	t.Logf("fixture: inbox=%d topics=%d drafts=%d published=%d", counts["inbox"], counts["topics"], counts["drafts"], counts["published"])
}

// 防止其他文章的插图、元数据、代码示例或普通链接给当前文章授予图片读取权限。
func TestImageRequiresBodyReference(t *testing.T) {
	lib, s := fixture(t)
	const article = "knowledge/raw/test.md"
	const ref = "assets/tile.png"
	put(t, s.Root, "knowledge/raw/"+ref, "\x89PNG\r\n\x1a\n")
	put(t, s.Root, "knowledge/raw/other.md", "![[assets/tile.png]]")
	put(t, s.Root, article, "---\ncover: ![[assets/tile.png]]\n---\n"+
		"`![[assets/tile.png]]`\n~~~~md\n~~~\n![示例](assets/tile.png)\n~~~~\n"+
		"**![[assets/tile.png]]**\n[附件](assets/tile.png)")
	if _, err := lib.Image(t.Context(), article, ref); err == nil || !strings.Contains(err.Error(), "没有引用") {
		t.Fatalf("unreferenced image: %v", err)
	}
	put(t, s.Root, "unmapped.md", "![[knowledge/raw/assets/tile.png]]")
	if _, err := lib.Image(t.Context(), "unmapped.md", "knowledge/raw/assets/tile.png"); !errors.Is(err, errDocument) {
		t.Fatalf("unmapped article: %v", err)
	}
}

// 防止名称前缀相似的目录或单篇文章映射将扫描范围扩大到相邻图片。
func TestImageRequiresMappedDirectory(t *testing.T) {
	lib, s := fixture(t)
	const article = "x/inbox.md"
	put(t, s.Root, article, "![[x/tile.png]]\n![[knowledge/raw-extra/tile.png]]")
	for _, ref := range []string{"x/tile.png", "knowledge/raw-extra/tile.png"} {
		put(t, s.Root, ref, "\x89PNG\r\n\x1a\n")
		if _, err := lib.Image(t.Context(), article, ref); err == nil || !strings.Contains(err.Error(), "扫描目录") {
			t.Errorf("outside mapping %q: %v", ref, err)
		}
	}
}

// 防止已经引用的图片通过文件或父目录符号链接绕开逐级路径检查。
func TestImageRejectsSymlinks(t *testing.T) {
	lib, s := fixture(t)
	const article = "knowledge/raw/test.md"
	put(t, s.Root, article, "![[alias.png]]\n![[linked/tile.png]]")
	put(t, s.Root, "knowledge/raw/assets/tile.png", "\x89PNG\r\n\x1a\n")
	for name, target := range map[string]string{"alias.png": "assets/tile.png", "linked": "assets"} {
		if err := os.Symlink(target, filepath.Join(s.Root, "knowledge/raw", name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, ref := range []string{"alias.png", "linked/tile.png"} {
		if _, err := lib.Image(t.Context(), article, ref); err == nil || !strings.Contains(err.Error(), "符号链接") {
			t.Errorf("symlink %q: %v", ref, err)
		}
	}
}

// 防止重叠映射或符号链接重复收录同一文件，以及扫描、正文或图片读取越出映射和文库。
func TestMappingBoundaries(t *testing.T) {
	lib, s := fixture(t)
	outside := t.TempDir()
	put(t, outside, "outside.md", "# 外部")
	put(t, s.Root, "x/topics/real.md", "# 条目")
	put(t, s.Root, "shared/hidden.md", "# 未映射")
	for alias, target := range map[string]string{"x/topics/out.md": filepath.Join(outside, "outside.md"), "x/topics/alias.md": "real.md", "x/topics/link": "../../shared", "x/topics/image.png": filepath.Join(outside, "outside.md")} {
		if err := os.Symlink(target, filepath.Join(s.Root, alias)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(s.Root, "x/topics/real.md"), filepath.Join(s.Root, "x/topics/z-hardlink.md")); err != nil {
		t.Fatal(err)
	}
	s.Mappings = append(s.Mappings, Mapping{"x/topics/real.md", "topics"}, Mapping{"x/topics/link/hidden.md", "drafts"})
	rows, err := lib.List(t.Context())
	if err != nil || len(rows) != 1 || rows[0].Path != "x/topics/real.md" {
		t.Fatalf("entries %+v: %v", rows, err)
	}
	for _, name := range []string{"../outside.md", "x/topics/../../shared/hidden.md", "x/topics/out.md", "x/topics/link/hidden.md", "shared/hidden.md"} {
		if _, err := lib.Read(t.Context(), name); err == nil {
			t.Errorf("read %q", name)
		}
	}
	for _, name := range []string{"../../../outside.png", "image.png", "https://example.invalid/file.png", "real.md"} {
		if _, err := lib.Image(t.Context(), "x/topics/real.md", name); err == nil {
			t.Errorf("image %q", name)
		}
	}
}

// 防止外部编辑、删除或修改映射后，旧正文和旧状态仍出现在预览与清单里。
func TestExternalEditsAndRemapping(t *testing.T) {
	lib, s := fixture(t)
	name := "writing/item.md"
	s.Mappings = []Mapping{{"writing", "drafts"}}
	put(t, s.Root, name, "# 初稿")
	if rows, err := lib.List(t.Context()); err != nil || len(rows) != 1 || rows[0].Status != "drafts" {
		t.Fatalf("initial %+v %v", rows, err)
	}
	put(t, s.Root, name, "# 定稿")
	s.Mappings[0].Status = "published"
	if doc, err := lib.Read(t.Context(), name); err != nil || doc.Title != "定稿" || doc.Status != "published" {
		t.Fatalf("edit %+v %v", doc, err)
	}
	if err := os.Remove(filepath.Join(s.Root, name)); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Read(t.Context(), name); err == nil {
		t.Fatal("deleted article is readable")
	}
	if rows, err := lib.List(t.Context()); err != nil || len(rows) != 0 {
		t.Fatalf("after deletion %+v %v", rows, err)
	}
}

// 防止无效文库、无权限目录或可逃出映射的路径被接受。
func TestInvalidSettings(t *testing.T) {
	lib, s := fixture(t)
	root := s.Root
	put(t, root, "file.md", "# 资料")
	for _, path := range []string{"", filepath.Join(root, "missing"), filepath.Join(root, "file.md")} {
		s.Root = path
		if CheckRoot(path) == nil {
			t.Errorf("accepted root %q", path)
		}
		if _, err := lib.List(t.Context()); err == nil {
			t.Errorf("listed root %q", path)
		}
	}
	if err := os.Chmod(root, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(root, 0700) })
	if os.Geteuid() != 0 && CheckRoot(root) == nil {
		t.Error("accepted unreadable root")
	}
	for _, name := range []string{".", "../elsewhere", "/tmp", "shared", "wechat/system/sub", "x/.git", "x/_cleanup-manifests"} {
		s.Mappings = []Mapping{{name, "inbox"}}
		if s.Validate() == nil {
			t.Errorf("accepted mapping %q", name)
		}
	}
}
