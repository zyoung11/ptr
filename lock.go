package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// errAlreadyRunning is returned when another ptr instance holds the lock
var errAlreadyRunning = errors.New("已有实例在运行")

// acquireLock takes an exclusive flock on the runtime lock file and keeps it
// until the returned file descriptor is closed
func acquireLock() (int, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	path := filepath.Join(dir, "ptr.lock")
	fd, err := unix.Open(path, unix.O_CREAT|unix.O_RDWR|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return -1, fmt.Errorf("打开锁文件失败: %w", err)
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		unix.Close(fd)
		return -1, errAlreadyRunning
	}
	return fd, nil
}
