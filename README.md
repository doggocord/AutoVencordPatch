# AutoVencordPatch

Windows auto-patcher that keeps a local Vencord installation patched through Discord updates.

Watches `%LOCALAPPDATA%\Discord\app-*` for new Discord builds, waits for the update to finish writing, then kills Discord, rebuilds Vencord from source if local user plugins are missing, re-applies the patch through `%LOCALAPPDATA%\bettervencordpatch\vencordinstaller.exe`, and relaunches Discord. It also pulls and rebuilds the local Vencord checkout every 6 hours so the build stays current.

Source in this repo is based on the autopatcher from [BetterVencordPatch](https://github.com/AaronWijesinghe/BetterVencordPatch) (Aaron Wijesinghe), extended to keep local user plugins in the Vencord build and to handle new Discord versions by polling instead of `fsnotify`.

## Requirements

- Windows 10/11, Go 1.25.2+
- `VENCORD_USER_DATA_DIR` set to your local Vencord checkout (for example `C:\Users\konix\Documents\Vencord`), with `git`, `pnpm`, and `node` on `PATH`
- `%LOCALAPPDATA%\bettervencordpatch\vencordinstaller.exe` present (the headless Vencord installer)

## Build

```bat
go build -ldflags="-H=windowsgui -X main.branch=stable" --tags avp_win -o autovencordpatch.exe
```

`main.branch` accepts `stable`, `ptb`, or `canary`. The `--tags avp_win` build tag selects the Windows implementation.

## Install

Place `autovencordpatch.exe` in:

```
%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\
```

It runs silently at logon with no console window.

## Behavior

- Polls every 5 seconds; skips versions already attempted within 120 seconds
- Checks that `dist/patcher.js` and `dist/renderer.js` in `VENCORD_USER_DATA_DIR` contain local user plugin code (`NitroSniper`); if not, runs `node scripts/build/build.mjs`
- Checks `git fetch origin` / `git rev-list --count HEAD..origin/main` every 6 hours; when behind, runs `git pull --ff-only`, `pnpm.cmd install --frozen-lockfile`, and `pnpm.cmd build`
- Detects a new unpatched `app-*` directory, waits until its total size is stable for 2 seconds, then kills Discord, ensures the build, runs the installer, and relaunches Discord

## License

GPL-3.0 — see LICENSE.
