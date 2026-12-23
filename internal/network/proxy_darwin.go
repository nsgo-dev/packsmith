package network

import (
	"context"
	"fmt"
	"os/exec"
	"time"
)

func readSystem() (system, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/sbin/scutil", "--proxy").Output()
	if err != nil {
		return system{}, fmt.Errorf("read the system proxy: %w", err)
	}
	return parseScutil(string(out)), nil
}
