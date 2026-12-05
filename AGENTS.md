# AGENTS.md

Rules for anyone changing ScreenOps, people and coding assistants alike. Tool-specific files (for example a git-ignored `CLAUDE.md`) only import this file and add tool notes; they never redefine these rules.

ScreenOps is a Windows 11 app that manages multi-monitor layouts and display profiles: it reads and changes the topology (on/off, primary, resolution, refresh rate, rotation, position) and switches between saved profiles with validation, confirmation and automatic rollback. See [README.md](README.md) and [docs/architecture.md](docs/architecture.md).

## Stack

| Layer | Choice |
|---|---|
| Language | Go 1.27.x (`go.mod`) |
| Desktop shell | Wails **v3.1.0**. Do not use Wails v2 documentation or APIs. |
| Native | `golang.org/x/sys/windows`, Win32, CCD API (`QueryDisplayConfig`, `SetDisplayConfig`, `DisplayConfigGetDeviceInfo`) |
| Frontend | React, TypeScript (strict), Vite, Tailwind CSS v4, shadcn/ui; npm |
| Persistence | Local JSON under `%APPDATA%\ScreenOps`, atomic writes, versioned schema |
| Logging | `log/slog`, local files only |
| Platform | Windows 11 amd64, interactive user session, no admin rights, no CGO |

Changing any of these needs a discussion in an issue first.

## Layout

```
main.go, *.go               Wails app (GUI subsystem)
cmd/screenops-cli/          command-line tool (same core)
internal/display/           domain types, Manager, PlanChange, Provider interface
internal/recovery/          apply pipeline: lock, snapshot, confirm, rollback
internal/profiles/          profile model, storage, matching
internal/templates/         profile templates
internal/settings/          settings.json, hotkeys
internal/platform/          OS selection by build tags
internal/platform/windows/  CCD/Win32/DDC implementation (+ win32/ raw bindings)
services/                   thin Wails-bound services for the frontend
frontend/                   React app
build/                      Wails build files, installer, release script, logo
```

- Business rules never call Win32 directly; everything native goes through `internal/platform/windows`.
- Only `internal/platform/<os>/` imports OS APIs. Entry points use `internal/platform`; new logic goes into OS-neutral packages. `wails3 task check:portability` (Linux cross-compile) must stay green.
- The frontend never touches Windows APIs; it calls Go services through Wails bindings.
- The GUI and the CLI share the same core packages.
- Add an interface only when there is a second implementation (the in-memory display provider for tests is one). No DI frameworks, no speculative abstractions, no empty directories.

## Rules

1. Read the existing code before changing it.
2. Never invent functions, constants, struct layouts or API behavior. Check Win32 bindings against Microsoft's documentation and the Windows SDK headers, and cite the source in a comment.
3. Prefer simple, idiomatic Go and the standard library. New dependencies need a reason and a pinned version.
4. No silent fallbacks that hide errors. Errors say what failed; Win32 errors carry the API name and status code.
5. No fake data presented as real in the app.
6. Run `gofmt`, `go vet`, `go test ./...` and, when the frontend changed, `npm run typecheck` and `npm test` in `frontend/` (or `wails3 task check` for all of them).
7. Do not claim something works without evidence. Say whether it is implemented, unit-tested, or checked on real hardware.
8. Never change the real display configuration while developing (any `SetDisplayConfig` without `SDC_VALIDATE`, `ChangeDisplaySettingsEx`, DDC/CI writes) unless the person at the machine has asked for it.
9. Keep `CHANGELOG.md` (`Unreleased`) and the docs in step with the code.

## Display safety

- Every change: re-read the topology → snapshot → own rules → `SDC_VALIDATE` → at least one active display → persist the snapshot → apply temporarily → re-read and compare → confirmation with timeout (15 s by default) → rollback if not confirmed.
- Rollback never depends on the UI being visible. `screenops-cli recover` must keep working.
- Changes are serialized across all ScreenOps processes.
- Never promise recovery if the physical topology changed in between.
- Monitor identity never relies on one identifier (`\\.\DISPLAYn`, array index, position, friendly name, adapter LUID). When two monitors cannot be told apart, ask the user; never guess.

## Tests

- Unit tests use the in-memory display provider (`internal/display/displaytest`). They do not prove hardware compatibility.
- Every native struct has size and offset tests against the SDK values.
- Hardware tests are read-only and opt-in (build tag `hwread`).
- Test data uses fictional monitors; never commit real serial numbers, device paths or IDs.

## Conventions

- English for code, comments, commits and docs. Comments explain why, not what changed or which ticket asked for it.
- Conventional Commits (`feat(display): …`, `fix(win32): …`, `docs: …`, `test: …`, `chore: …`), small and coherent. No AI attribution lines (`Co-Authored-By` for a tool, "Generated with …").
- Branches: `main` always builds; work on `feat/…`, `fix/…`, `docs/…`, `chore/…`.
- SemVer tags `vX.Y.Z[-rc.N]`; the version is injected at build time. The JSON schema version is independent of the app version.
- Changelog: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
- Frontend: function components, Tailwind tokens from [DESIGN.md](DESIGN.md), shadcn/ui components, everything usable with the keyboard. Read DESIGN.md before UI work.
- Visible text: every text the app shows is a key in `frontend/src/i18n/`, written in English and Brazilian Portuguese (glossary in DESIGN.md §10). Go never builds sentences for the app: it sends data (a kind and values) and the frontend words it; English `String()` methods are for the CLI and the log. The few texts Windows draws (tray tooltip, file dialogs, window titles) are in `nativetext.go`; the installer's in `build/windows/nsis/lang.nsh`.

## Environment

Development happens natively on Windows; Smart App Control must be off because it blocks locally built executables. See [docs/setup-windows.md](docs/setup-windows.md).
