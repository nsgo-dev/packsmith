package client

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

const errSharingViolation = syscall.Errno(32)

func installRoots() []string {
	var roots []string
	for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if dir := os.Getenv(key); dir != "" {
			roots = append(roots, dir)
		}
	}
	for drive := 'C'; drive <= 'Z'; drive++ {
		root := string(drive) + `:\`
		roots = append(roots, root, filepath.Join(root, "Games"), filepath.Join(root, "Program Files (x86)"), filepath.Join(root, "Program Files"))
	}
	return roots
}

// gameRunning opens the game's executables for writing without changing them: Windows refuses that with a sharing violation while one runs.
func gameRunning(dir string) (bool, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.exe"))
	if err != nil {
		return false, err
	}
	for _, path := range files {
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if errors.Is(err, errSharingViolation) {
			return true, nil
		}
		if err == nil {
			f.Close()
		}
	}
	return false, nil
}
