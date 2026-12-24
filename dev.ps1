#requires -Version 5.1
[CmdletBinding()]
param(
    [Parameter(Position=0)]
    [ValidateSet('help','build','run','demo','fmt','lint','test','check','coverage','package','push','release')]
    [string]$Task = 'help',
    [string]$Message,
    [string]$Version,
    [string]$NotesFile,
    [string]$Catalog,
    [switch]$All,
    [switch]$CheckTrade,
    [switch]$DryRun
)

$ErrorActionPreference = 'Stop'
$versionFile = Join-Path $PSScriptRoot 'internal/version/version.go'
$resourceFile = Join-Path $PSScriptRoot 'internal/desktop/icon_windows_amd64.syso'
$output = Join-Path $PSScriptRoot 'dist/dev'
$utf8 = [Text.UTF8Encoding]::new($false)

function Invoke-Tool {
    param([string]$Name)
    & $Name @args
    if ($LASTEXITCODE -ne 0) { throw "$Name failed (exit $LASTEXITCODE)." }
}

function Get-Linter {
    $installed = Get-Command golangci-lint.exe -CommandType Application -ErrorAction SilentlyContinue
    if ($installed) { return $installed.Source }
    $tools = Join-Path $PSScriptRoot 'dist/devtools'
    $name = 'golangci-lint-2.16.0-windows-amd64'
    $path = Join-Path $tools "$name/golangci-lint.exe"
    if (!(Test-Path -LiteralPath $path)) {
        New-Item -ItemType Directory -Force -Path $tools | Out-Null
        $zip = Join-Path $tools "$name.zip"
        Invoke-WebRequest -UseBasicParsing -Uri "https://github.com/golangci/golangci-lint/releases/download/v2.16.0/$name.zip" -OutFile $zip
        if ((Get-FileHash -LiteralPath $zip).Hash -ne '56481aba18cd0c47d93598c85e369090375e83c0ee1da0b4e08f381d6cec8219') {
            throw 'Unexpected golangci-lint archive SHA-256.'
        }
        Expand-Archive -LiteralPath $zip -DestinationPath $tools -Force
    }
    if ((Get-FileHash -LiteralPath $path).Hash -ne 'BB253754DBA95383312641B3AFAE5CDE1F9003A7D36E1A9CC4BB0F9A62033B2C') {
        throw "Unexpected golangci-lint binary at $path."
    }
    return $path
}

function Invoke-Checks {
    Invoke-Tool go mod verify
    Invoke-Tool (Get-Linter) run ./...
    Invoke-Tool go vet ./...
    Invoke-Tool go test -mod=readonly -count=1 ./...
}

function Build-Binary([string]$Directory, [string]$ExpectedVersion) {
    New-Item -ItemType Directory -Force -Path $Directory | Out-Null
    $exe = Join-Path $Directory 'GoOrb.exe'
    Invoke-Tool go build -mod=readonly -buildvcs=false -trimpath -ldflags '-s -w -H=windowsgui' -o $exe .
    $info = [Diagnostics.FileVersionInfo]::GetVersionInfo($exe)
    if ($info.ProductName -cne 'GoOrb' -or $info.OriginalFilename -cne 'GoOrb.exe' -or
        $info.ProductVersion -cne $ExpectedVersion -or $info.FileVersion -cne $ExpectedVersion) {
        throw 'Unexpected Windows metadata. Run .\tools\build-resources.ps1 before building.'
    }
    Write-Host "Built $exe"
}

function New-Package([string]$Tag) {
    $dir = Join-Path $PSScriptRoot "dist/packages/$Tag"
    Build-Binary $dir $Tag.Substring(1)
    # The runtime and both linked modules share the same BSD notice.
    $goLicense = 'internal/desktop/assets/Go-LICENSE.txt'
    $expected = (Get-Content -LiteralPath $goLicense) -join "`n"
    $sources = @(Invoke-Tool go env GOROOT)
    $sources += @(Invoke-Tool go list -mod=readonly -m -f '{{.Dir}}' golang.org/x/sys golang.org/x/oauth2)
    foreach ($source in $sources) {
        $notice = Join-Path $source 'LICENSE'
        if (((Get-Content -LiteralPath $notice) -join "`n") -cne $expected) {
            throw "Review embedded Go license before packaging: $notice"
        }
    }
    $zip = "$dir/GoOrb-windows-amd64.zip"
    # Keep timestamps stable so a retried release can verify an already uploaded ZIP.
    Add-Type -AssemblyName System.IO.Compression
    $files = "$dir/GoOrb.exe",'LICENSE','PRIVACY.md',$goLicense,'internal/desktop/assets/montserrat/OFL.txt'
    $stream = [IO.File]::Create($zip)
    try {
        $archive = [IO.Compression.ZipArchive]::new($stream, [IO.Compression.ZipArchiveMode]::Create)
        try {
            foreach ($file in $files) {
                $entry = $archive.CreateEntry((Split-Path $file -Leaf))
                $entry.LastWriteTime = [DateTimeOffset]::new(2000,1,1,0,0,0,[TimeSpan]::Zero)
                $source = [IO.File]::OpenRead((Resolve-Path -LiteralPath $file).Path)
                try {
                    $dest = $entry.Open()
                    try { $source.CopyTo($dest) } finally { $dest.Dispose() }
                } finally { $source.Dispose() }
            }
        } finally { $archive.Dispose() }
    } finally { $stream.Dispose() }
    $sums = foreach ($file in 'GoOrb.exe','GoOrb-windows-amd64.zip') {
        (Get-FileHash -LiteralPath "$dir/$file" -Algorithm SHA256).Hash.ToLowerInvariant() + '  ' + $file
    }
    Set-Content -LiteralPath "$dir/SHA256SUMS.txt" -Value $sums -Encoding Ascii
    $sums
}

