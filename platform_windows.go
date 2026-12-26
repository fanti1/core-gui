// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"errors"
	"os"
	"strings"
	"unsafe"

	"coregui/internal/autostart"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// system implements app.Platform.
type system struct{}

// Minimal handle rights. No PROCESS_VM_READ / PROCESS_VM_WRITE / PROCESS_VM_OPERATION:
// with this handle Windows itself refuses any access to CS2's memory.
const affinityRights = windows.PROCESS_SET_INFORMATION | windows.PROCESS_QUERY_LIMITED_INFORMATION

const cs2Exe = "cs2.exe"

var (
	kernel32                             = windows.NewLazySystemDLL("kernel32.dll")
	procSetProcessAffinityMask           = kernel32.NewProc("SetProcessAffinityMask")
	procGetProcessAffinityMask           = kernel32.NewProc("GetProcessAffinityMask")
	procGetLogicalProcessorInformationEx = kernel32.NewProc("GetLogicalProcessorInformationEx")
)

// Find walks the process list (names and PIDs only) and returns the PIDs of cs2.exe.
func (system) Find() ([]int, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)

	var pids []int
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), cs2Exe) {
			pids = append(pids, int(e.ProcessID))
		}
	}
	return pids, nil
}

// process is an open handle to a running cs2.exe. While it is open its PID cannot be
// reused, so everything done through it reaches the process that was checked.
type process struct {
	h     windows.Handle
	start uint64
}

// Open opens pid and checks, on that handle, that it is a running cs2.exe. Reading
// asks only for PROCESS_QUERY_LIMITED_INFORMATION, writing for affinityRights.
func (system) Open(pid int, write bool) (enforcer.Process, error) {
	rights := uint32(windows.PROCESS_QUERY_LIMITED_INFORMATION)
	if write {
		rights = affinityRights
	}
	h, err := windows.OpenProcess(rights, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) { // no such PID
		return nil, enforcer.ErrGone
	}
	if err != nil {
		return nil, err
	}
	p := &process{h: h}
	if err := p.check(); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

func (p *process) check() error {
	var code uint32
	if err := windows.GetExitCodeProcess(p.h, &code); err != nil {
		return err
	}
	if code != 259 /*STILL_ACTIVE*/ {
		return enforcer.ErrGone
	}
	path, err := imagePath(p.h)
	if err != nil {
		return err
	}
	if !strings.EqualFold(path[strings.LastIndexAny(path, `\/`)+1:], cs2Exe) {
		return enforcer.ErrGone
	}
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(p.h, &created, &exited, &kernel, &user); err != nil {
		return err
	}
	p.start = uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime)
	return nil
}

func imagePath(h windows.Handle) (string, error) {
	for size := uint32(windows.MAX_PATH); ; size = windows.MAX_LONG_PATH {
		buf, n := make([]uint16, size), size
		err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n)
		if err == nil {
			return windows.UTF16ToString(buf[:n]), nil
		}
		if size == windows.MAX_LONG_PATH || !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) {
			return "", err
		}
	}
}

func (p *process) Start() uint64 { return p.start }

func (p *process) Close() { _ = windows.CloseHandle(p.h) }

func (p *process) Affinity() (cpu.Mask, error) {
	mask, _, err := affinityMasks(p.h)
	return mask, err
}

func (p *process) SetAffinity(m cpu.Mask) error {
	if r, _, err := procSetProcessAffinityMask.Call(uintptr(p.h), uintptr(m)); r == 0 {
		return err
	}
	return nil
}

func affinityMasks(h windows.Handle) (proc, sys cpu.Mask, err error) {
	var p, s uintptr
	if r, _, e := procGetProcessAffinityMask.Call(uintptr(h),
		uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&s))); r == 0 {
		return 0, 0, e
	}
	if p == 0 { // documented for processes with threads in several processor groups
		return 0, 0, cpu.ErrTooMany
	}
	return cpu.Mask(p), cpu.Mask(s), nil
}

// Topology returns the CPUs Windows makes available to processes, by physical core.
func (system) Topology() (cpu.Topology, error) {
	const relationProcessorCore = 0
	var size uint32
	_, _, err := procGetLogicalProcessorInformationEx.Call(relationProcessorCore, 0, uintptr(unsafe.Pointer(&size)))
	if size == 0 {
		return cpu.Topology{}, err
	}
	buf := make([]byte, size)
	if r, _, err := procGetLogicalProcessorInformationEx.Call(relationProcessorCore,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); r == 0 {
		return cpu.Topology{}, err
	}
	cores, err := cpu.ParseWindowsCores(buf[:size])
	if err != nil {
		return cpu.Topology{}, err
	}
	_, all, err := affinityMasks(windows.CurrentProcess())
	if err != nil {
		return cpu.Topology{}, err
	}
	return cpu.NewTopology(all, cores), nil
}

// acquireSingleInstance holds a named mutex for the lifetime of the app. Access denied
// means that it exists too, created by an instance running as administrator.
func acquireSingleInstance() bool {
	name, _ := windows.UTF16PtrFromString(`Local\` + appID)
	_, err := windows.CreateMutex(nil, false, name)
	return !errors.Is(err, windows.ERROR_ALREADY_EXISTS) && !errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

// Autostart: HKCU\...\Run value (per user, no admin needed). Task Manager keeps its
// own on/off switch for each entry under StartupApproved, which is only read.
const (
	runKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

func (system) Autostart() autostart.State {
	exe, err := os.Executable()
	if err != nil {
		return autostart.Off
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return autostart.Off
	}
	defer k.Close()
	command, _, err := k.GetStringValue(appID)
	if err != nil {
		return autostart.Off
	}
	var approved []byte
	if a, err := registry.OpenKey(registry.CURRENT_USER, approvedKey, registry.QUERY_VALUE); err == nil {
		approved, _, _ = a.GetBinaryValue(appID)
		a.Close()
	}
	return autostart.RunState(command, approved, exe)
}

func (system) SetAutostart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		return k.DeleteValue(appID)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(appID, autostart.RunCommand(exe))
}

// Languages returns the user's preferred UI languages, e.g. ["pt-BR", "en-US"].
func (system) Languages() []string {
	langs, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	return langs
}
