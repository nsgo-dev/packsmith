//go:build !darwin && !windows

package network

import "os"

func readSystem() (system, error) { return parseEnv(os.Getenv), nil }
