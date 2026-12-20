param([switch]$Run)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$exe = Join-Path $root 'GoOrb.exe'
$build = Join-Path $root 'dist/dev/GoOrb.exe'
$backup = Join-Path $root 'dist/dev/GoOrb.previous.exe'
$running = @(Get-Process -Name GoOrb -ErrorAction SilentlyContinue)
$local = @($running | Where-Object { $_.Path -eq $exe })
if (!$Run -and $local.Count) { throw 'GoOrb is running. Use .\dev.ps1 run to restart it safely.' }
if ($Run -and ($running.Count -gt 1 -or $running.Count -ne $local.Count)) {
    throw 'Another GoOrb instance is active. No process was stopped.'
}
$hash = (Get-FileHash -LiteralPath $build).Hash
if ($Run -and $local.Count) {
    if (!('GoOrb.DevWindow' -as [type])) {
        Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
namespace GoOrb {
    public static class DevWindow {
        [DllImport("user32.dll", CharSet=CharSet.Unicode)]
        public static extern IntPtr FindWindow(string cls, string title);
        [DllImport("user32.dll", CharSet=CharSet.Unicode)]
        public static extern IntPtr FindWindowEx(IntPtr parent, IntPtr prev, string cls, string title);
        [DllImport("user32.dll")]
        public static extern uint GetWindowThreadProcessId(IntPtr hwnd, out uint pid);
        [DllImport("user32.dll", CharSet=CharSet.Unicode)]
        public static extern bool PostMessage(IntPtr hwnd, uint msg, UIntPtr w, IntPtr l);
    }
}
'@
    }
    $zero = [IntPtr]::Zero
    $hwnd = [GoOrb.DevWindow]::FindWindow('GoOrbOverlay', 'GoOrb')
    [uint32]$owner = 0
    [void][GoOrb.DevWindow]::GetWindowThreadProcessId($hwnd, [ref]$owner)
    if (!$owner -or $owner -ne $local[0].Id) { throw 'Cannot verify the local window.' }
    if ([GoOrb.DevWindow]::FindWindow('GoOrbOverlay', "GoOrb $([char]183) Pin") -ne $zero -or
        [GoOrb.DevWindow]::FindWindowEx($hwnd, $zero, 'EDIT', $null) -ne $zero) {
        throw 'Close pinned windows and finish editing before restarting.'
    }
    if (![GoOrb.DevWindow]::PostMessage($hwnd, 0x10, [UIntPtr]::Zero, $zero) -or !$local[0].WaitForExit(5000)) {
        throw 'GoOrb did not close. The running process was left alone.'
    }
}

$replaced = $false
try {
    if (Test-Path -LiteralPath $exe) {
        [IO.File]::Replace($build, $exe, $backup)
        $replaced = $true
    } else {
        [IO.File]::Move($build, $exe)
    }
    if ((Get-FileHash -LiteralPath $exe).Hash -ne $hash) { throw 'Installed binary hash mismatch.' }
    if ($Run) {
        $process = Start-Process -FilePath $exe -WorkingDirectory $root -WindowStyle Hidden -PassThru
        if ($process.WaitForExit(2000)) { throw 'GoOrb exited during startup.' }
    }
    Write-Host "Installed $exe ($hash)"
} catch {
    if ($replaced) { [IO.File]::Replace($backup, $exe, $build) }
    if ($local.Count -and (Test-Path -LiteralPath $exe)) {
        Start-Process -FilePath $exe -WorkingDirectory $root -WindowStyle Hidden
    }
    throw
}
