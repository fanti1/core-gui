// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

package autostart

import "testing"

func TestRunState(t *testing.T) {
	const exe = `C:\Users\me\Apps\coregui.exe`
	on, off := []byte{2, 0, 0, 0}, []byte{3, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8}
	cases := []struct {
		name, command string
		approved      []byte
		want          State
	}{
		{"no entry", "", nil, Off},
		{"right", RunCommand(exe), nil, On},
		{"right, approved", RunCommand(exe), on, On},
		{"other letter case", `"c:\users\ME\apps\CoreGUI.exe" --minimized`, nil, On},
		{"not quoted", `C:\Users\me\Apps\coregui.exe --minimized`, nil, On},
		{"moved", `"C:\Users\me\Downloads\coregui.exe" --minimized`, nil, Moved},
		{"moved and disabled", `"C:\old\coregui.exe" --minimized`, off, Moved},
		{"disabled in Task Manager", RunCommand(exe), off, Disabled},
		{"garbage", `"`, nil, Moved},
	}
	for _, c := range cases {
		if got := RunState(c.command, c.approved, exe); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// B10: examples follow the Desktop Entry Specification, "The Exec key".
func TestQuoteExec(t *testing.T) {
	cases := map[string]string{
		`/opt/core gui/app`: `"/opt/core gui/app"`,
		`/a$b`:              `"/a\\$b"`,
		`/a\b`:              `"/a\\\\b"`,
		`/a"b`:              `"/a\\"b"`,
		"/a`b":              "\"/a\\\\`b\"",
		`/100%/x`:           `"/100%%/x"`,
	}
	for in, want := range cases {
		if got := quoteExec(in); got != want {
			t.Errorf("quoteExec(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestDesktopState(t *testing.T) {
	paths := []string{"/usr/bin/coregui", "/home/a b/coregui", `/x/"q" $HOME \n %f ` + "`id`/coregui", "/tab\there"}
	for _, exe := range paths {
		if got := DesktopState(DesktopEntry(exe), exe); got != On {
			t.Errorf("%q does not survive a round trip", exe)
		}
		if got := DesktopState(DesktopEntry(exe), "/new/place"); got != Moved {
			t.Errorf("%q moved: %v", exe, got)
		}
	}
	const exe = "/opt/coregui"
	cases := map[string]State{
		"": Off,
		"[Desktop Entry]\nExec=/opt/coregui --minimized\n":                                    On,
		DesktopEntry(exe) + "Hidden=true\n":                                                   Disabled,
		"[Desktop Entry]\nExec=/opt/coregui\nX-GNOME-Autostart-enabled=false\n":               Disabled,
		"[Desktop Entry]\nExec=/old/coregui\nHidden=true\n":                                   Moved,
		"[Other]\nExec=/opt/coregui\n":                                                        Moved,
		"[Desktop Entry]\nExec=\"/opt/coregui\" --minimized\n[Desktop Action x]\nExec=/bin/x": On,
	}
	for content, want := range cases {
		if got := DesktopState(content, exe); got != want {
			t.Errorf("%q: %v, want %v", content, got, want)
		}
	}
}
