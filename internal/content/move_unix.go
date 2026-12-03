//go:build darwin || linux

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
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Each lookup is a single component relative to the pinned, link-free parent.
func moveDir(root *os.Root, parent, createFrom string) (*os.File, error) {
	dir, err := root.Open(".")
	if err != nil || parent == "." {
		return dir, err
	}
	current := ""
	for part := range strings.SplitSeq(parent, "/") {
		current = path.Join(current, part)
		open := func() (int, error) {
			return unix.Openat(int(dir.Fd()), part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		}
		fd, err := open()
		if errors.Is(err, fs.ErrNotExist) && createFrom != "" && (current == createFrom || strings.HasPrefix(current, createFrom+"/")) {
			if !stillAt(root, path.Dir(current), dir) {
				dir.Close()
				return nil, errDocument
			}
			err = unix.Mkdirat(int(dir.Fd()), part, 0700)
			if err == nil || errors.Is(err, fs.ErrExist) {
				fd, err = open()
			}
		}
		dir.Close()
		if err != nil {
			return nil, errors.New("目录不存在、不可访问或含符号链接，请检查映射并刷新看板")
		}
		dir = os.NewFile(uintptr(fd), current)
	}
	return dir, nil
}

func stillAt(root *os.Root, name string, f *os.File) bool {
	info, err := f.Stat()
	live, liveErr := realEntry(root, name)
	return err == nil && liveErr == nil && os.SameFile(info, live) && sameVault(root)
}

func moveFile(ctx context.Context, root *os.Root, name, mapping, dest string, rev Revision) error {
	src, err := moveDir(root, path.Dir(name), "")
	if err != nil {
		return err
	}
	defer src.Close()
	base := path.Base(name)
	fd, err := unix.Openat(int(src.Fd()), base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return errDocument
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errDocument
	}
	if info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return errors.New("这篇文章有硬链接，不能移动")
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return errors.New("无法读取文章，请检查权限")
	}
	changed := errors.New("文件已在别处被修改，请刷新看板再移动")
	if fmt.Sprintf("%x", hash.Sum(nil)) != rev.Hash || info.ModTime().UTC().Format(time.RFC3339Nano) != rev.Modified {
		return changed
	}
	dst, err := moveDir(root, path.Dir(dest), mapping)
	if err != nil {
		return err
	}
	defer dst.Close()
	if !stillAt(root, path.Dir(dest), dst) || !stillAt(root, path.Dir(name), src) {
		return errDocument
	}
	live, err := realEntry(root, name)
	if err != nil || !os.SameFile(info, live) {
		return errDocument
	}
	if live.Sys().(*syscall.Stat_t).Nlink != 1 || live.Size() != info.Size() || !live.ModTime().Equal(info.ModTime()) {
		return changed
	}
	exists := errors.New("目标文件夹已有同名文件")
	if _, err := root.Lstat(dest); err == nil {
		return exists
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// The kernel checks destination absence as part of rename, even for an external racing writer.
	err = renameExclusive(int(src.Fd()), int(dst.Fd()), base)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrExist):
		return exists
	case errors.Is(err, fs.ErrNotExist):
		return errDocument
	case errors.Is(err, unix.EXDEV):
		return errors.New("两个目录不在同一文件系统，无法移动")
	default:
		return fmt.Errorf("移动失败，请检查目录权限和文件系统：%w", err)
	}
}
