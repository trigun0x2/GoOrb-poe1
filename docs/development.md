# Developing GoOrb

Run [dev.ps1](../dev.ps1) from the repository root on Windows x64 with PowerShell 5.1 or later, Git and the Go version in [go.mod](../go.mod). Run `.\dev.ps1` for help. If golangci-lint is missing from PATH, the script downloads v2.16.0 into `dist/devtools` and verifies its SHA-256. The compiler links the checked-in icon and embeds the fonts and currency images.

```powershell
.\dev.ps1 build    # Replace the root GoOrb.exe when closed
.\dev.ps1 run      # Build and start or restart the local app
.\dev.ps1 demo     # Show a sample item without game input
.\dev.ps1 check    # Verify modules, lint, vet and run tests
.\dev.ps1 package  # Build the current version under dist/packages/vX.Y.Z
```

Close pinned panels and finish editing before restarting. The previous binary is saved as `dist/dev/GoOrb.previous.exe`. Use `fmt`, `lint` and `test` for individual tasks. See the [Windows test guide](benchmarks.md#development) for interactive tests and asset generation.

## Push or release

Choose one command. Both operations run checks and build before pushing. Add `-DryRun` to preview the target and file list without making changes or contacting the remote. Use `-All` only after reviewing all changes, including deletions and new files outside .gitignore. Otherwise, stage the intended files with Git first and leave no unstaged changes.

```powershell
.\dev.ps1 push                                    # Push existing commits
.\dev.ps1 push -All -Message "Fix item filters"    # Commit and push the current branch
.\dev.ps1 release -All -DryRun                     # Preview the next patch
.\dev.ps1 release -All -Message "Fix item filters" # Commit, tag and push from master
```

By default, `release` increments the patch number in `internal/version/version.go`. Use `-Version 1.4.0` to select a higher version. The commit message becomes the release notes unless you supply a UTF-8 Markdown file with `-NotesFile dist/notes.md`. The tag and branch are pushed together.

On a tag push, [GitHub Actions](https://github.com/ward-sentry/GoOrb/actions/workflows/ci.yml) checks and rebuilds the tagged sources. The job uses GitHub's built-in token to upload the EXE, ZIP with licenses and SHA256SUMS.txt to a draft. It verifies the uploaded hashes before publishing. VirusTotal gets a hash lookup link only. If an upload is interrupted, rerun the failed job for the same tag. A mismatched asset requires manual review.

## Where to make changes

| Area | Responsibility |
| --- | --- |
| [main.go](../main.go) | Parse command-line flags and start the desktop app. Keep the executable at the module root so builds and existing updates use the same binary identity. |
| [desktop](../internal/desktop) | Own the Win32 thread, windows, keyboard hooks, tray and embedded assets. |
| [config](../internal/config) | Load and validate startup settings, league choices and rate-limit preferences. |
| [item](../internal/item) | Parse English and Russian item text into a common model. |
| [trade](../internal/trade) | Choose filters, build search payloads and interpret listings. |
| [market](../internal/market) | Make market requests and manage cookies, cached results and rate limits. |
| [poeauth](../internal/poeauth) | Handle the optional OAuth profile check. |
| [localfile](../internal/localfile) | Write temporary files and replace saved files after a successful write. |
| [update](../internal/update) and [version](../internal/version) | Check releases, verify the EXE, install updates and report the current version. |

## Following a price check

1. [Input](../internal/desktop/input_windows.go) receives the shortcut and waits for the item text. [Overlay](../internal/desktop/overlay_windows.go) parses the item, creates a search and positions the window.
2. [Panel controls](../internal/desktop/panel_windows.go) change the search. [Offers](../internal/desktop/offers_windows.go) schedules work through the market client.
3. Background workers pass results to the UI thread through a channel and a window message. [Window events](../internal/desktop/events_windows.go) dispatch the result. Keep the generation and request checks so late responses cannot overwrite another item.
4. [Rendering](../internal/desktop/render_windows.go) and the [price table](../internal/desktop/prices_windows.go) draw the current state. Holding Alt temporarily hides the window. Closing it clears the search.

## Continuous integration

[CI](../.github/workflows/ci.yml) runs separate lint and test/build jobs on Windows for pull requests into `master` and pushes to `master`. A Windows runner includes the files ending in `_windows.go` and tests the actual resource linkage.

Use `golangci-lint fmt main.go internal tools` to apply the formatters. The [lint configuration](../.golangci.yml) excludes one Win32 call from `errcheck`. The last-error value from `LazyProc.Call` can be non-nil on success. Check the primary return value according to the called Win32 function.
