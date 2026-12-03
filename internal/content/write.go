package content

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxBody = 1 << 20

var (
	ErrConflict = errors.New("文件已在别处被修改，未覆盖")
	errSize     = errors.New("Markdown 正文超过 1 MiB 上限")
	errEncoding = errors.New("仅支持 UTF-8 Markdown 文本")
	errExists   = errors.New("目标文件已存在，请换一个标题重新提交或丢弃提议")
)

type Revision struct {
	Hash     string `json:"hash"`
	Modified string `json:"modified"` // Nanosecond precision must survive the JavaScript bridge.
	Vault    string `json:"vault"`
}

type Edit struct {
	Revision
	Body string `json:"body"`
}

type CreateInput struct {
	Status string `json:"status"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Dir    string `json:"dir,omitempty"`
}

type WritePlan struct {
	Path, Status, Vault, Hash, Before, After string
}

func digest(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

func checkBody(body string) error {
	if len(body) > MaxBody {
		return errSize
	}
	if !utf8.ValidString(body) || strings.ContainsRune(body, 0) {
		return errEncoding
	}
	return nil
}

// Opening the configured path for reading historically follows a root symlink.
// Writes also verify the selected directory itself before publishing.
func sameVault(root *os.Root) bool {
	named, err := os.Lstat(filepath.Clean(root.Name()))
	if err != nil || !named.IsDir() {
		return false
	}
	opened, err := root.Stat(".")
	return err == nil && os.SameFile(named, opened)
}

func (s Settings) openWriteRoot() (*os.Root, error) {
	root, err := s.openVault()
	if err != nil {
		return nil, err
	}
	if !sameVault(root) {
		root.Close()
		return nil, errors.New("文库根目录已变化或是符号链接，请检查设置")
	}
	return root, nil
}

func listed(ctx context.Context, root *os.Root, mappings []Mapping, name string) error {
	if !article(name) || statusFor(mappings, name) == "" {
		return errDocument
	}
	found := errors.New("found article")
	err := walkArticles(ctx, root, mappings, func(candidate string) error {
		if candidate == name {
			return found
		}
		return nil
	})
	if errors.Is(err, found) {
		return nil
	}
	if err != nil {
		return err
	}
	return errDocument
}

func readRevision(root *os.Root, name string) (string, fs.FileInfo, error) {
	f, err := openFile(root, name)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", nil, err
	}
	if info.Size() > MaxBody {
		return "", nil, errSize
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxBody+1))
	if err != nil {
		return "", nil, err
	}
	after, err := f.Stat()
	if err != nil {
		return "", nil, err
	}
	if after.Size() != int64(len(data)) || !info.ModTime().Equal(after.ModTime()) {
		return "", nil, ErrConflict
	}
	raw := string(data)
	return raw, info, checkBody(raw)
}

func plain(raw string) string {
	return strings.ReplaceAll(strings.TrimPrefix(raw, "\ufeff"), "\r\n", "\n")
}

func formatLike(body, original string) (string, error) {
	data := plain(body)
	if crlf := strings.Count(original, "\r\n"); crlf > 0 {
		lf := strings.Count(original, "\n") - crlf
		if lf == 0 {
			data = strings.ReplaceAll(data, "\n", "\r\n")
		} else {
			data = mixedEndings(data, strings.TrimPrefix(original, "\ufeff"), crlf > lf)
		}
	}
	if strings.HasPrefix(original, "\ufeff") {
		data = "\ufeff" + data
	}
	return data, checkBody(data)
}

func mixedEndings(body, original string, majorityCRLF bool) string {
	originalLines := strings.Split(original, "\n")
	lines := strings.Split(body, "\n")
	// 最后一段没有换行符，不参与匹配。
	before := originalLines[:len(originalLines)-1]
	after := lines[:len(lines)-1]
	positions := make(map[string][]int)
	for j, raw := range before {
		line := strings.TrimSuffix(raw, "\r")
		positions[line] = append(positions[line], j)
	}
	count := make(map[string]int)
	for _, line := range after {
		count[line]++
	}
	used, matched := make([]bool, len(before)), make([]bool, len(after))
	// 从首尾和两边都唯一的行向相邻行匹配，使重复的空行沿用所在段落的换行。
	matchRun := func(i, j, step int) {
		for i >= 0 && i < len(after) && j >= 0 && j < len(before) &&
			!matched[i] && !used[j] && after[i] == strings.TrimSuffix(before[j], "\r") {
			after[i] = before[j]
			matched[i], used[j] = true, true
			i += step
			j += step
		}
	}
	matchRun(0, 0, 1)
	if lines[len(after)] == originalLines[len(before)] {
		matchRun(len(after)-1, len(before)-1, -1)
	}
	for i, line := range after {
		if matched[i] || count[line] != 1 || len(positions[line]) != 1 {
			continue
		}
		j := positions[line][0]
		matchRun(i, j, 1)
		matchRun(i-1, j-1, -1)
	}
	// 剩下的同文行按原次序消耗，每个原换行只复用一次。
	for i, line := range after {
		if matched[i] {
			continue
		}
		rows := positions[line]
		for len(rows) > 0 && used[rows[0]] {
			rows = rows[1:]
		}
		if len(rows) > 0 {
			after[i] = before[rows[0]]
			positions[line] = rows[1:]
		} else {
			delete(positions, line)
			if majorityCRLF {
				after[i] += "\r"
			}
		}
	}
	return strings.Join(lines, "\n")
}

func (s Settings) editSource(ctx context.Context, name string) (Edit, error) {
	root, err := s.openWriteRoot()
	if err != nil {
		return Edit{}, err
	}
	defer root.Close()
	if err := listed(ctx, root, s.Mappings, name); err != nil {
		return Edit{}, err
	}
	raw, info, err := readRevision(root, name)
	if err != nil {
		return Edit{}, err
	}
	return Edit{Revision{digest(raw), info.ModTime().UTC().Format(time.RFC3339Nano), digest(s.Root)}, raw}, nil
}

func (s Settings) OpenEdit(ctx context.Context, name string) (Edit, error) {
	edit, err := s.editSource(ctx, name)
	edit.Body = plain(edit.Body)
	return edit, err
}

func (s Settings) PlanUpdate(ctx context.Context, name, body string) (WritePlan, error) {
	if err := checkBody(body); err != nil {
		return WritePlan{}, err
	}
	edit, err := s.editSource(ctx, name)
	if err != nil {
		return WritePlan{}, err
	}
	formatted, err := formatLike(body, edit.Body)
	if err != nil {
		return WritePlan{}, err
	}
	return WritePlan{Path: name, Status: statusFor(s.Mappings, name), Vault: edit.Vault, Hash: edit.Hash, Before: plain(edit.Body), After: plain(formatted)}, nil
}

func filename(title string, now time.Time) string {
	var short strings.Builder
	for _, r := range strings.TrimSpace(title) {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			continue
		}
		if short.Len()+utf8.RuneLen(r) > 72 {
			break
		}
		short.WriteRune(r)
	}
	slug := strings.Trim(short.String(), " .")
	if slug == "" {
		slug = "随记"
	}
	return now.Format("20060102-150405") + "-" + slug + ".md"
}

func directories(root *os.Root, mappings []Mapping, status string) ([]string, error) {
	labels := map[string]string{"inbox": "收集箱", "topics": "选题", "drafts": "草稿"}
	if labels[status] == "" {
		return nil, errors.New("新建状态仅支持 inbox、topics 和 drafts")
	}
	var dirs []string
	for _, m := range mappings {
		if m.Status != status || slices.Contains(dirs, m.Path) {
			continue
		}
		info, err := realEntry(root, m.Path)
		if err == nil && info.IsDir() && !excludedDirectory(m.Path) {
			dirs = append(dirs, m.Path)
		}
	}
	if len(dirs) == 0 {
		return nil, fmt.Errorf("请先在设置里为%s配置一个目录", labels[status])
	}
	return dirs, nil
}

func (s Settings) Directories(status string) ([]string, error) {
	root, err := s.openWriteRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return directories(root, s.Mappings, status)
}

func (s Settings) PlanCreate(in CreateInput) (WritePlan, error) {
	if err := checkBody(in.Body); err != nil {
		return WritePlan{}, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return WritePlan{}, errors.New("请填写标题或随记")
	}
	if len(in.Title) > MaxBody {
		return WritePlan{}, errSize
	}
	root, err := s.openWriteRoot()
	if err != nil {
		return WritePlan{}, err
	}
	defer root.Close()
	dirs, err := directories(root, s.Mappings, in.Status)
	if err != nil {
		return WritePlan{}, err
	}
	dir := in.Dir
	if dir == "" {
		dir = dirs[0]
	}
	if !slices.Contains(dirs, dir) {
		return WritePlan{}, errors.New("请选择该状态已配置的目录")
	}
	target := path.Join(dir, filename(in.Title, time.Now()))
	body := in.Body
	if in.Status != "inbox" || body == "" {
		body = "# " + strings.TrimSpace(in.Title)
		if in.Body != "" {
			body += "\n\n" + in.Body
		}
	}
	if err := checkBody(body); err != nil {
		return WritePlan{}, err
	}
	if !article(target) || statusFor(s.Mappings, target) != in.Status {
		return WritePlan{}, errDocument
	}
	if _, err := root.Lstat(target); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			err = errExists
		}
		return WritePlan{}, err
	}
	return WritePlan{Path: target, Status: in.Status, Vault: digest(s.Root), After: body}, nil
}

// Apply revalidates the current settings and file for both desktop saves and accepted proposals.
func (s Settings) Apply(ctx context.Context, plan WritePlan, modified string) error {
	root, err := s.openWriteRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := checkBody(plan.After); err != nil {
		return err
	}
	name := plan.Path
	if plan.Vault != digest(s.Root) || !article(name) || plan.Status == "" || statusFor(s.Mappings, name) != plan.Status {
		return errDocument
	}
	parent, base := path.Dir(name), path.Base(name)
	creating := plan.Hash == ""
	if creating {
		dirs, err := directories(root, s.Mappings, plan.Status)
		if err != nil {
			return err
		}
		if !slices.Contains(dirs, parent) {
			return errDocument
		}
	} else if err := listed(ctx, root, s.Mappings, name); err != nil {
		if errors.Is(err, errDocument) {
			return ErrConflict
		}
		return err
	}

	parentInfo, err := realEntry(root, parent)
	if err != nil {
		return err
	}
	dir, err := root.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer dir.Close()
	pinned, err := dir.Stat(".")
	if err != nil || !os.SameFile(parentInfo, pinned) {
		return errDocument
	}

	data := plan.After
	var original fs.FileInfo
	if !creating {
		raw, info, err := readRevision(dir, base)
		if errors.Is(err, errDocument) || errors.Is(err, errSize) || errors.Is(err, errEncoding) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		if digest(raw) != plan.Hash || (modified != "" && info.ModTime().UTC().Format(time.RFC3339Nano) != modified) {
			return ErrConflict
		}
		original = info
		data, err = formatLike(data, raw)
		if err != nil {
			return err
		}
	}
	return atomicWrite(dir, base, strings.NewReader(data), original, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		live, err := realEntry(root, parent)
		if err != nil || !os.SameFile(pinned, live) || !sameVault(root) {
			return errDocument
		}
		if creating {
			return nil
		}
		raw, info, err := readRevision(dir, base)
		if err != nil {
			if errors.Is(err, errDocument) || errors.Is(err, errSize) || errors.Is(err, errEncoding) {
				return ErrConflict
			}
			return err
		}
		target, err := dir.Lstat(base)
		if err != nil || !os.SameFile(original, target) || !os.SameFile(original, info) || !target.ModTime().Equal(original.ModTime()) || target.Mode() != original.Mode() || target.Size() != original.Size() || digest(raw) != plan.Hash {
			return ErrConflict
		}
		return nil
	})
}

func atomicWrite(dir *os.Root, base string, data io.Reader, original fs.FileInfo, verify func() error) (result error) {
	tmp := ".mio-" + rand.Text()
	f, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if err := dir.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
			result = errors.Join(result, fmt.Errorf("清理临时文件失败：%w", err))
		}
	}()
	if _, err = io.Copy(f, data); err == nil && original != nil {
		err = f.Chmod(original.Mode())
	}
	if err == nil {
		err = f.Sync()
	}
	var staged fs.FileInfo
	if err == nil {
		staged, err = f.Stat()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	named, err := dir.Lstat(tmp)
	if err != nil || !os.SameFile(named, staged) {
		return errors.New("临时文件已变化，已取消写入")
	}
	if err := verify(); err != nil {
		return err
	}
	if original == nil {
		err = dir.Link(tmp, base)
		if errors.Is(err, fs.ErrExist) {
			return errExists
		}
		return err
	}
	// 外部进程仍可能在最后一次核对与 rename 之间改动文件；普通文件系统没有按哈希替换的操作。
	return dir.Rename(tmp, base)
}

func (s Settings) Save(ctx context.Context, name, body string, rev Revision) error {
	if rev.Hash == "" || rev.Modified == "" {
		return ErrConflict
	}
	return s.Apply(ctx, WritePlan{Path: name, Status: statusFor(s.Mappings, name), Hash: rev.Hash, Vault: rev.Vault, After: body}, rev.Modified)
}
