package content

import "golang.org/x/sys/unix"

func renameExclusive(src, dst int, base string) error {
	return unix.Renameat2(src, base, dst, base, unix.RENAME_NOREPLACE)
}
