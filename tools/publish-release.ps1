# Only the release job on master receives write access. Re-running it can resume a partial draft.
#requires -Version 7.0
param([switch]$PrepareTagOnly)

$ErrorActionPreference = 'Stop'
$tag = $env:RELEASE_TAG
$repo = $env:GITHUB_REPOSITORY
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:GITHUB_REF -ne 'refs/heads/master' -or
    $tag -notmatch '^v\d+\.\d+\.\d+$' -or !$repo) {
    throw 'Expected a GitHub Actions release from master.'
}
$commit = git rev-parse HEAD
if ($LASTEXITCODE) { throw 'Missing checkout.' }
git merge-base --is-ancestor HEAD origin/master
if ($LASTEXITCODE) { throw 'Release commit must be on master.' }
if ($PrepareTagOnly -and !(git tag --list $tag)) {
    $notes = Join-Path $PSScriptRoot "../docs/releases/$tag.md"
    if (!(Test-Path -LiteralPath $notes)) {
        $prior = git describe --tags --abbrev=0 --match 'v*.*.*' 2>$null
        $range = if ($prior) { "$prior..HEAD" } else { 'HEAD' }
        $notes = Join-Path ([IO.Path]::GetTempPath()) "$tag.md"
        git log --no-merges --max-count=50 --format='- %s' $range | Set-Content -LiteralPath $notes -Encoding utf8NoBOM
    }
    git -c user.name='github-actions[bot]' -c user.email='41898282+github-actions[bot]@users.noreply.github.com' tag -a --cleanup=whitespace $tag -F $notes
    if ($LASTEXITCODE) { throw 'Could not create the release tag.' }
}
if ((git rev-list -1 "refs/tags/$tag") -ne $commit) { throw "$tag belongs to another commit." }
if ($PrepareTagOnly) { return }
if (!$env:GH_TOKEN) { throw 'Missing release token.' }
$dir = Join-Path $PSScriptRoot "../dist/packages/$tag"
$assets = [ordered]@{
    'GoOrb.exe' = 'application/octet-stream'
    'GoOrb-windows-amd64.zip' = 'application/zip'
    'SHA256SUMS.txt' = 'text/plain'
}
$hashes = @{}
foreach ($file in $assets.Keys) {
    $hashes[$file] = (Get-FileHash -LiteralPath "$dir/$file" -Algorithm SHA256).Hash.ToLowerInvariant()
}
$changes = git for-each-ref '--format=%(contents)' "refs/tags/$tag"
if ($LASTEXITCODE -or !$changes) { throw 'Create an annotated tag with release notes.' }
$url = "https://github.com/$repo/releases/download/$tag"
$lookup = "https://www.virustotal.com/gui/search/$($hashes['GoOrb.exe'])"
$body = @"
**[Download GoOrb.exe · Скачать для Windows x64]($url/GoOrb.exe)** · [ZIP]($url/GoOrb-windows-amd64.zip) · [SHA-256]($url/SHA256SUMS.txt) · [VirusTotal · EXE hash lookup / Поиск по хешу]($lookup)

[Verify build provenance · Проверить происхождение сборки](https://github.com/$repo/blob/$tag/docs/development.md#verify-build-provenance)

[![Downloads Count](https://raw.githubusercontent.com/$repo/master/docs/downloads.svg)](https://github.com/$repo/releases)

$(($changes -join "`n").Trim())

Update from the tray via **Check for updates**.
Для обновления выберите **Проверить обновления** в меню трея.
"@
$api = "https://api.github.com/repos/$repo/releases"
$headers = @{ Authorization = "Bearer $env:GH_TOKEN"; Accept = 'application/vnd.github+json' }
$json = 'application/json; charset=utf-8'
$releases = Invoke-RestMethod -Uri "${api}?per_page=100" -Headers $headers
$release = $releases | Where-Object tag_name -eq $tag
foreach ($prior in $releases) {
    if (!$prior.draft -and !$prior.prerelease -and $prior.tag_name -match '^v(\d+\.\d+\.\d+)$' -and
        [version]$Matches[1] -gt [version]$tag.Substring(1)) {
        throw "A newer stable version already exists: $($prior.tag_name)"
    }
}
gh auth setup-git
if ($LASTEXITCODE) { throw 'Could not configure Git credentials.' }
git push origin "refs/tags/$tag"
if ($LASTEXITCODE) { throw "Could not push $tag." }
if (!$release) {
    $payload = @{ tag_name = $tag; target_commitish = $commit; name = "GoOrb $($tag.Substring(1))"; body = $body; draft = $true }
    $release = Invoke-RestMethod -Method Post -Uri $api -Headers $headers -ContentType $json -Body ($payload | ConvertTo-Json)
}
if (!$release.draft -or $release.tag_name -ne $tag -or $release.body.Trim().Replace("`r",'') -cne $body.Trim().Replace("`r",'')) {
    throw 'A published release or a different draft exists. No files replaced.'
}
$id = $release.id
foreach ($file in $assets.Keys) {
    $asset = $release.assets | Where-Object name -eq $file
    if (!$asset) {
        $upload = "https://uploads.github.com/repos/$repo/releases/$id/assets?name=$file"
        $asset = Invoke-RestMethod -Method Post -Uri $upload -Headers $headers -ContentType $assets[$file] -InFile "$dir/$file"
    }
    if ($asset.state -ne 'uploaded' -or $asset.digest -ne "sha256:$($hashes[$file])") {
        throw "Unexpected SHA-256 for $file. Release remains a draft."
    }
}
$draft = Invoke-RestMethod -Uri "$api/$id" -Headers $headers
if (!$draft.draft -or $draft.assets.Count -ne $assets.Count) { throw 'Unexpected release contents.' }
$published = Invoke-RestMethod -Method Patch -Uri "$api/$id" -Headers $headers -ContentType $json -Body '{"draft":false,"prerelease":false,"make_latest":"true"}'
if ($published.draft -or $published.tag_name -ne $tag) { throw 'Release was not published.' }
Write-Host $published.html_url
