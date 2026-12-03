package content

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

type Entry struct {
	Title  string `json:"title"`
	Path   string `json:"path"`
	Status string `json:"status"`
	Words  int    `json:"words"`
}

type Document struct {
	Entry
	Body string `json:"body"`
}

type SettingsSource interface {
	ModuleSettings(context.Context) (Settings, error)
}

type Library struct{ Settings SettingsSource }

var errDocument = errors.New("文件已移动、删除或不在扫描范围内，请刷新清单")

func openRoot(name string) (*os.Root, error) {
	if name == "" {
		return nil, errors.New("请在设置中指定文库根目录")
	}
	if strings.HasPrefix(name, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, errors.New("无法定位主目录，请填写文库的完整路径")
		}
		name = filepath.Join(home, name[2:])
	}
	if !filepath.IsAbs(name) {
		return nil, errors.New("请填写文库根目录的完整路径")
	}
	root, err := os.OpenRoot(name)
	if err != nil {
		switch {
		case errors.Is(err, fs.ErrPermission):
			return nil, errors.New("没有权限读取文库，请检查目录权限")
		case errors.Is(err, fs.ErrNotExist):
			return nil, errors.New("文库路径不存在，请在设置中重新指定")
		default:
			return nil, errors.New("无法打开文库，请确认路径是可读取的文件夹")
		}
	}
	return root, nil
}

func CheckRoot(name string) error {
	root, err := openRoot(name)
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return errors.New("没有权限读取文库目录")
	}
	defer dir.Close()
	// Reading directory entries can fail even when opening the directory succeeds.
	_, err = dir.ReadDir(1)
	if err != nil && !errors.Is(err, io.EOF) {
		return errors.New("没有权限读取文库目录")
	}
	return nil
}

func (l Library) open(ctx context.Context) (Settings, *os.Root, error) {
	s, err := l.Settings.ModuleSettings(ctx)
	if err != nil {
		return s, nil, err
	}
	root, err := s.openVault()
	return s, root, err
}

func (s Settings) openVault() (*os.Root, error) {
	if !s.Content {
		return nil, errors.New("内容模块已关闭")
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return openRoot(s.Root)
}

// Inspect each component so a link inside a mapping cannot grant access to an unmapped folder.
func realEntry(root *os.Root, name string) (fs.FileInfo, error) {
	dir := ""
	var info fs.FileInfo
	for part := range strings.SplitSeq(name, "/") {
		dir = path.Join(dir, part)
		var err error
		info, err = root.Lstat(dir)
		if err != nil {
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w（路径包含符号链接）", errDocument)
		}
	}
	return info, nil
}

func mappingFor(mappings []Mapping, name string) Mapping {
	var match Mapping
	for _, m := range mappings {
		if (name == m.Path || strings.HasPrefix(name, m.Path+"/")) && len(m.Path) > len(match.Path) {
			match = m
		}
	}
	return match
}

func statusFor(mappings []Mapping, name string) string {
	return mappingFor(mappings, name).Status
}

func wordCount(line string) int {
	words := 0
	inWord := false
	for _, r := range line {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			words++
			inWord = false
			continue
		}
		word := unicode.IsLetter(r) || unicode.IsDigit(r)
		if word && !inWord {
			words++
		}
		inWord = word
	}
	return words
}

func heading(line, previous string) string {
	hashes := len(line) - len(strings.TrimLeft(line, "#"))
	if hashes > 0 && hashes <= 6 && len(line) > hashes && (line[hashes] == ' ' || line[hashes] == '\t') {
		text := strings.TrimSpace(line[hashes:])
		if trimmed := strings.TrimRight(text, "#"); strings.HasSuffix(trimmed, " ") {
			return strings.TrimSpace(trimmed)
		}
		return text
	}
	if line != "" && (strings.Trim(line, "=") == "" || strings.Trim(line, "-") == "") {
		return previous
	}
	return ""
}

func describe(name, status string, source io.Reader) (Entry, error) {
	entry := Entry{Path: name, Status: status}
	lines := bufio.NewReader(source)
	var fence, previous string
	first, frontmatter := true, false
	for {
		line, err := lines.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return Entry{}, fmt.Errorf("无法读取 %s", name)
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		switch {
		case first && line == "---":
			frontmatter = true
		case frontmatter && (line == "---" || line == "..."):
			// A leading horizontal rule is ordinary Markdown unless a closing delimiter exists.
			frontmatter = false
			entry.Title, entry.Words, previous, fence = "", 0, "", ""
		default:
			entry.Words += wordCount(line)
			if entry.Title == "" {
				switch {
				case fence != "":
					if strings.HasPrefix(line, fence) && strings.Trim(line, fence[:1]) == "" {
						fence = ""
					}
				case strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~"):
					fence = line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
				default:
					entry.Title = heading(line, previous)
					previous = line
				}
			}
		}
		first = false
		if err != nil {
			break
		}
	}
	if entry.Title == "" {
		entry.Title = strings.TrimSuffix(path.Base(name), path.Ext(name))
	}
	return entry, nil
}

