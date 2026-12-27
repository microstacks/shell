# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

#Requires -Version 5.1
[CmdletBinding()]
param([string] $Distribution, [switch] $VerifyOnly)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$launchers = @{
    AMD64 = 'sha256:7eba9f1822595ddc5513b331c30856f542b8b863dfb1667ec9ef0e172481e67a'
    ARM64 = 'sha256:5d4c8053ff13e314ea2f9ec0eca64ea5a571a1ca2c4b1d94c8ce13da34bcfd4a'
}
$wsl = Join-Path $env:SystemRoot 'System32\wsl.exe'
$curl = Join-Path $env:SystemRoot 'System32\curl.exe'
$installDir = Join-Path $env:LOCALAPPDATA 'Microstacks\bin'
$arch = $env:PROCESSOR_ARCHITECTURE
if (![Environment]::Is64BitProcess -or !$arch -or !$launchers.ContainsKey($arch) -or
    ($env:PROCESSOR_ARCHITEW6432 -and $env:PROCESSOR_ARCHITEW6432 -ne $arch)) {
    throw 'Run native 64-bit PowerShell on x64 or ARM64 Windows'
}
if ($launchers[$arch] -cnotmatch '^sha256:[a-f0-9]{64}$') { throw "No pinned Windows launcher for $arch" }
if ($Distribution -and $Distribution -notmatch '^[a-z0-9][a-z0-9._ -]*$') { throw 'Invalid WSL distribution name' }

function Read-WslProbe([string] $Arguments) {
    $info = [Diagnostics.ProcessStartInfo]::new($wsl, $Arguments)
    $info.UseShellExecute = $false
    $info.CreateNoWindow = $true
    $info.RedirectStandardOutput = $true
    $info.RedirectStandardError = $true
    $probe = [Diagnostics.Process]::Start($info)
    try {
        $stdout = $probe.StandardOutput.ReadToEndAsync()
        $stderr = $probe.StandardError.ReadToEndAsync()
        if (!$probe.WaitForExit(15000)) {
            if (!$probe.HasExited) {
                try { $probe.Kill() } catch { if (!$probe.HasExited) { throw } }
            }
            return ''
        }
        if ($probe.ExitCode -ne 0 -or !$stdout.Wait(1000) -or !$stderr.Wait(1000)) { return '' }
        return $stdout.GetAwaiter().GetResult() -replace '\x00', ''
    } finally {
        $probe.Dispose()
    }
}

function Test-WslAvailable { (Read-WslProbe '--version') -match '\d+\.\d+\.\d+' }

function Invoke-WslSetup {
    param([string[]] $Arguments)
    $setup = Start-Process -FilePath $wsl -ArgumentList $Arguments -NoNewWindow -Wait -PassThru
    if ($setup.ExitCode -in 1641, 3010) {
        Write-Warning 'Restart Windows, then run the same Microstacks install command again.'
        return $false
    }
    if ($setup.ExitCode -ne 0) { throw "WSL setup failed (exit $($setup.ExitCode)). See the Windows setup output above." }
    return $true
}

function Initialize-Wsl {
    if (!(Test-Path -LiteralPath $wsl -PathType Leaf)) {
        throw 'Windows could not find wsl.exe. Update Windows 11 and try again.'
    }
    $platform = 'VirtualMachinePlatform'
    $restart = 'Restart Windows, then run the same Microstacks install command again.'
    $state = (Get-WindowsOptionalFeature -Online -FeatureName $platform).State
    if ($state -in 'EnablePending', 'DisablePending') {
        Write-Warning $restart
        return $false
    }
    if (!(Test-WslAvailable)) {
        Write-Host 'Installing Windows Subsystem for Linux...'
        if (!(Invoke-WslSetup @('--install', '--web-download', '--no-distribution'))) { return $false }
        $state = (Get-WindowsOptionalFeature -Online -FeatureName $platform).State
        if ($state -in 'EnablePending', 'DisablePending' -or !(Test-WslAvailable)) {
            Write-Warning $restart
            return $false
        }
    }
    if ($state -ne 'Enabled') {
        Write-Host 'Enabling Virtual Machine Platform for WSL 2...'
        Enable-WindowsOptionalFeature -Online -FeatureName $platform -All -NoRestart | Out-Null
        Write-Warning $restart
        return $false
    }
    if (!(Get-Service -Name vmcompute -ErrorAction SilentlyContinue)) {
        throw 'Windows compute service (vmcompute) is missing. Restart Windows and check Virtual Machine Platform.'
    }
    return $true
}

