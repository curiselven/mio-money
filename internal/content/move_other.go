//go:build !darwin && !linux

package content

import (
	"context"
	"errors"
	"os"
)

func moveFile(context.Context, *os.Root, string, string, string, Revision) error {
	return errors.New("当前系统不支持看板安全移动")
}
