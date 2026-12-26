// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"coregui/internal/autostart"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"golang.org/x/sys/unix"
)

// system implements app.Platform.
type system struct{}

const cs2Name = "cs2"

// Find reads only /proc/<pid>/comm (the process name). Never /proc/<pid>/mem.
func (system) Find() ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, e := range entries {
		if pid, err := strconv.Atoi(e.Name()); err == nil && comm(pid) == cs2Name {
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

func comm(pid int) string {
	b, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	return strings.TrimSpace(string(b))
}

// process is a running cs2, identified by its PID and its start time.
type process struct {
	pid   int
	start uint64
}

// Open checks that pid is a running cs2. write makes no difference on Linux.
func (system) Open(pid int, write bool) (enforcer.Process, error) {
	start, err := startTime(pid)
	if err != nil {
		return nil, err
	}
	if comm(pid) != cs2Name {
		return nil, enforcer.ErrGone
	}
	return &process{pid, start}, nil
}

// startTime returns when pid started, or ErrGone if it is not running.
func startTime(pid int) (uint64, error) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, unix.ESRCH) {
		return 0, enforcer.ErrGone
	}
	if err != nil {
		return 0, err
	}
	return parseStat(string(b))
}

// parseStat extracts the start time (field 22) of /proc/<pid>/stat. The name, field 2,
// is in parentheses and may contain anything, so fields are counted after the last ")".
func parseStat(stat string) (uint64, error) {
	f := strings.Fields(stat[strings.LastIndexByte(stat, ')')+1:])
	if len(f) < 20 {
		return 0, errors.New("invalid /proc/<pid>/stat")
	}
	if f[0] == "Z" || f[0] == "X" { // exited, waiting for its parent
		return 0, enforcer.ErrGone
	}
	return strconv.ParseUint(f[19], 10, 64)
}

// same returns ErrGone if the PID now belongs to another process. The kernel has no
// affinity call that takes anything but a PID, so this is checked right before each use.
func (p *process) same() error {
	start, err := startTime(p.pid)
	if err == nil && start != p.start {
		err = enforcer.ErrGone
	}
	return err
}

func (p *process) Start() uint64 { return p.start }

func (p *process) Close() {}

// On Linux affinity is per thread, so it is applied to every thread of the process.
// New threads inherit it from their creator; the loop re-applies if any escapes.
func (p *process) threads() ([]int, error) {
	if err := p.same(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir("/proc/" + strconv.Itoa(p.pid) + "/task")
	if err != nil {
		return nil, enforcer.ErrGone
	}
	tids := make([]int, 0, len(entries))
	for _, e := range entries {
		if tid, err := strconv.Atoi(e.Name()); err == nil {
			tids = append(tids, tid)
		}
	}
	return tids, nil
}

func (p *process) SetAffinity(m cpu.Mask) error {
	tids, err := p.threads()
	if err != nil {
		return err
	}
	var set unix.CPUSet
	for _, n := range m.List() {
		set.Set(n)
	}
	for _, tid := range tids {
		// Threads may exit mid-loop; only a failure on the main thread is reported.
		err := unix.SchedSetaffinity(tid, &set)
		if errors.Is(err, unix.EINVAL) { // the process's cpuset has none of these CPUs
			err = cpu.ErrNotEnough
		}
		if err != nil && tid == p.pid {
			return gone(err)
		}
	}
	return nil
}

// Affinity returns the UNION of all thread masks: if any thread is outside the
// target, the result differs and the loop re-applies.
func (p *process) Affinity() (cpu.Mask, error) {
	tids, err := p.threads()
	if err != nil {
		return 0, err
	}
	var union cpu.Mask
	for _, tid := range tids {
		var set unix.CPUSet
		if err := unix.SchedGetaffinity(tid, &set); err != nil {
			if tid == p.pid {
				return 0, gone(err)
			}
			continue
		}
		for n := range cpu.MaxCPUs {
			if set.IsSet(n) {
				union |= 1 << n
			}
		}
	}
	return union, nil
}

func gone(err error) error {
	if errors.Is(err, unix.ESRCH) {
		return enforcer.ErrGone
	}
	return err
}

// Topology returns the online CPUs, by physical core.
func (system) Topology() (cpu.Topology, error) {
	return cpu.ReadSysfs(os.DirFS("/sys/devices/system/cpu"))
}

// instanceLock is held until the process ends; the kernel releases it even in a crash.
var instanceLock *os.File

// acquireSingleInstance locks a file in the user's own runtime folder, so users of the
// same machine do not affect each other. Only a lock held by somebody means that the
// app is running: any other failure is reported and the app starts without a lock.
func acquireSingleInstance() bool {
	f, err := lockFile(lockPath())
	if errors.Is(err, unix.EWOULDBLOCK) {
		return false
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "CoreGUI: cannot check for another instance:", err)
	}
	instanceLock = f
	return true
}

func lockPath() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = filepath.Dir(configFile())
		_ = os.MkdirAll(dir, 0o755)
	}
	return filepath.Join(dir, strings.ToLower(appID)+".lock")
}

func lockFile(path string) (*os.File, error) {
	// The sticky bit tells the system's cleanup to keep the file (XDG Base Directory).
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|unix.O_NOFOLLOW, 0o600|os.ModeSticky)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// Autostart: XDG autostart entry (~/.config/autostart).
func desktopFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "autostart", strings.ToLower(appID)+".desktop"), nil
}

func (system) Autostart() autostart.State {
	f, err := desktopFile()
	if err != nil {
		return autostart.Off
	}
	exe, err := os.Executable()
	if err != nil {
		return autostart.Off
	}
	b, _ := os.ReadFile(f)
	return autostart.DesktopState(string(b), exe)
}

func (system) SetAutostart(on bool) error {
	f, err := desktopFile()
	if err != nil {
		return err
	}
	if !on {
		return os.Remove(f)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	return os.WriteFile(f, []byte(autostart.DesktopEntry(exe)), 0o644)
}

// Languages returns the locale from the environment, e.g. ["pt_BR.UTF-8"].
func (system) Languages() []string {
	var langs []string
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" && v != "C" && v != "POSIX" {
			langs = append(langs, v)
		}
	}
	return langs
}

// osInfo describes the system for the diagnostics: distribution, kernel and desktop.
func osInfo() string {
	name := "Linux"
	b, _ := os.ReadFile("/etc/os-release")
	for _, line := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			name = strings.Trim(v, `"`)
		}
	}
	var u unix.Utsname
	_ = unix.Uname(&u)
	return fmt.Sprintf("%s, kernel %s %s, desktop %q", name, unix.ByteSliceToString(u.Release[:]), runtime.GOARCH, os.Getenv("XDG_CURRENT_DESKTOP"))
}
