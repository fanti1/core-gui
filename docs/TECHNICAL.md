# CoreGUI — technical details

This page is for people who want to know exactly what CoreGUI does to their system.
For normal use, see the [README](../README.md).

- [How it works, bit by bit](#how-it-works-bit-by-bit)
- [Same class of tool as VibranceGUI](#same-class-of-tool-as-vibrancegui)
- [Check it yourself](#check-it-yourself)
- [Diagnostics and log](#diagnostics-and-log)
- [Accessibility](#accessibility)
- [Performance](#performance)
- [Build from source](#build-from-source)
- [Releases](#releases)
- [Code signing](#code-signing)
- [Code layout](#code-layout)

## How it works, bit by bit

CoreGUI does **exactly what Task Manager's "Set affinity" does**, on a timer. It talks only to the
operating system's process scheduler. It never opens the game's memory, never injects code and never
touches game files.

### 1. The affinity mask

The OS stores, for every process, a bitmask of the logical CPUs it may run on: bit *N* set = CPU *N*
allowed. A **physical core** usually has two **threads** (SMT / Hyper-Threading), and each thread is one
logical CPU. Which CPUs belong to which core differs between machines, so CoreGUI asks the system:
`GetLogicalProcessorInformationEx` on Windows, `/sys/devices/system/cpu/cpu*/topology` on Linux.

| Option | Removes | 8 cores, 16 threads | 4 cores, siblings 0 and 4 | 8 cores without SMT |
|---|---|---|---|---|
| **CPU 0** | the first logical CPU | CPU 0 | CPU 0 | (same as Core 0, not shown) |
| **Core 0** | every thread of the first core | CPU 0-1 | CPU 0, 4 | CPU 0 |
| **Core 0 and 1** | every thread of the first two cores | CPU 0-3 | CPU 0-1, 4-5 | CPU 0-1 |

```
target = system_mask AND NOT excluded

16 logical CPUs, system mask       0xFFFF = 1111 1111 1111 1111
CPU 0          removes 0x0001  →   0xFFFE = 1111 1111 1111 1110   (CS2 uses CPUs 1-15)
Core 0         removes 0x0003  →   0xFFFC = 1111 1111 1111 1100   (CS2 uses CPUs 2-15)
Core 0 and 1   removes 0x000F  →   0xFFF0 = 1111 1111 1111 0000   (CS2 uses CPUs 4-15)
```

An option that would leave no CPU for CS2 cannot be selected. With more than 64 logical CPUs one mask
cannot describe the machine, so CoreGUI says so and changes nothing.

Version 1.0.0 called "Core 0" what is now **CPU 0**. Its settings keep the CPUs they removed when one of
the options matches them, and otherwise become the option with the same name.

### 2. Windows: every call made to the game's process

Every 3 seconds:

| Step | Win32 function | What it touches |
|---|---|---|
| Find CS2 (only while no known one is running) | `CreateToolhelp32Snapshot` + `Process32First/Next` | The OS process list (names and PIDs). No handle to CS2 is opened. |
| Open to read | `OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION)` | Asks for a handle with access mask `0x1000`. |
| Is it CS2, and the same one? | `GetExitCodeProcess`, `QueryFullProcessImageNameW`, `GetProcessTimes` | Whether it is running, its `.exe` name and its creation time, all kept by the kernel. |
| Read affinity | `GetProcessAffinityMask` | The scheduler's mask for the process. |
| Done | `CloseHandle` | The handle is closed right away. |

Only if the affinity is not the wanted one, with one more handle for all of these steps:

| Step | Win32 function | What it touches |
|---|---|---|
| Open to change | `OpenProcess(PROCESS_SET_INFORMATION \| PROCESS_QUERY_LIMITED_INFORMATION)` | Asks for a handle with access mask `0x1200`. |
| Check it again | `GetExitCodeProcess`, `QueryFullProcessImageNameW`, `GetProcessTimes` | As above. Windows does not reuse a PID while a handle to it is open, so the change cannot reach another program. |
| Remember, set, verify | `GetProcessAffinityMask`, `SetProcessAffinityMask`, `GetProcessAffinityMask` | The scheduler's mask for the process. |
| Done | `CloseHandle` | The handle is closed right away. |

The handle used to change the affinity is opened with access mask **`0x00001200`** and nothing else:

```
0x00001200 = 0001 0010 0000 0000
                │   └─ bit 9  PROCESS_SET_INFORMATION            (0x0200)  change scheduling settings
                └───── bit 12 PROCESS_QUERY_LIMITED_INFORMATION  (0x1000)  read basic info

Never requested:
  bit 1  PROCESS_CREATE_THREAD  (0x0002)   ← required to inject code
  bit 3  PROCESS_VM_OPERATION   (0x0008)   ← required to change game memory
  bit 4  PROCESS_VM_READ        (0x0010)   ← required to read game memory
  bit 5  PROCESS_VM_WRITE       (0x0020)   ← required to write game memory
```

Because those bits are off, **Windows itself refuses** any attempt to read or write CS2's memory through
CoreGUI's handles. CoreGUI never calls `ReadProcessMemory`, `WriteProcessMemory`, `VirtualAllocEx`,
`CreateRemoteThread`, `LoadLibrary` inside the game, hooks or drivers. It runs as a normal user
(`asInvoker` manifest: no admin prompt).

Everything else CoreGUI calls concerns **its own** window and settings:

- `user32`, `gdi32`, `dwmapi`, `uxtheme` and `shell32` for the window, the tray icon, the menus and the link
  in the About page, and the clipboard when you press *Copy diagnostics* (it only writes to it);
- a named mutex (one instance only);
- the per-user registry value `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\CoreGUI`, written only when
  you change *Start with system*. The value that Task Manager keeps to turn it off
  (`...\Explorer\StartupApproved\Run`) is only read;
- a small settings file, `%APPDATA%\coregui\config`, and `coregui.log` next to it if you turn the log on.

No network access.

### 3. Linux

| Step | Call | What it touches |
|---|---|---|
| Find CS2 | read `/proc/<pid>/comm` | The process name (15 chars), kept by the kernel. |
| Still the same CS2? | read `/proc/<pid>/stat` and `comm` | The state and the start time. |
| List threads | read the directory `/proc/<pid>/task` | Thread IDs (Linux affinity is per thread). |
| Set / read affinity | `sched_setaffinity` / `sched_getaffinity` on each thread | The scheduler's CPU mask. |

Never used: `/proc/<pid>/mem`, `ptrace`, `process_vm_readv`, `process_vm_writev`.

Linux only grants the CPUs of the process's *cpuset*, so in a container the result can have fewer CPUs than
asked for. That is accepted as long as the excluded ones are gone.

For itself, CoreGUI reads the CPU layout in `/sys/devices/system/cpu` and `/etc/os-release`, uses the session
D-Bus for the tray icon and notifications, and writes:

- `~/.config/coregui/config`, and `coregui.log` next to it if you turn the log on;
- `~/.config/autostart/coregui.desktop`, only with *Start with system*;
- `$XDG_RUNTIME_DIR/coregui.lock`, a lock for one instance per user;
- `~/.cache/coregui/diagnostics.txt`, only when you choose *Save diagnostics*.

### 4. When something else changes the affinity

If CS2 loses the affinity 3 times within a minute, another program wants a different one. CoreGUI says so and
waits 30 seconds before the next attempt, then 1, 2, 4 and at most 5 minutes. When its change lasts for a
minute, everything is back to normal. *Try again* and choosing another option skip the wait.

### 5. Pause and exit

Pausing or exiting gives CS2 back the affinity it had before CoreGUI changed it, but only if it still has the
one CoreGUI set: anything else is somebody's newer choice.

If CoreGUI is ended by force (Task Manager, a crash, a power cut) it cannot do that, and CS2 keeps the reduced
affinity **until it closes**. The affinity is never saved in the game or in Windows, so the next start of
CS2 is normal.

## Same class of tool as VibranceGUI

| | VibranceGUI | CoreGUI |
|---|---|---|
| Detects the game by | its process (when its window is in focus) | its process name |
| Changes | display vibrance, through the GPU driver's public API (NVIDIA NVAPI / AMD ADL) | CPU affinity, through the OS's public API (`SetProcessAffinityMask` / `sched_setaffinity`) |
| Reads or writes game memory | No | No |
| Injects code or hooks the game | No | No |
| Same effect done by hand with | NVIDIA / AMD control panel | Task Manager → Details → Set affinity |

Both are external tools that change a **system** setting while the game runs. Neither interacts with
the game itself.

## Check it yourself

Every call to the game's process is in [`platform_windows.go`](../platform_windows.go) and
[`platform_linux.go`](../platform_linux.go). To confirm there is no memory access anywhere in the code:

```sh
grep -rnE "ReadProcessMemory|WriteProcessMemory|VirtualAllocEx|CreateRemoteThread|VM_READ|VM_WRITE|ptrace|process_vm_|/mem\b" \
  --include=*.go --exclude='*_test.go' . | grep -vE '^[^:]+:[0-9]+:\s*//'
# no output: the only matches are comments stating these are NOT used
```

A test does the same on every change (`go test -run 'Forbidden|Rights' .`): it fails if one of these APIs or a network
package appears in the code, or if the access mask is not `0x1200`.

Release binaries are built by GitHub Actions from the tagged source ([workflow](../.github/workflows/release.yml)),
and each release includes `SHA256SUMS.txt` so you can verify your download:

```powershell
Get-FileHash .\coregui.exe -Algorithm SHA256
```

A checksum only shows that the download is the file of the release page. From 1.1.0 on, there is also a signed statement
(*attestation*) that the file was built by this repository's workflow from a given commit. To check it with the
[GitHub CLI](https://cli.github.com):

```sh
gh attestation verify coregui.exe --repo fanti1/core-gui
```

## Diagnostics and log

*Copy diagnostics* puts a short text in the clipboard: version, system, CPUs by core, the chosen option and its
masks, the current state, the last error and the last 30 events. The optional log has the same events in a file,
`coregui.log`, which is replaced at 256 KB (the previous one is kept as `coregui.log.old`). It is off by default.
Neither has user names, paths or other programs, and nothing is ever sent anywhere.

## Accessibility

- **Keyboard:** Tab and Shift+Tab move, the arrows choose an option, Space or Enter activates, Esc goes back or
  closes to the tray (it minimizes if *Close to tray* is off). The focus is visible once a key was used.
- **Screen readers:** the window draws itself, so each control has a native `BUTTON` behind it that draws
  nothing and gives UI Automation the name, the role and the state. The status is a native text. Changes of the
  status are not announced by themselves: move to the text to hear it.
- **Colors:** 4.5:1 for text and 3:1 for controls, checked by a test. Removed CPUs also have a slash. With a
  Windows contrast theme, the window uses the colors of the theme.

## Performance

Measured with [`scripts/bench.ps1`](../scripts/bench.ps1) and its method on a Ryzen 7 9800X3D (16 threads),
Windows 11, app in the tray, with 1.0.0 running at the same time for a fair comparison:

| | CPU | 1.0.0 | RAM (working set) | 1.0.0 |
|---|---|---|---|---|
| Waiting for CS2 | 0.09% of one core (≈55 ms of CPU per minute) | 0.10% | 12.8 MB | 12.2 MB |
| CS2 open (verifying every 3 s) | less than 0.01% of one core (≈3 ms per minute) | less than 0.01% | 12.8 MB | 12.3 MB |

Once the window has been opened, the memory is about 17 MB (16.4 MB in 1.0.0), also after closing it to the tray.

- CPU is measured in exact CPU cycles (`QueryProcessCycleTime`); Windows' usual CPU-time counter has
  ~15 ms resolution and reports 0 for a process this quiet. The result varies by about a third between runs.
- While CS2 is open, CoreGUI only re-checks the known process instead of scanning the process list, so
  it is cheapest exactly while you play.
- The Windows build has no GUI framework: the window is drawn with plain Win32/GDI, and the tray icon
  uses `Shell_NotifyIconW` directly. The `.exe` has 2.7 MB.

Run `pwsh scripts\bench.ps1` (after building `dist\coregui.exe`) to reproduce it. It refuses to run while
CS2 is open and only stops the processes it started.

## Build from source

Requires [Go](https://go.dev) 1.26+, which downloads the exact version in `go.mod` by itself.

```sh
go test ./...
go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/coregui.exe .                 # Windows
CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags "-s -w" -o dist/coregui-linux-amd64 .  # Linux
```

`go generate` redraws the icon and the Windows resource (icon, manifest and version) with no external tools. The result is
the same on every system, and CI checks that the committed files match it. The tests start fake processes called `cs2` and
never touch a real one.

## Releases

Pushing a tag `vX.Y.Z` makes GitHub Actions run every check on Windows and Linux, build both binaries with the
version in them, attest them and publish a GitHub Release with `coregui.exe`, `coregui-linux-amd64` and
`SHA256SUMS.txt`. Only the job that publishes has write access, and it runs no code from the repository.

```sh
git tag v1.2.3
git push origin v1.2.3
```

## Code signing

The `.exe` is not signed, so Windows SmartScreen warns about each new version until enough people have used it. The
options for a project like this one, looked up in December 2026 (prices change):

| Option | Cost | Publisher shown | Notes |
|---|---|---|---|
| [SignPath Foundation](https://signpath.org/terms) | Free for open source | SignPath Foundation | Needs approval, an open source license, builds made from the public repository and a mention of the program. Fits the current release workflow. |
| [Certum Open Source](https://shop.certum.eu/open-source-code-signing-on-simplysign.html) | About €49 per certificate | *Open Source Developer* + legal name | Checks the identity of a person. Signing goes through their cloud service. |
| [Azure Artifact Signing](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/code-signing-options) | About US$10 a month | Legal name or company | Individuals only from the USA and Canada. |
| OV certificate from another authority | Hundreds of dollars a year | Legal name or company | The key must be in a hardware token or a cloud service. |

None of them removes the SmartScreen warning at once: the reputation grows with use, but a signature lets it carry over
to the next version. SignPath Foundation is the one that costs nothing and does not show a legal name.

## Code layout

The logic is in `internal/`, without system calls. One goroutine owns the state (`internal/app`), and the window and the
tray only draw the snapshots it publishes.

| Path | What it does |
|---|---|
| `main.go` | Entry point |
| `internal/cpu` | CPU masks, physical cores and the options to remove |
| `internal/enforcer` | State machine: find, apply, verify, conflicts, pause and restore |
| `internal/app` | Owner of the state: settings, notices and the enforcer |
| `internal/config`, `internal/autostart`, `internal/logfile` | Settings file, start with the system, optional log |
| `internal/ui` | Texts, layout, colors, keyboard order and diagnostics, as pure functions |
| `internal/i18n` | The 10 languages |
| `internal/canvas`, `internal/icon` | Anti-aliased drawing and the app icon |
| `internal/golden` | Compares images in tests |
| `platform_windows.go`, `platform_linux.go` | Process list, affinity, CPU layout, single instance, autostart |
| `window_windows.go`, `controls_windows.go`, `theme_windows.go` | Settings window, its native controls, system colors and clipboard |
| `tray_windows.go`, `tray_linux.go`, `notify_linux.go` | Tray icon, menu and notifications |
| `audit_test.go`, `integration_test.go` | Forbidden APIs, and tests with real processes |
| `tools/genicon` | Generates `assets/icon.png` and the Windows `.syso` resource |