function Send-Changes([string]$Current) {
    $release = $Task -eq 'release'
    $branch = Invoke-Tool git symbolic-ref --quiet --short HEAD
    if ($release -and $branch -ne 'master') { throw 'Release from master only.' }
    $pending = @(Invoke-Tool git status --porcelain --untracked-files=all)
    if (!$All -and ($pending -match '^.[^ ]')) {
        throw 'Unstaged changes. Stage the intended files or explicitly use -All.'
    }
    if (!$release -and $pending.Count -and [string]::IsNullOrWhiteSpace($Message)) {
        throw 'Supply -Message for a new commit or commit the changes first.'
    }
    if ($release) {
        $v = [version]$Current
        $next = if ($Version) { $Version -replace '^v','' } else { "$($v.Major).$($v.Minor).$($v.Build + 1)" }
        if ($next -notmatch '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' -or [version]$next -le $v) {
            throw "Expected a version greater than $Current, for example 1.4.0."
        }
        $tag = "v$next"
        if (Invoke-Tool git tag --list $tag) { throw "Local tag $tag already exists." }
        if ($NotesFile) {
            $notes = (Resolve-Path -LiteralPath $NotesFile).Path
            if ([string]::IsNullOrWhiteSpace([IO.File]::ReadAllText($notes))) { throw 'Empty release notes.' }
        }
        if ([string]::IsNullOrWhiteSpace($Message)) { $Message = "Release GoOrb $next" }
        Write-Host "Release $Current -> $next via .github/workflows/ci.yml"
    }
    Write-Host "Target: origin/$branch"
    if ($pending.Count) { $pending | Write-Host }
    if ($DryRun) { Write-Host 'Preview only. No files, commits, tags or remotes changed.'; return }

    # This checkout uses an SSH origin but authenticates through Git Credential Manager.
    # The rewrite applies only to GoOrb and only for this invocation.
    $remote = @('-c','url.https://github.com/trigun0x2/GoOrb-poe1.git.insteadOf=git@github.com:trigun0x2/GoOrb-poe1.git')
    if ($release) {
        $refs = @(Invoke-Tool git @remote ls-remote origin refs/heads/master "refs/tags/$tag")
        if ($refs -match 'refs/tags/') { throw "Remote tag $tag already exists." }
        if ($refs.Count) {
            $tip = ($refs[0] -split '\s+')[0]
            git merge-base --is-ancestor $tip HEAD
            if ($LASTEXITCODE) { throw 'Sync local master with origin/master before releasing.' }
        }
    }
    # Stage only before checks so a new file created during the build cannot slip in.
    if ($All) { Invoke-Tool git add -A -- . }
    if ($release) {
        $original = [IO.File]::ReadAllText($versionFile)
        $originalResource = [IO.File]::ReadAllBytes($resourceFile)
        $updated = $original.Replace(('"' + $Current + '"'), ('"' + $next + '"'))
        [IO.File]::WriteAllText($versionFile, $updated, $utf8)
    }
    try {
        if ($release) {
            & "$PSScriptRoot/tools/build-resources.ps1"
        }
        Invoke-Checks
        if ($release) { New-Package $tag } else { Build-Binary $output $current }
        if ($release) {
            if ([IO.File]::ReadAllText($versionFile) -cne $updated) { throw 'Version changed during checks.' }
            Invoke-Tool git add -- internal/version/version.go internal/desktop/icon_windows_amd64.syso
        }
    } catch {
        if ($release -and [IO.File]::ReadAllText($versionFile) -ceq $updated) {
            [IO.File]::WriteAllText($versionFile, $original, $utf8)
            [IO.File]::WriteAllBytes($resourceFile, $originalResource)
        }
        throw
    }
    if (@(Invoke-Tool git status --porcelain) -match '^.[^ ]') { throw 'Working tree changed during checks. Push cancelled.' }
    if ($release -or $pending.Count) {
        Invoke-Tool git diff --cached --find-renames --check
        Invoke-Tool git commit -m $Message
    }
    if (Invoke-Tool git status --porcelain) { throw 'Working tree changed during checks. Push cancelled.' }
    $ref = "refs/heads/$branch"
    if (!$release) {
        Invoke-Tool git @remote push -u origin "${ref}:$ref"
        return
    }
    if ($NotesFile) { Invoke-Tool git tag -a --cleanup=whitespace $tag -F $notes }
    else { Invoke-Tool git tag -a --cleanup=whitespace $tag -m $Message }
    try {
        Invoke-Tool git @remote push --atomic origin "${ref}:$ref" "refs/tags/$tag"
    } catch {
        throw "Push failed. Local release commit and $tag retained. Check origin before retrying git push --atomic origin $branch refs/tags/$tag"
    }
    Write-Host "Pushed $tag. Follow the build at https://github.com/trigun0x2/GoOrb-poe1/actions/workflows/ci.yml"
}

