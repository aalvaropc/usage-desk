package collect

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

// Keep the lock file in place: unlinking it can let two processes lock different
// inodes. The OS releases the advisory lock when its owning process exits.
func (c Cache) lock(ctx context.Context, background bool) (*os.File, bool, error) {
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(filepath.Join(filepath.Dir(c.path), "collect.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}
	for {
		if err := ctx.Err(); err != nil {
			_ = f.Close()
			return nil, false, err
		}
		locked, err := tryCacheLock(f)
		if err != nil || locked {
			if err != nil {
				_ = f.Close()
				return nil, false, err
			}
			return f, true, nil
		}
		if background {
			_ = f.Close()
			return nil, false, nil
		}
		timer := time.NewTimer(25 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			_ = f.Close()
			return nil, false, ctx.Err()
		case <-timer.C:
		}
	}
}
