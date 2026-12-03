package content

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

var boardLabels = map[string]string{"topics": "选题", "drafts": "草稿", "published": "已发"}

type BoardTarget struct {
	Path   string `json:"path,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type BoardCard struct {
	Entry
	Revision Revision               `json:"revision"`
	Targets  map[string]BoardTarget `json:"targets"`
}

func boardTarget(root *os.Root, mappings []Mapping, name, status string) (Mapping, string, error) {
	source := mappingFor(mappings, name)
	if !article(name) || boardLabels[source.Status] == "" || boardLabels[status] == "" {
		return Mapping{}, "", errDocument
	}
	if name == source.Path {
		return Mapping{}, "", errors.New("这张卡片是单文件映射，请先配置状态目录")
	}
	platform := path.Dir(source.Path)
	if platform == "." {
		return Mapping{}, "", errors.New("状态目录没有平台前缀，请检查设置里的目录映射")
	}
	var target Mapping
	for _, m := range mappings {
		if m.Status != status || path.Dir(m.Path) != platform || m == target {
			continue
		}
		// 已配置的单文件不能当成目录创建；不存在的 Markdown 路径也按单文件处理。
		info, err := realEntry(root, m.Path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Mapping{}, "", errors.New("目标目录含符号链接或无法访问，请检查设置")
		}
		if (err == nil && info.Mode().IsRegular()) || (errors.Is(err, fs.ErrNotExist) && strings.EqualFold(path.Ext(m.Path), ".md")) {
			continue
		}
		if target.Path != "" {
			return Mapping{}, "", fmt.Errorf("这个平台有多个%s目录，请在设置里保留一个", boardLabels[status])
		}
		target = m
	}
	if target.Path == "" {
		return Mapping{}, "", fmt.Errorf("这个平台还没配置%s目录，请先去设置里添加", boardLabels[status])
	}
	dest := target.Path + strings.TrimPrefix(name, source.Path)
	if !article(dest) || mappingFor(mappings, dest) != target {
		return Mapping{}, "", errors.New("目标路径落在其他映射或排除目录里，请检查设置")
	}
	return target, dest, nil
}

// Board captures the revision while reading each card, so dragging never adopts a later edit.
func (l Library) Board(ctx context.Context) ([]BoardCard, error) {
	s, root, err := l.open(ctx)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	vault := digest(s.Root)
	cards := []BoardCard{}
	err = walkArticles(ctx, root, s.Mappings, func(name string) error {
		status := statusFor(s.Mappings, name)
		if boardLabels[status] == "" {
			return nil
		}
		f, err := openFile(root, name)
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		hash := sha256.New()
		entry, err := describe(name, status, io.TeeReader(f, hash))
		if err != nil {
			return err
		}
		card := BoardCard{
			Entry: entry,
			Revision: Revision{
				Hash: fmt.Sprintf("%x", hash.Sum(nil)), Modified: info.ModTime().UTC().Format(time.RFC3339Nano), Vault: vault,
			},
			Targets: map[string]BoardTarget{},
		}
		for key := range boardLabels {
			if key == status {
				continue
			}
			_, dest, err := boardTarget(root, s.Mappings, name, key)
			target := BoardTarget{Path: dest}
			if err != nil {
				target.Reason = err.Error()
			}
			card.Targets[key] = target
		}
		cards = append(cards, card)
		return nil
	})
	slices.SortFunc(cards, func(a, b BoardCard) int { return strings.Compare(a.Path, b.Path) })
	return cards, err
}

func (s Settings) Move(ctx context.Context, name, status, expectedPath string, revision Revision) (string, error) {
	root, err := s.openWriteRoot()
	if err != nil {
		return "", err
	}
	defer root.Close()
	if revision.Vault != digest(s.Root) {
		return "", errDocument
	}
	if err := listed(ctx, root, s.Mappings, name); err != nil {
		return "", err
	}
	if statusFor(s.Mappings, name) == status && boardLabels[status] != "" {
		if expectedPath != name {
			return "", errors.New("文章状态变了，请刷新看板再移动")
		}
		return name, nil
	}
	target, dest, err := boardTarget(root, s.Mappings, name, status)
	if err != nil {
		return "", err
	}
	if dest != expectedPath {
		return "", errors.New("目录映射变了，请刷新看板再移动")
	}
	if err := moveFile(ctx, root, name, target.Path, dest, revision); err != nil {
		return "", err
	}
	return dest, nil
}
