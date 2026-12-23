package scaffold

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func Create(dir, path string, content []byte, dryRun bool) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open project directory: %w", err)
	}
	defer root.Close()

	if _, err := root.Lstat(path); err == nil {
		return fmt.Errorf("%s already exists; edit or move it first", filepath.Join(dir, path))
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if dryRun {
		return nil
	}

	if err := root.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(content)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, root.Remove(path))
	}
	return nil
}
