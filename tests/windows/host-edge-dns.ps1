# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

#Requires -Version 5.1
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$wsl = Join-Path $env:SystemRoot 'System32\wsl.exe'
$guest = @('--distribution', 'Microstacks', '--user', 'root', '--exec')
$routeText = & $wsl @guest /usr/sbin/ip -j -4 route show default dev eth0 | Out-String
if ($LASTEXITCODE -ne 0) { throw "Unable to read the WSL default route: $routeText" }
$defaultRoutes = @(foreach ($route in (ConvertFrom-Json -InputObject $routeText)) {
    if ($route.PSObject.Properties['gateway']) { $route }
})
$routes = @($defaultRoutes | Sort-Object { if ($_.PSObject.Properties['metric']) { $_.metric } else { 0 } })
if ($routes.Count -eq 0) { throw 'No WSL IPv4 gateway on eth0; the Windows preview requires NAT mode' }
$gateway = [string]$routes[0].gateway

$manager = (& $wsl @guest docker network inspect docker_gwbridge --format '{{range .IPAM.Config}}{{println .Gateway}}{{end}}' |
    Where-Object { $_ -match '^\d+\.\d+\.\d+\.\d+$' } | Select-Object -First 1 | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or !$manager -or $manager -eq $gateway) {
    throw 'Could not identify the Overlay DNS address on docker_gwbridge'
}
$name = 'host.edge.microstacks.local'
$answer = & $wsl @guest docker run --rm --dns $manager alpine:3.22 nslookup -type=A $name | Out-String
if ($LASTEXITCODE -ne 0 -or $answer -notmatch "(?m)^Address(?: \d+)?:[ \t]+$([regex]::Escape($gateway))[ \t]*\r?$") {
    throw "The container did not resolve $name to WSL gateway ${gateway}: $answer"
}
Write-Host "PASS: Container resolved $name to the WSL gateway $gateway."
