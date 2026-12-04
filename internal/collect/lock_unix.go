//go:build !windows

package collect

import (
	"errors"
	"os"
	"syscall"
)

func tryCacheLock(f *os.File) (bool, error) {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}

func openCache(path string) (*os.File, error) { return os.Open(path) }
