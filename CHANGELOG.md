# Changelog

Versions follow [Semantic Versioning](https://semver.org).

## 1.1.0 (not released yet)

### Changed

- **Core 0 now means the whole physical core.** On most processors a core has two threads, and 1.0.0 removed
  only the first one (CPU 0). There are three options now: **CPU 0** (what 1.0.0 called Core 0), **Core 0**
  and **Core 0 and 1**, each with the CPUs it removes on your machine.
  Your settings are kept: whoever used 1.0.0 continues with the same CPUs when an option matches them.
- The window groups the threads of each core, and marks the removed ones with a slash, not only with a color.
- Each state has a short explanation and the button that solves it.
- On Linux, close version 1.0.0 before starting this one: they do not notice each other.

### Added

- **Pause**, in the window and in the tray. Pausing or exiting gives CS2 back the CPUs it had before.
- Notice when another program, such as Process Lasso, keeps undoing the change. CoreGUI then tries less often
  instead of fighting it.
- Keyboard: Tab, Shift+Tab, arrows, Space, Enter and Esc, with visible focus.
- Names, roles and states for screen readers, and support for Windows contrast themes.
- **Copy diagnostics**, for bug reports, and an optional log, off by default and only on your PC.
- A notice, only once, that closing the window keeps CoreGUI in the tray.
- Linux: the same options in the tray menu, and a notification when the desktop has no tray.
- The start with the system is checked: the window says if it was turned off in Task Manager or if the
  file was moved.
- Version information in the `.exe`, build attestations, and a test that forbids access to the game's memory.

### Fixed

- The window could show "active" with an old choice while the new one was being applied.
- A process that reused the PID of CS2 could be taken for the game.
- Several CS2 processes at the same time are all handled.
- Machines with more than 64 logical CPUs get a clear message instead of a wrong mask.
- Settings that cannot be saved are reported, and an interrupted save no longer loses the file.
- The window follows the scale of each monitor and fits small screens.
- The tray icon comes back when Windows Explorer restarts, also if it takes a while.
- Linux: the check for another instance is per user, and containers with fewer CPUs are supported.
- Linux: paths with special characters work in the start with the system.

## 1.0.0

First version: removes Core 0, or Cores 0 and 1, from CS2 on Windows and Linux.
