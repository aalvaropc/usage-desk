package jsonl

import (
	"bufio"
	"errors"
	"io"
	"os"

	"github.com/aalvaropc/usage-desk/internal/i18n"
)

const bufferSize = 1 << 20

func Each(path string, visit func(line []byte)) error {
	f, err := os.Open(path)
	if err != nil {
		return i18n.Errorf("abrir: %w", err)
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, bufferSize)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			visit(line)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return i18n.Errorf("leer %s: %w", path, err)
		}
	}
}
