// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"os/user"
	"slices"
	"testing"
	"unsafe"

	"coregui/internal/autostart"
	"coregui/internal/cpu"
	"coregui/internal/enforcer"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// docs/TECHNICAL.md promises exactly these two bits on the handle that changes CS2.
func TestAffinityRights(t *testing.T) {
	if affinityRights != 0x1200 {
		t.Errorf("affinityRights = %#x, want 0x1200", affinityRights)
	}
}

// osAffinity asks Windows directly, without the code under test.
func osAffinity(t *testing.T, pid int) cpu.Mask {
	t.Helper()
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	mask, _, err := affinityMasks(h)
	if err != nil {
		t.Fatal(err)
	}
	return mask
}

// Uses the real registry, under a name that only this test has.
func TestAutostartRegistry(t *testing.T) {
	old := appID
	appID = "CoreGUI-test"
	defer func() { appID = old }()
	s := system{}
	set := func(path string, value func(registry.Key) error) {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		if err := value(k); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(k registry.Key) error { _ = k.DeleteValue(appID); return nil }
	defer set(runKey, remove)
	defer set(approvedKey, remove)

	check := func(want autostart.State) {
		t.Helper()
		if got := s.Autostart(); got != want {
			t.Errorf("state %v, want %v", got, want)
		}
	}
	check(autostart.Off)
	if err := s.SetAutostart(true); err != nil {
		t.Fatal(err)
	}
	check(autostart.On)
	set(approvedKey, func(k registry.Key) error { return k.SetBinaryValue(appID, []byte{3, 0, 0, 0}) })
	check(autostart.Disabled)
	set(runKey, func(k registry.Key) error {
		return k.SetStringValue(appID, autostart.RunCommand(`C:\old\coregui.exe`))
	})
	check(autostart.Moved)
	if err := s.SetAutostart(false); err != nil {
		t.Fatal(err)
	}
	check(autostart.Off)
	if err := s.SetAutostart(false); err == nil {
		t.Error("removing a missing entry must report the failure")
	}
}

// dropDebugPrivilege turns SeDebugPrivilege off in this test process: with it, as on the
// GitHub runners, Windows ignores the access list of other processes.
func dropDebugPrivilege(t *testing.T) {
	t.Helper()
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { token.Close() })
	name, err := windows.UTF16PtrFromString("SeDebugPrivilege")
	if err != nil {
		t.Fatal(err)
	}
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, name, &luid); err != nil {
		t.Fatal(err)
	}
	// No attributes means disabled. A token without the privilege is not an error.
	off := windows.Tokenprivileges{PrivilegeCount: 1}
	off.Privileges[0].Luid = luid
	var old windows.Tokenprivileges
	var n uint32
	if err := windows.AdjustTokenPrivileges(token, false, &off, uint32(unsafe.Sizeof(old)), &old, &n); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if old.PrivilegeCount == 0 {
			return
		}
		if err := windows.AdjustTokenPrivileges(token, false, &old, 0, nil, nil); err != nil {
			t.Error(err)
		}
	})
}

// B3: a CS2 that Windows does not let us change, like one started as administrator.
func TestRealAccessDenied(t *testing.T) {
	dropDebugPrivilege(t)
	pid, _ := startFakeCS2(t)
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	// Leave this user only the right to read basic information.
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;0x1000;;;" + me.Uid + ")")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.OpenProcess(windows.WRITE_DAC, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if err := windows.SetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	before := osAffinity(t, pid)
	s := newTestEnforcer(t, cpu.Core0, pid).Step()
	if s.State != enforcer.NoPermission || !slices.Equal(s.PIDs, []int{pid}) {
		t.Errorf("%+v", s)
	}
	if got := osAffinity(t, pid); got != before {
		t.Errorf("the affinity changed to %v", got)
	}
}
