// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 fanti1

// Package autostart decides whether "Start with system" really works, from the raw
// content of the registry value (Windows) or of the .desktop file (Linux). An entry
// that exists may still point to another path or be turned off by the system.
package autostart

import (
	"strings"
)

type State int

const (
	Off      State = iota
	On             // the next login starts this very executable
	Moved          // the entry starts another path: the executable was moved
	Disabled       // the entry is right, but it was turned off in the system's own settings
)

// Minimized is the argument for a start hidden in the tray.
const Minimized = "--minimized"

// RunCommand returns the value of the Windows Run registry entry.
func RunCommand(exe string) string { return `"` + exe + `" ` + Minimized }

// RunState reads a Windows Run entry. approved is the entry's value under
// Explorer\StartupApproved\Run (nil if there is none), where Task Manager stores its
// own switch: an odd first byte means disabled.
func RunState(command string, approved []byte, exe string) State {
	if command == "" {
		return Off
	}
	path, quoted := command, false
	if strings.HasPrefix(command, `"`) {
		path, _, quoted = strings.Cut(command[1:], `"`)
	}
	if !quoted {
		path, _, _ = strings.Cut(command, " ")
	}
	switch {
	case !strings.EqualFold(strings.ReplaceAll(path, "/", `\`), exe):
		return Moved
	case len(approved) > 0 && approved[0]&1 == 1:
		return Disabled
	}
	return On
}

// DesktopEntry returns the content of the XDG autostart file.
func DesktopEntry(exe string) string {
	return "[Desktop Entry]\nType=Application\nName=CoreGUI\nExec=" + quoteExec(exe) + " " + Minimized +
		"\nX-GNOME-Autostart-enabled=true\n"
}

// quoteExec quotes one argument of an Exec key as the Desktop Entry Specification
// says: escape the characters that are special inside double quotes, double the field
// code mark %, then escape the backslashes again as in any value of type string.
func quoteExec(arg string) string {
	arg = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`).Replace(arg)
	return `"` + strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, "\r", `\r`).Replace(arg) + `"`
}

// unquoteExec returns the first argument of an Exec value.
func unquoteExec(v string) string {
	var b strings.Builder
	for i := 0; i < len(v); i++ { // string level
		if v[i] == '\\' && i+1 < len(v) {
			i++
			if c, ok := map[byte]byte{'n': '\n', 't': '\t', 'r': '\r', 's': ' ', '\\': '\\'}[v[i]]; ok {
				b.WriteByte(c)
				continue
			}
			b.WriteByte('\\')
		}
		b.WriteByte(v[i])
	}
	v = strings.TrimSpace(b.String())
	quoted := strings.HasPrefix(v, `"`)
	v = strings.TrimPrefix(v, `"`)
	b.Reset()
	for i := 0; i < len(v); i++ { // argument level
		switch {
		case quoted && v[i] == '\\' && i+1 < len(v), v[i] == '%' && i+1 < len(v) && v[i+1] == '%':
			i++
		case quoted && v[i] == '"', !quoted && v[i] == ' ':
			return b.String()
		}
		b.WriteByte(v[i])
	}
	return b.String()
}

// DesktopState reads the content of the XDG autostart file ("" if there is none).
func DesktopState(content, exe string) State {
	if content == "" {
		return Off
	}
	state, group := Moved, ""
	disabled := false
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			group = line
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || group != "[Desktop Entry]" {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch {
		case k == "Exec" && unquoteExec(v) == exe:
			state = On
		case k == "Hidden" && v == "true", k == "X-GNOME-Autostart-enabled" && v == "false":
			disabled = true
		}
	}
	if disabled && state == On {
		return Disabled
	}
	return state
}
