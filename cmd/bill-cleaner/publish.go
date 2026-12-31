package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

// publish stages data beside the destination so the final rename stays on
// one filesystem. Never truncate an input, even through a second path to it.
func publish(path string, inputs []string, write func(io.Writer) error) error {
	if dest, err := os.Stat(path); err == nil {
		if !dest.Mode().IsRegular() {
			return errors.New("output must be a regular file")
		}
		for _, input := range inputs {
			src, err := os.Stat(input)
			if err != nil {
				return err
			}
			if os.SameFile(dest, src) {
				return errors.New("output would overwrite an input")
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	f, err := os.CreateTemp(filepath.Dir(path), ".bill-cleaner-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	err = write(f)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
