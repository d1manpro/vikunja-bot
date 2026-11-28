// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"errors"
	"log/slog"
	"os"
	"time"
)

const maxPollAge = 3 * time.Minute

func healthy(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) < maxPollAge
}

func startHeartbeat(path string, log *slog.Logger) (func(), error) {
	if path == "" {
		return nil, nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("reset Telegram health marker")
	}
	var lastWrite time.Time
	return func() {
		if time.Since(lastWrite) < 10*time.Second {
			return
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			log.Warn("failed to update Telegram health marker")
		}
		lastWrite = time.Now()
	}, nil
}
