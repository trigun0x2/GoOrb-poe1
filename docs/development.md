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

## Release process

The [maintainer](https://github.com/trigun0x2) manages the repository and initiates releases. Review proposed code, dependency changes and workflow changes before including them in a release. The [privacy policy](../PRIVACY.md) describes the desktop app’s network access and local storage.

1. **Prepare the source.** Work on `dev` and merge it into `master` once CI passes. To release, raise `Number` in [the version file](../internal/version/version.go), run `.\tools\build-resources.ps1` and describe the changes in `docs/releases/vX.Y.Z.md` before merging. Without that file the notes list the commits since the previous tag. **Merging a new version into `master` publishes it.** Merges that keep the version only run the checks.
2. **Verify the build.** [Windows CI](../.github/workflows/ci.yml) runs lint, checks modules, regenerates the resource and compares it with the tracked copy, tests the packages and builds the application. The release job also requires successful govulncheck and CodeQL jobs. Review CodeQL alerts separately in GitHub Security. A completed analysis can still report findings.
3. **Tag and package.** The release job creates the annotated tag and runs `.\dev.ps1 package` on a fresh checkout. The build targets Windows amd64 with CGO disabled, read-only module resolution, trimmed paths and no VCS stamping. Packaging checks the EXE product name, filename and versions, verifies dependency notices and creates the ZIP and SHA-256 manifest.
4. **Attest and publish.** The [publisher](../tools/publish-release.ps1) verifies the tag and its ancestry on `master` before packaging. The job creates GitHub build provenance for the EXE, ZIP and SHA-256 manifest, then pushes the tag and uploads those files to a draft. It verifies remote hashes before publishing. Only the release job can write repository contents or attestations. VirusTotal links use the EXE hash without uploading files.

### Verify build provenance

For releases that link to this section, download the file and run the following command using an authenticated, up-to-date [GitHub CLI](https://cli.github.com/). You can also replace the filename with `GoOrb-windows-amd64.zip` or `SHA256SUMS.txt`.

```powershell
gh attestation verify .\GoOrb.exe --repo trigun0x2/GoOrb-poe1 --signer-workflow trigun0x2/GoOrb-poe1/.github/workflows/ci.yml --source-ref refs/heads/master
```

Verification checks the file digest against the GitHub workflow and source branch. Earlier releases, including v1.6.1, have no such attestation. This check does not scan for malware or provide a Windows Authenticode signature.

### Verify a build locally

Use the exact tag and Go toolchain that produced the release. For a checkout containing this build process, run the following in a clean working tree. Packaging replaces any existing local package for that version.

```powershell
.\tools\build-resources.ps1
git diff --exit-code -- internal/desktop/icon_windows_amd64.syso
.\dev.ps1 check
.\dev.ps1 package
```

Compare both hashes printed by the script with the same tag’s published `SHA256SUMS.txt`. Investigate any differences before distributing the build. A local build of a later commit can differ even if the version string is unchanged.

The [resource generator](../tools/build-resources.ps1) runs go-winres v0.3.3 against the [metadata](../internal/desktop/assets/winres.json) and the existing ICO. Both version fields come from GoOrb’s release number. Ordinary Go builds use the tracked resource directly. Run [build-icon.ps1](../tools/build-icon.ps1) only when replacing the source image.

## Dictionaries and licenses

The Windows builds use the checked-in dictionaries. Review dictionary updates as
data changes and run the offline audit below before replacing a release.

| Component | Behavior |
|---|---|
| [Base names](../internal/item/bases.txt) and [translations](../internal/item/names-ru.tsv) | Ambiguous translations do not select an arbitrary English base. |
| [Modifiers](../internal/item/stats.tsv) | Unsupported combinations remain visible without a search filter. |
| [Unique variants](../internal/item/variants.tsv) | Choices use the item name, base and full Trade ID. Unknown properties do not become variants by default. |
| [Gems](../internal/item/gems.tsv) | Transfigured and Vaal gems use the base gem type and a Trade discriminator. |
| [Exchange items](../internal/market/exchange.tsv) | English names, metadata IDs and Trade tags. Entries without a metadata ID match by Trade tag. |

### Updating the dictionaries

The [generator](../tools/dictionaries/main.go) reads local snapshots and never uses the network:

- `-apt`: a directory with `en` and `ru` folders holding `items.ndjson`, `stats.ndjson` and `client_strings.js` from [Awakened PoE Trade](https://github.com/SnosMe/awakened-poe-trade) (`renderer/public/data`, MIT).
- `-pob`: the unique item `.lua` files from [Path of Building Community](https://github.com/PathOfBuildingCommunity/PathOfBuilding) (`src/Data/Uniques`, MIT).
- `-repoe`: one or more comma-separated `base_items.json` files from RePoE, first match wins.

```powershell
go run ./tools/dictionaries -apt D:\data\apt -pob D:\data\pob -repoe D:\data\base_items.json
go test ./internal/item ./internal/trade ./internal/market
```

GoOrb computes [preset intervals](../internal/trade/presets.go) from individual roll ranges
and [equipment bounds](../internal/trade/properties.go) from changes to the displayed value.
The benchmark comparison uses a separate EE2 checkout only to measure that application.

GoOrb's original code and documentation are available under the [MIT License](../LICENSE).
Third-party assets and dependencies retain their own terms.
The standalone EXE displays the MIT notice, [Montserrat OFL](../internal/desktop/assets/montserrat/OFL.txt)
and [Go BSD notice](../internal/desktop/assets/Go-LICENSE.txt) with `GoOrb.exe -licenses`.
The ZIP includes the same texts and the privacy policy. Packaging checks that the Go toolchain,
`golang.org/x/sys` and `golang.org/x/oauth2` still share the embedded notice.
Review notices when updating or adding dependencies. Game data and currency
icons belong to Grinding Gear Games and remain subject to [GGG's terms](https://www.pathofexile.com/legal/terms-of-use-and-privacy-policy).

## Offline catalog audit

Run `.\dev.ps1 coverage -Catalog D:\data\catalog` from the repository root.
With a snapshot path saved in the Git-ignored file `dist/dev/catalog.path`,
you can run `.\dev.ps1 coverage` without arguments.
The command reads six TSVs and validates their headers and counts against
`summary.json`. It writes local, Git-ignored reports under `reports/`. An input
or execution error fails the command. Coverage gaps are findings and allow
the audit to finish. No game installation, images, credentials or Trade requests
are needed. The command leaves the embedded dictionaries and EXE untouched.

Read `reports/summary.txt` by row. The denominators differ and must not be added.

| Report | What a row means |
|---|---|
| missing-bases.tsv | A distinct nonempty English base name is absent from bases.txt. The catalog includes internal and obsolete entries. English clipboard input can still pass through. |
| missing-uniques.tsv | A UniqueStashLayout word row has no exact English match in the UNIQUE dictionary. |
| missing-translations.tsv | A named base or stash unique does not resolve from its RU field to its EN name through item.Parse. Untranslated names can pass unchanged. |
| missing-currency.tsv | An Exchange entry lacks a history ID, has a different name for its ID or fails local lookup. Manual rates can still work. |
| missing-stats.tsv | A distinct stat used in ranges.tsv has no CSD reference in one language, across all domains including monsters. |
| unverified-stats.tsv | Outside the item sample, compound description, unsupported directive or no intersecting roll. |
| missing-trade-ids.tsv | A rendered game sample failed local ID resolution. The site may have no corresponding filter. |
| ambiguous-stats.tsv | Several stat keys share a template in the same context or the embedded dictionary has duplicate keys. |
| clipboard-loss.tsv | The isolated modifier resolves but a full synthetic clipboard item loses it or changes its kind. |
| unresolved-templates.tsv | An embedded example fails both full and isolated parsing. Check fixed numbers and context before labeling a regression. |
| invalid-filters.tsv | A resolved example fails serialization, produces different IDs or loses exact numeric bounds. |

Game samples use one integer from the intersection of a roll and a simple
single-stat CSD condition. "CSD retained in parsed item" counts samples kept
as a nonempty modifier even without a filter. "CSD sample total" counts
samples resolved to a local Trade ID. Sources are implicit mods linked from bases and
ITEM prefixes, suffixes and unique mods. The audit handles plain values,
negation and canonical lines. It reports unsupported cases separately. The
embedded pass replaces each # with 12 in stats.tsv.
Synthetic ring and sword headers exercise the relevant parser branches.
The test enables the matching row in exact mode and checks the JSON from
trade.Search.Payload against the embedded IDs or, for game samples, the
IDs resolved by the parser. This checks local consistency. It cannot certify
server acceptance, the correct Trade ID or whether a roll can spawn on a
specific base. Reports can overlap and describe samples, not distinct bugs.

## Push or release

Choose one command. Both operations run checks and build before pushing. Add `-DryRun` to preview the target and file list without making changes or contacting the remote. Use `-All` only after reviewing all changes, including deletions and new files outside .gitignore. Otherwise, stage the intended files with Git first and leave no unstaged changes.

```powershell
.\dev.ps1 push                                    # Push existing commits
.\dev.ps1 push -All -Message "Fix item filters"    # Commit and push the current branch
.\dev.ps1 release -All -DryRun                     # Preview the next patch
.\dev.ps1 release -All -Message "Fix item filters" # Commit, tag and push from master
```

By default, `release` increments the patch number in `internal/version/version.go`. Use `-Version 1.4.0` to select a higher version. The commit message becomes the release notes unless you supply a UTF-8 Markdown file with `-NotesFile dist/notes.md`. The tag and branch are pushed together, and CI publishes that tag.

If an upload is interrupted, rerun the failed job. A mismatched asset requires manual review.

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

The Windows security jobs run on pushes to `dev` and `master`, pull requests into `dev` or `master`, manual CI runs and every Tuesday at 05:27 UTC. To reproduce the dependency scan on Windows, run `go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...` from the repository root. CodeQL builds the Windows packages and uploads its analysis to GitHub code scanning.

[Dependabot](../.github/dependabot.yml) checks Go modules and GitHub Actions weekly on Mondays. Review proposed updates before merging. Check tool versions pinned in shell commands separately.

[CI](../.github/workflows/ci.yml) runs separate lint and test/build jobs on Windows for pull requests into and pushes to `dev` and `master`. A Windows runner includes the files ending in `_windows.go` and tests the actual resource linkage.

Use `golangci-lint fmt main.go internal tools` to apply the formatters. The [lint configuration](../.golangci.yml) excludes one Win32 call from `errcheck`. The last-error value from `LazyProc.Call` can be non-nil on success. Check the primary return value according to the called Win32 function.
