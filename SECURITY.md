# Security

## Reporting a problem

Report it privately at **[Security → Report a vulnerability](https://github.com/fanti1/core-gui/security/advisories/new)**,
not in a public issue. If that page is not available, open an issue that only asks for a private
contact, without details.

Say which version it is, what an attacker can do and how to reproduce it. Only the latest release gets
fixes. This is a project maintained in free time, so there is no guaranteed response time.

## What CoreGUI can and cannot do

- It runs as a normal user and never asks for administrator rights.
- It opens `cs2.exe` with the access mask `0x1200` at most: change scheduling settings and read basic
  information. With that handle, Windows refuses any access to the game's memory. A test fails if the
  mask changes or if an API that reads, writes or debugs another process appears in the code.
- It has no network access, no telemetry and no automatic updates.

The exact calls are in the [technical page](docs/TECHNICAL.md#how-it-works-bit-by-bit).

## Threat model

CoreGUI protects its user from other people's mistakes and from tampered downloads. It does **not** try
to stop a program that already runs with the user's account: such a program can do everything that
CoreGUI can, without it.

| Threat | What happens | What remains |
|---|---|---|
| **Tampered settings file** | It is only data: a few known words and numbers. Reading stops at 64 KB, unknown values are ignored, and a mode only selects one of three fixed options. The parser is fuzzed. | Somebody with write access to your profile can change your options. |
| **A fake process called `cs2.exe`** | CoreGUI changes its CPU affinity, like Task Manager would, and nothing else. It never runs it, reads its memory or sends it anything. The program belongs to the same user, or access is denied. | The fake loses one or two cores. The window shows its PID. |
| **A PID reused by another program** | The name and the creation time are checked on the same handle that makes the change, so the change cannot reach another program. On Linux, which has no handle here, they are checked right before the change. | On Linux, a window of microseconds. |
| **Hijacked autostart path** | The Windows entry is per user, has the full path in quotes and no shell. The Linux entry is escaped as the desktop entry specification says. If the entry points to another file, the window says so. | If `coregui.exe` is in a folder that others can write to, they can replace it. Keep it in a folder of your own. |
| **DLL hijacking** | System libraries are loaded from `System32` only, never from the folder of the `.exe` or the current one, and there are no other DLLs. | The libraries Windows itself loads before the program starts follow Windows' own rules. |
| **Tampered release** | Releases are built by GitHub Actions from the tag. Actions are pinned by hash, only the publishing job can write, and it runs no code from the repository. Each binary has a SHA-256 and a signed attestation ([how to check](docs/TECHNICAL.md#check-it-yourself)). | Somebody who controls the GitHub account can publish anything. The binaries are not signed for Windows yet ([options](docs/TECHNICAL.md#code-signing)). |
| **Another local user blocks the app** | The single-instance lock is per session on Windows and per user on Linux, where symbolic links are refused. | None known. |
| **Personal data in a log or a bug report** | The log is off by default, stays in the settings folder and is limited to two files of 256 KB. The log and the copied diagnostics have no paths, user names or lists of programs. | They have your CPU layout, system version and the times when CS2 was opened. Read them before sharing. |
