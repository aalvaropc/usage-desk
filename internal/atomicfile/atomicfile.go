package atomicfile

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/aalvaropc/usage-desk/internal/i18n"
)

const directoryMode = 0o700

func Write(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, directoryMode); err != nil {
		return i18n.Errorf("crear carpeta: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return i18n.Errorf("crear archivo temporal: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return errors.Join(i18n.Errorf("escribir %s: %w", path, err), tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return i18n.Errorf("cerrar %s: %w", path, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return i18n.Errorf("reemplazar %s: %w", path, err)
	}
	defer root.Close()
	// Root.Rename uses POSIX replacement semantics where available on Windows,
	// allowing cache readers to finish reading the old file during replacement.
	if err := root.Rename(filepath.Base(tmp.Name()), filepath.Base(path)); err != nil {
		return i18n.Errorf("reemplazar %s: %w", path, err)
	}
	return nil
}
