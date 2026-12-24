//go:build !windows

package client

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func installRoots() []string {
	roots := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, "Applications"))
	}
	for _, pattern := range []string{"/Volumes/*", "/Volumes/*/Applications", "/Volumes/*/Games"} {
		found, _ := filepath.Glob(pattern)
		roots = append(roots, found...)
	}
	return roots
}

func battleNetPaths(root string) []string {
	return []string{
		filepath.Join(root, "Battle.net.app"),
		filepath.Join(root, "Battle.net", "Battle.net.app"),
	}
}

func gameRunning(dir string) (bool, error) {
	out, err := exec.Command("/bin/ps", "-axww", "-o", "comm=").Output()
	if err != nil {
		return false, fmt.Errorf("list processes: %w", err)
	}
	// The list has real paths, but the player may have chosen a link or typed another case.
	dirs := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dirs = append(dirs, real)
	}
	list := "\n" + strings.ToLower(string(out))
	for _, d := range dirs {
		if strings.Contains(list, "\n"+strings.ToLower(filepath.Join(d, "World of Warcraft"))) {
			return true, nil
		}
	}
	return false, nil
}

// lockFile opens path for this process alone and reports whether another one has it. Closing the file frees it.
func lockFile(path string) (f *os.File, taken bool, err error) {
	f, err = os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, false, err
	}
	// Some network drives know no locks, which is no reason to refuse every change there.
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, true, f.Close()
	}
	return f, false, nil
}

// busy reports whether a rename failed only because another program has a file open, which is no obstacle here.
func busy(error) bool { return false }
