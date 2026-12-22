//go:build !linux

package main

import (
	"context"
	"errors"
)

// Only Linux has systemd: elsewhere an update replaces the program alone.
func findService(context.Context, string) (*service, error) { return nil, nil }

func mainPID(context.Context, string) int { return 0 }

func restarts(context.Context, string) int { return 0 }

func (s *service) backup(context.Context, string, string) (string, error) {
	return "", errors.New("not supported on this system")
}
