// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package main

import (
	"testing"

	"coregui/internal/autostart"
	"coregui/internal/cpu"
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
