//go:build !windows

package client

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func gameRunning(dir string) (bool, error) {
	out, err := exec.Command("/bin/ps", "-axww", "-o", "comm=").Output()
	if err != nil {
		return false, fmt.Errorf("list processes: %w", err)
	}
	prefix := filepath.Join(dir, "World of Warcraft")
	for line := range strings.Lines(string(out)) {
		if strings.HasPrefix(line, prefix) {
			return true, nil
		}
	}
	return false, nil
}
