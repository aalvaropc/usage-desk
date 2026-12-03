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
	if err := os.Rename(tmp.Name(), path); err != nil {
		return i18n.Errorf("reemplazar %s: %w", path, err)
	}
	return nil
}
