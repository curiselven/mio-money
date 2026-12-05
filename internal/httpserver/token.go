package httpserver

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const TokenFile = "mcp-http-token"

func TokenPath(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), TokenFile)
}

// EnsureToken creates the credential when missing and reports whether it did.
// An existing file is never overwritten, so a reinstall keeps the token clients
// already use. The file is published atomically at 0600 so an interrupted run
// cannot leave a partial token behind.
func EnsureToken(dbPath string) (bool, error) {
	path := TokenPath(dbPath)
	if _, err := os.Lstat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("检查 %s: %w", TokenFile, err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, fmt.Errorf("创建数据目录: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+TokenFile+"-*")
	if err != nil {
		return false, fmt.Errorf("创建临时凭据文件: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.WriteString(rand.Text() + "\n"); err != nil {
		tmp.Close()
		return false, fmt.Errorf("写入凭据: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return false, fmt.Errorf("同步凭据: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return false, fmt.Errorf("关闭凭据: %w", err)
	}

	// A hard link fails when the target appeared meanwhile, so a concurrent
	// install wins without either run clobbering the other's token.
	if err := os.Link(tmpName, path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return false, nil
		}
		return false, fmt.Errorf("发布凭据: %w", err)
	}
	return true, nil
}