if ($Task -eq 'help') {
    @'
  .\dev.ps1 build                    Build GoOrb.exe in the project root
  .\dev.ps1 run                      Rebuild and start or restart the local app
  .\dev.ps1 demo                     Build and show a sample item
  .\dev.ps1 fmt | lint | test | check
  .\dev.ps1 coverage                 Audit a local snapshot [-Catalog path]
  .\dev.ps1 package                  Build a Windows ZIP, EXE and SHA256SUMS.txt
  .\dev.ps1 run -CheckTrade          Test one live search and first page during restart
  .\dev.ps1 push                     Check and push existing commits
  .\dev.ps1 push -All -Message "Fix filters"
  .\dev.ps1 release -All -Message "Improve filters" [-Version 1.4.0] [-NotesFile dist/notes.md]
  Add -DryRun to push or release to preview. Release defaults to the next patch.
'@
    return
}
if ($CheckTrade -and $Task -ne 'run') { throw '-CheckTrade requires run.' }
if (($All -or $DryRun -or $Message) -and $Task -notin 'push','release') { throw 'Git options require push or release.' }
if (($Version -or $NotesFile) -and $Task -ne 'release') { throw 'Version and NotesFile require release.' }
if ($NotesFile) { $NotesFile = (Resolve-Path -LiteralPath $NotesFile).Path }
if ($Task -eq 'coverage') {
    $pathFile = Join-Path $output 'catalog.path'
    if (!$Catalog -and (Test-Path -LiteralPath $pathFile -PathType Leaf)) {
        $Catalog = [IO.File]::ReadAllText($pathFile).Trim()
    }
    if (!$Catalog) { throw 'Specify the local snapshot directory with -Catalog <path>.' }
    $Catalog = (Resolve-Path -LiteralPath $Catalog).Path
}

$oldCGO = $env:CGO_ENABLED
Push-Location -LiteralPath $PSScriptRoot
try {
    $env:CGO_ENABLED = '0'
    if ((Invoke-Tool go env GOOS) -ne 'windows' -or (Invoke-Tool go env GOARCH) -ne 'amd64') {
        throw 'GoOrb requires GOOS=windows and GOARCH=amd64.'
    }
    if ([IO.File]::ReadAllText($versionFile) -notmatch '(?m)^\s*Number\s*=\s*"(\d+\.\d+\.\d+)"') {
        throw 'Cannot read internal/version/version.go.'
    }
    $current = $Matches[1]
    switch ($Task) {
        'fmt'     { Invoke-Tool (Get-Linter) fmt main.go internal tools }
        'lint'    { Invoke-Tool (Get-Linter) run ./... }
        'test'    { Invoke-Tool go test -mod=readonly -count=1 ./... }
        'check'   { Invoke-Checks }
        'coverage' { Invoke-Tool go run -mod=readonly ./tools/coverage -catalog $Catalog }
        'package' { New-Package "v$current" }
        'push'    { Send-Changes $current }
        'release' { Send-Changes $current }
        'demo'    {
            Build-Binary $output $current
            Start-Process -FilePath "$output/GoOrb.exe" -ArgumentList '-demo' -WindowStyle Hidden
        }
        default   {
            Build-Binary $output $current
            & "$PSScriptRoot/tools/install-dev.ps1" -Run:($Task -eq 'run') -CheckTrade:$CheckTrade
        }
    }
} finally {
    $env:CGO_ENABLED = $oldCGO
    Pop-Location
}
