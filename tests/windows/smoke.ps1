# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

#Requires -Version 5.1
[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [System.Net.IPAddress] $HostIPv4,
    [ValidatePattern('^sha256:[a-f0-9]{64}$')]
    [string] $BundleDigest,
    [string] $BundleDirectory,
    [string[]] $IngressAllowedFrom,
    [switch] $AfterReboot
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

if ((Test-Path "$env:ProgramFiles\Docker\Docker\Docker Desktop.exe") -or
    (Get-Process -Name 'Docker Desktop', 'com.docker.backend' -ErrorAction SilentlyContinue)) {
    throw 'Use a clean test host without Docker Desktop'
}

$null = Resolve-DnsName example.com -DnsOnly -ErrorAction Stop
$root = Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'Microstacks\Sandbox'
$stack = Join-Path $root 'stack.exe'
$map = 'wordpress-local.microstacks.local'
$wildcard = 'wordpress.microstacks.local'
$address = $HostIPv4.IPAddressToString
if ($HostIPv4.AddressFamily -ne [System.Net.Sockets.AddressFamily]::InterNetwork -or
    [System.Net.IPAddress]::IsLoopback($HostIPv4) -or !(Get-NetIPAddress -IPAddress $address -ErrorAction SilentlyContinue)) {
    throw 'Specify a non-loopback IPv4 address assigned to the Windows VM, not its cloud public IP'
}
$curl = Join-Path $env:SystemRoot 'System32\curl.exe'
if (!$AfterReboot) {
    $installer = Join-Path $PSScriptRoot '../../install.ps1'
    $options = @{}
    if ($BundleDigest) { $options.BundleDigest = $BundleDigest }
    if ($BundleDirectory) { $options.BundleDirectory = $BundleDirectory }
    if ($IngressAllowedFrom) { $options.IngressAllowedFrom = $IngressAllowedFrom }
    & $installer @options
}

$launcher = Get-Command stack -ErrorAction Stop
if ($launcher.CommandType -ne 'Application' -or $launcher.Source -ne $stack) {
    throw "Windows PATH resolved stack to $($launcher.Source), not $stack"
}
$wsl = Join-Path $env:SystemRoot 'System32\wsl.exe'
$distros = (& $wsl --list --verbose | Out-String) -replace '\x00', ''
if ($LASTEXITCODE -ne 0 -or $distros -notmatch '(?m)^[*\s]*Microstacks[ \t]+[^\r\n]+[ \t]+2[ \t]*\r?$') {
    throw "The Sandbox is not registered as a WSL 2 distribution: $distros"
}
$guestOS = & $wsl --distribution Microstacks --user root --exec cat /etc/os-release | Out-String
if ($LASTEXITCODE -ne 0 -or $guestOS -notmatch '(?m)^ID="?ubuntu"?\r?$' -or
    $guestOS -notmatch '(?m)^VERSION_ID="?24\.04"?\r?$') {
    throw "The Sandbox is not Ubuntu 24.04: $guestOS"
}
$expectedArch = @{ AMD64 = 'x86_64'; ARM64 = 'aarch64' }[$env:PROCESSOR_ARCHITECTURE]
$guestArch = (& $wsl --distribution Microstacks --user root --exec uname -m | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or !$expectedArch -or $guestArch -ne $expectedArch) {
    throw "Expected a native $expectedArch Sandbox, got $guestArch"
}
$hostVersion = (stack --version | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or !$hostVersion) { throw 'Windows stack --version failed' }
$guestVersion = (& $wsl --distribution Microstacks --user root --exec /usr/local/bin/stack --version | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or $guestVersion -cne $hostVersion) {
    throw 'Windows stack and the guest Stack executable do not match'
}
$runtime = stack info | Out-String
if ($LASTEXITCODE -ne 0 -or $runtime -notmatch 'unix:///var/run/docker.sock') {
    throw "Expected the bundled Swarm manager. Got: $runtime"
}
& (Join-Path $PSScriptRoot 'host-edge-dns.ps1')
if (!$AfterReboot) {
    stack deploy github.com/microstacks/wordpress $map
    if ($LASTEXITCODE -ne 0) { throw 'Named WordPress deployment failed' }
    stack deploy github.com/microstacks/wordpress 0.0.0.0
    if ($LASTEXITCODE -ne 0) { throw 'Wildcard WordPress deployment failed' }
}
$running = $false
for ($attempt = 0; $attempt -lt 45; $attempt++) {
    $rows = stack ps -r $map | Out-String
    if ($LASTEXITCODE -eq 0 -and $rows -match "(?m)^ROUTER\s+.*\bsandbox\b.*\brunning\b" -and
        $rows -match "(?m)^COMPONENT\s+.*\bsandbox\b.*\brunning\b" -and
        $rows -match "(?m)^SERVICE\s+mysql:.*\bsandbox\b.*\brunning\b") {
        try {
            $a = @(Resolve-DnsName $map -Type A -DnsOnly | Where-Object { $_.Type -eq 'A' })
            if ($a.Count -eq 1 -and $a[0].IPAddress -eq '127.0.0.1') {
                $body = & $curl --disable --noproxy '*' --silent --fail --location --max-time 8 "http://$map/" |
                    Out-String
                if ($LASTEXITCODE -eq 0 -and $body -match 'wp-admin/(install|setup-config)\.php|WordPress') {
                    $running = $true
                    break
                }
            }
        } catch {
            Write-Verbose $_.Exception.Message
        }
    }
    Start-Sleep -Seconds 2
}
if (!$running) { throw "WordPress did not become reachable through Windows DNS and HTTP. Last inventory: $rows" }

$published = $false
for ($attempt = 0; $attempt -lt 45; $attempt++) {
    $body = & $curl --disable --noproxy '*' --silent --fail --location --max-time 8 "http://$address/" |
        Out-String
    if ($LASTEXITCODE -eq 0 -and $body -match 'wp-admin/(install|setup-config)\.php|WordPress') {
        $published = $true
        break
    }
    Start-Sleep -Seconds 2
}
if (!$published) { throw "Wildcard WordPress did not become reachable on the Windows host IP $address" }
if ($AfterReboot) {
    stack kill -r $wildcard
    if ($LASTEXITCODE -ne 0) { throw 'Could not remove the wildcard deployment' }
    for ($attempt = 0; $attempt -lt 20; $attempt++) {
        if (!(Get-NetTCPConnection -LocalAddress $address -LocalPort 80 -State Listen -ErrorAction SilentlyContinue)) { break }
        Start-Sleep -Seconds 1
    }
    if (Get-NetTCPConnection -LocalAddress $address -LocalPort 80 -State Listen -ErrorAction SilentlyContinue) {
        throw "Stale wildcard listener on ${address}:80"
    }
    & $curl --disable --noproxy '*' --silent --fail --location --max-time 8 --output NUL "http://$map/"
    if ($LASTEXITCODE -ne 0) { throw 'Removing the wildcard listener broke .local ingress' }
}
$null = Resolve-DnsName example.com -DnsOnly -ErrorAction Stop
Write-Host 'PASS: Windows stack.exe, Ubuntu 24.04 on WSL 2, Sandbox Swarm, WordPress and MySQL, split DNS and wildcard ingress.'
