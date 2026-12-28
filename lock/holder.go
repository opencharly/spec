package lock

// holder.go names the process that holds a lock, for the report of a waiter or of a caller that does not wait. The
// kernel knows it, and a holder that has ended is not in its answer. The lock file itself says nothing about its holder.

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// Holder names the process that holds the flock on path right now: for the report of a waiter, and for a caller that
// does not wait and was told ErrLockBusy. It is never empty.
func Holder(path string) string {
	pids := flockHolderPIDs(path)
	if len(pids) == 0 {
		return "another process (holder not identifiable on this platform)"
	}
	names := make([]string, 0, len(pids))
	for _, pid := range pids {
		names = append(names, fmt.Sprintf("pid %d (%s)", pid, procCmdline(pid)))
	}
	return strings.Join(names, ", ")
}

// flockHolderPIDs returns the processes that hold a flock on path, and none where the kernel does not say. It never
// fails, because a report is no reason for a waiter to fail differently.
//
// The kernel lists every lock in /proc/locks and hands the list out in parts. When other locks come and go between
// two parts, a line can be missing. So a holder that is not in the list is looked for among the open files of the
// processes. That is complete for the processes of this user, but too slow to be the first try.
func flockHolderPIDs(path string) []int {
	fi, err := os.Stat(path)
	if err != nil {
		return nil
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	if pids := listedHolderPIDs(st.Ino); len(pids) > 0 {
		return pids
	}
	return openHolderPIDs(st.Ino)
}

func listedHolderPIDs(inode uint64) []int {
	data, err := os.ReadFile("/proc/locks")
	if err != nil {
		return nil
	}
	return holdersIn(string(data), inode)
}

func openHolderPIDs(inode uint64) []int {
	files, err := filepath.Glob("/proc/[0-9]*/fdinfo/*")
	if err != nil {
		return nil
	}
	var pids []int
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue // the process has ended, or belongs to another user
		}
		for line := range strings.Lines(string(data)) {
			if held, ok := strings.CutPrefix(line, "lock:"); ok {
				pids = append(pids, holdersIn(held, inode)...)
			}
		}
	}
	slices.Sort(pids)
	return slices.Compact(pids)
}

// holdersIn reads the holders of a flock on inode from lines such as
// `1: FLOCK ADVISORY WRITE 1550021 08:01:52409469 0 EOF`. The line of a waiter has `->` before the FLOCK.
func holdersIn(lines string, inode uint64) []int {
	want := strconv.FormatUint(inode, 10)
	var pids []int
	for line := range strings.Lines(lines) {
		fields := strings.Fields(line)
		if len(fields) < 6 || fields[1] != "FLOCK" {
			continue
		}
		device := strings.Split(fields[5], ":")
		if len(device) != 3 || device[2] != want {
			continue
		}
		if pid, err := strconv.Atoi(fields[4]); err == nil && !slices.Contains(pids, pid) {
			pids = append(pids, pid)
		}
	}
	return pids
}

// procCmdline renders pid's command line (best-effort, bounded so one lock report cannot flood a
// log with a pathological argv).
func procCmdline(pid int) string {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if err != nil || len(b) == 0 {
		return "command line unavailable"
	}
	s := strings.TrimSpace(strings.ReplaceAll(string(b), "\x00", " "))
	if s == "" {
		return "command line empty (kernel thread?)"
	}
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}
