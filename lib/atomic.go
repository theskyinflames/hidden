package lib

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// atomicWrite writes to a temporary file in the same directory as path and
// renames it into place once the write fully succeeds. A failure mid-write
// (encode error, disk full, crash) leaves only the temp file behind — never a
// truncated or half-encoded file at path, and never a destroyed prior file
// there. os.Rename is atomic on POSIX. The temp file is created with mode 0600
// (so a sensitive payload is never briefly world-readable) and chmod'd to perm
// just before the rename.
func atomicWrite(path string, perm os.FileMode, write func(io.Writer) error) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	// On any error, drop the temp file rather than leaving it around.
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	if err = write(tmp); err != nil {
		return err
	}
	if err = tmp.Chmod(perm); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err = os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename temp file into place: %w", err)
	}
	return nil
}

// WriteFileAtomic writes data to path atomically (temp file + rename), with the
// given permissions. Use it instead of os.WriteFile when a partial or
// clobbered output would be harmful — e.g. writing a revealed secret.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	return atomicWrite(path, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
