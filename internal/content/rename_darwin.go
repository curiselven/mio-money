package content

import "golang.org/x/sys/unix"

func renameExclusive(src, dst int, base string) error {
	return unix.RenameatxNp(src, base, dst, base, unix.RENAME_EXCL|unix.RENAME_NOFOLLOW_ANY)
}