function Get-WslDistros {
    foreach ($line in ((Read-WslProbe '--list --verbose') -split '\r?\n')) {
        if ($line -match '^\s*\*?\s*(\S.*?)\s{2,}\S.*?\s{2,}([12])\s*$') {
            [pscustomobject]@{ Name = $Matches[1]; Version = [int]$Matches[2] }
        }
    }
}

function Test-Ubuntu2404([string] $Name) {
    $release = (& $wsl -d $Name -u root --exec cat /etc/os-release | Out-String) -replace '\x00', ''
    return $LASTEXITCODE -eq 0 -and $release -match '(?m)^ID="?ubuntu"?\r?$' -and
        $release -match '(?m)^VERSION_ID="?24\.04"?\r?$'
}

function Save-Launcher([string] $Directory) {
    $pin = $launchers[$arch]
    $repository = 'microstacks/sandbox'
    $registry = 'https://registry-1.docker.io/v2'
    $tokenUrl = "https://auth.docker.io/token?service=registry.docker.io&scope=repository:${repository}:pull"
    $tokenFile = Join-Path $Directory 'token.json'
    $launcherFile = Join-Path $Directory 'stack.exe'
    $flags = @('--disable', '--fail', '--silent', '--show-error', '--location', '--proto', '=https',
        '--proto-redir', '=https', '--connect-timeout', '15', '--max-time', '120', '--retry', '2')
    & $curl @flags --output $tokenFile $tokenUrl
    if ($LASTEXITCODE -ne 0) { throw 'Could not request public Docker Hub access' }
    $token = (Get-Content -Raw -LiteralPath $tokenFile | ConvertFrom-Json).token
    if ($token -cnotmatch '^[A-Za-z0-9._-]+$') { throw 'Invalid Docker Hub token' }
    ('header = "Authorization: Bearer ' + $token + '"') |
        & $curl @flags --config - --output $launcherFile "$registry/$repository/blobs/$pin"
    if ($LASTEXITCODE -ne 0) { throw 'Could not download the Windows Stack launcher' }
    $actual = 'sha256:' + (Get-FileHash -Algorithm SHA256 -LiteralPath $launcherFile).Hash.ToLowerInvariant()
    if ($actual -cne $pin) { throw 'Windows Stack launcher checksum did not match' }
    return $launcherFile
}