func openFile(root *os.Root, name string) (*os.File, error) {
	info, err := realEntry(root, name)
	if errors.Is(err, errDocument) {
		return nil, err
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, errDocument
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, fmt.Errorf("无法读取 %s，请检查文件和权限", name)
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil, errDocument
	}
	return f, nil
}

func readFile(root *os.Root, name string) ([]byte, error) {
	f, err := openFile(root, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("无法读取 %s，请检查文件权限", name)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s 超过预览大小限制（%d MiB）", name, limit>>20)
	}
	return data, nil
}

func excludedDirectory(name string) bool {
	return excluded(name) || strings.HasPrefix(path.Base(name), "_")
}

func article(name string) bool {
	return validPath(name) && !excluded(name) && strings.EqualFold(path.Ext(name), ".md")
}

func (l Library) List(ctx context.Context) ([]Entry, error) {
	s, root, err := l.open(ctx)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries := []Entry{}
	err = walkArticles(ctx, root, s.Mappings, func(name string) error {
		f, err := openFile(root, name)
		if err != nil {
			return err
		}
		entry, err := describe(name, statusFor(s.Mappings, name), f)
		f.Close()
		if err != nil {
			return err
		}
		entries = append(entries, entry)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	return entries, nil
}

func walkArticles(ctx context.Context, root *os.Root, mappings []Mapping, visit func(string) error) error {
	// Different spellings on a case-insensitive filesystem and hard links can name one file.
	type stamp struct{ size, modified int64 }
	seen := map[stamp][]fs.FileInfo{}
	for _, m := range mappings {
		if _, err := realEntry(root, m.Path); errors.Is(err, fs.ErrNotExist) || errors.Is(err, errDocument) {
			continue
		} else if err != nil {
			return fmt.Errorf("无法访问映射 %s，请检查路径和权限", m.Path)
		}
		err := fs.WalkDir(root.FS(), m.Path, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return fmt.Errorf("无法扫描 %s，请刷新或检查目录权限", name)
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if d.IsDir() {
				if excludedDirectory(name) {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() || !article(name) {
				return nil
			}
			info, err := d.Info()
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("无法读取 %s 的文件信息", name)
			}
			key := stamp{info.Size(), info.ModTime().UnixNano()}
			if slices.ContainsFunc(seen[key], func(old fs.FileInfo) bool { return os.SameFile(old, info) }) {
				return nil
			}
			if err := visit(name); err != nil {
				if errors.Is(err, errDocument) {
					return nil
				}
				return err
			}
			seen[key] = append(seen[key], info)
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (l Library) Read(ctx context.Context, name string) (Document, error) {
	s, root, err := l.open(ctx)
	if err != nil {
		return Document{}, err
	}
	defer root.Close()
	status := statusFor(s.Mappings, name)
	if !article(name) || status == "" {
		return Document{}, errDocument
	}
	data, err := readFile(root, name)
	if err != nil {
		return Document{}, err
	}
	body := string(data)
	entry, err := describe(name, status, strings.NewReader(body))
	return Document{Entry: entry, Body: body}, err
}

// Image serves only local raster images, relative to an existing mapped article.
func (l Library) Image(ctx context.Context, articlePath, ref string) (string, error) {
	s, root, err := l.open(ctx)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if !article(articlePath) || statusFor(s.Mappings, articlePath) == "" {
		return "", errDocument
	}
	if ref == "" || strings.HasPrefix(ref, "/") || strings.ContainsAny(ref, ":\\\x00") {
		return "", errors.New("仅支持文库内的图片路径")
	}
	body, err := readFile(root, articlePath)
	if err != nil {
		return "", err
	}
	if !referencesImage(string(body), ref) {
		return "", errors.New("当前文章没有引用这张图片")
	}
	name := path.Join(path.Dir(articlePath), ref)
	// Obsidian embeds can also use a vault-relative path.
	if validPath(ref) && !hidden(ref) && validPath(name) && !hidden(name) {
		if _, err := realEntry(root, name); errors.Is(err, fs.ErrNotExist) {
			name = ref
		}
	}
	if !validPath(name) || hidden(name) {
		return "", errors.New("图片不在可预览范围内")
	}
	if statusFor(s.Mappings, path.Dir(name)) == "" {
		return "", errors.New("图片不在配置的扫描目录内")
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
	default:
		return "", errors.New("图片格式不支持")
	}
	data, err := readFile(root, name)
	if err != nil {
		return "", err
	}
	mime := http.DetectContentType(data)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
	default:
		return "", errors.New("无法识别图片格式")
	}
}
