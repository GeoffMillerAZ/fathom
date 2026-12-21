//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package main

import (
	"errors"
	"os"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/needrecord"
	"golang.org/x/sys/unix"
)

func openNeedsPackageRecord(name string) (*os.File, error) {
	if !strings.HasPrefix(name, "/") {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		name = cwd + "/" + name
	}
	fd, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(fd) }()
	parts := strings.Split(strings.TrimLeft(name, "/"), "/")
	for i, part := range parts {
		if part == "" && i < len(parts)-1 {
			continue
		}
		flags := unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK
		last := i == len(parts)-1
		if !last {
			flags |= unix.O_DIRECTORY
		}
		next, openErr := unix.Openat(fd, part, flags, 0)
		if openErr != nil {
			var st unix.Stat_t
			if errors.Is(openErr, unix.ELOOP) ||
				unix.Fstatat(fd, part, &st, unix.AT_SYMLINK_NOFOLLOW) == nil && st.Mode&unix.S_IFMT == unix.S_IFLNK {
				return nil, needrecord.Fail(needrecord.Symlink, "linked package record path")
			}
			return nil, openErr
		}
		if last {
			return os.NewFile(uintptr(next), name), nil
		}
		_ = unix.Close(fd)
		fd = next
	}
	return nil, needrecord.Fail(needrecord.NotRegular, "package record is not a regular file")
}