if (!$VerifyOnly) {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = [Security.Principal.WindowsPrincipal]::new($identity)
    if (!$principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
        throw 'Run this installer in Administrator PowerShell as the Windows user who will run stack.exe'
    }
    if (!(Initialize-Wsl)) { return }
    $distros = @(Get-WslDistros)
    $names = @($distros | ForEach-Object { $_.Name })
    $config = Join-Path $installDir 'distro.txt'
    if (!$Distribution -and (Test-Path -LiteralPath $config -PathType Leaf)) {
        $saved = (Get-Content -Raw -LiteralPath $config).Trim()
        if ($names -contains $saved) { $Distribution = $saved }
    }
    if (!$Distribution) {
        $Distribution = 'Ubuntu-24.04'
        if ($names -notcontains $Distribution -and
            @($distros | Where-Object { $_.Name -eq 'Ubuntu' -and $_.Version -eq 2 }).Count -gt 0 -and
            (Test-Ubuntu2404 'Ubuntu')) { $Distribution = 'Ubuntu' }
    }
    $selected = $distros | Where-Object Name -EQ $Distribution | Select-Object -First 1
    $newDistro = !$selected
    if (!$selected) {
        if ($Distribution -ne 'Ubuntu-24.04') { throw "WSL distribution '$Distribution' is not registered" }
        Write-Host 'Installing official Ubuntu 24.04 for WSL...'
        if (!(Invoke-WslSetup @('--install', '--web-download', '-d', 'Ubuntu-24.04', '--no-launch'))) { return }
        $selected = Get-WslDistros | Where-Object Name -EQ $Distribution | Select-Object -First 1
        if (!$selected) { throw 'Ubuntu registration is not complete. Open Ubuntu 24.04 once from Start, then rerun this command.' }
    }
    if ($selected.Version -ne 2) {
        if (!$newDistro) {
            throw "$Distribution is running under WSL 1. Convert that distro to WSL 2 before installing Microstacks."
        }
        if (!(Invoke-WslSetup @('--set-version', 'Ubuntu-24.04', '2'))) { return }
    }
    if (!(Test-Ubuntu2404 $Distribution)) { throw "The selected distro '$Distribution' is not Ubuntu 24.04" }
}

$work = Join-Path ([IO.Path]::GetTempPath()) ('microstacks-windows-' + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $work | Out-Null
try {
    Write-Host 'Downloading the Windows Stack launcher...'
    $launcherFile = Save-Launcher $work
    if ($VerifyOnly) {
        Write-Host "Verified the $arch Windows Stack launcher."
        return
    }

    Write-Host "Setting up Microstacks in $Distribution..."
    $linuxSetup = @'
set -eu
if [ "$(cat /proc/1/comm)" != systemd ]; then
    echo 'Enable systemd in /etc/wsl.conf and restart this Ubuntu distro before retrying.' >&2
    exit 1
fi
stack=/usr/local/bin/stack
if [ -x "$stack" ] && [ ! -L "$stack" ] &&
    LC_ALL=C grep -aqF 'github.com/microstacks/shell' "$stack" &&
    "$stack" info 2>/dev/null | grep -Fxq 'Health: healthy'; then
    printf '%s\n' 'Using the existing Microstacks installation.'
    exit 0
fi
if ! command -v curl >/dev/null 2>&1; then
    apt-get update
    apt-get install -y ca-certificates curl
fi
installer=$(mktemp)
trap 'rm -f "$installer"' EXIT
curl -fsSL --proto '=https' --proto-redir '=https' https://install.microstacks.com -o "$installer"
sh "$installer" --external-dns
'@
    # Preserve shell quoting across Windows PowerShell's native argument marshalling.
    $payload = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes(($linuxSetup -replace "`r", '') + "`n"))
    & $wsl -d $Distribution -u root --exec /bin/sh -c "printf %s $payload | base64 -d | /bin/sh"
    if ($LASTEXITCODE -ne 0) { throw "Linux Microstacks installation failed in $Distribution (exit $LASTEXITCODE)" }

    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    $launcher = Join-Path $installDir 'stack.exe'
    Copy-Item -LiteralPath $launcherFile -Destination $launcher -Force
    [IO.File]::WriteAllText((Join-Path $installDir 'distro.txt'), $Distribution + "`n")
    & $launcher info
    if ($LASTEXITCODE -ne 0) { throw "stack.exe could not reach Microstacks in $Distribution" }
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $entries = @($userPath -split ';' | Where-Object { $_ -and $_ -ne $installDir })
    [Environment]::SetEnvironmentVariable('Path', ((@($installDir) + $entries) -join ';'), 'User')
    if (($env:Path -split ';')[0] -ne $installDir) { $env:Path = "$installDir;$env:Path" }
    Write-Host 'Microstacks is ready. Open a new Command Prompt and run stack.exe info.'
} finally {
    Remove-Item -LiteralPath $work -Recurse -Force
}
