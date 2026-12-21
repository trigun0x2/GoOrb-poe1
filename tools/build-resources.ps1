$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '../internal/desktop')
try {
    if ((Get-Content ../version/version.go -Raw) -notmatch '(?m)^\s*Number\s*=\s*"(\d+\.\d+\.\d+)"') {
        throw 'Missing GoOrb version.'
    }
    $version = $Matches[1]
    go run github.com/tc-hib/go-winres@v0.3.3 make --in assets/winres.json --arch amd64 --out icon --file-version $version --product-version $version
    if ($LASTEXITCODE) { throw 'Windows resource generation failed.' }
} finally {
    Pop-Location
}
