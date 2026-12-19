// Package atomicfile replaces files so a crash or power loss leaves either the old or the
// new content on disk, never a torn mix of both.
package atomicfile

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Write replaces path with data. A temporary file in the same directory is written,
// fsynced and renamed over path; then the directory is fsynced so the rename itself is
// durable. Missing parent directories are created with mode 0755.
// A path containing ".." is refused: every caller builds its path from validated names, and
// this keeps a missed check from writing outside the intended folder.
func Write(path string, data []byte, perm fs.FileMode) (err error) {
	if strings.Contains(path, "..") {
		return fmt.Errorf("atomicfile: refusing the path %q (it contains \"..\")", path)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()
	if err = f.Chmod(perm); err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		return err
	}
	if d, derr := os.Open(dir); derr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
