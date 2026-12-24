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

func battleNetPaths(root string) []string {
	return []string{
		filepath.Join(root, "Battle.net", "Battle.net Launcher.exe"),
		filepath.Join(root, "Battle.net", "Battle.net.exe"),
	}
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

// lockFile opens path for this process alone and reports whether another one has it. Closing the file frees it.
func lockFile(path string) (f *os.File, taken bool, err error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, false, err
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, errSharingViolation) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, &os.PathError{Op: "lock", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), false, nil
}

// busy reports whether a rename failed only because another program, most often a virus scanner, has a file open.
func busy(err error) bool {
	return errors.Is(err, errSharingViolation) || errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}
