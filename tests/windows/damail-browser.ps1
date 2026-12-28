# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

#Requires -Version 5.1
param([string] $Domain = 'damail.microstacks.local')

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
if ($Domain -notmatch '^[a-z0-9][a-z0-9-]*\.microstacks\.local$') { throw 'Expected a Sandbox domain' }
$addresses = @([Net.Dns]::GetHostAddresses($Domain) | ForEach-Object IPAddressToString)
$name = $Domain.ToLowerInvariant() -replace '^local\.', '' -replace '\.local$', ''
$hash = [Security.Cryptography.SHA256]::Create()
try { $octets = $hash.ComputeHash([Text.Encoding]::UTF8.GetBytes($name)) } finally { $hash.Dispose() }
$expected = if ($octets[0] -eq 255) { "127.0.$($octets[1]).2" } else { "127.$(1 + [int]$octets[0]).$($octets[1]).1" }
if ($addresses -notcontains $expected) { throw "Windows did not resolve $Domain to its dedicated address $expected" }
$edge = Join-Path ${env:ProgramFiles(x86)} 'Microsoft\Edge\Application\msedge.exe'
if (!(Test-Path -LiteralPath $edge)) { throw 'Microsoft Edge is required for this smoke test' }
$profile = Join-Path ([IO.Path]::GetTempPath()) ('microstacks-damail-edge-' + [Guid]::NewGuid())
$stdout = "$profile.html"
$stderr = "$profile.stderr"
$browser = $null
try {
    $cli = '--headless=new --no-first-run --dump-dom --timeout=15000 ' +
        '--user-data-dir="' + $profile + '" https://' + $Domain + '/'
    $browser = Start-Process -FilePath $edge -ArgumentList $cli -PassThru `
        -RedirectStandardOutput $stdout -RedirectStandardError $stderr
    if (!$browser.WaitForExit(45000)) { throw 'Edge smoke test timed out' }
    $dom = ''
    for ($i = 0; $i -lt 15; $i++) {
        try {
            $file = [IO.File]::Open($stdout, 'Open', 'Read', 'ReadWrite')
            try {
                $reader = [IO.StreamReader]::new($file)
                try { $dom = $reader.ReadToEnd() } finally { $reader.Dispose() }
            } finally { $file.Dispose() }
        } catch [IO.IOException] {}
        if ($dom) { break }
        Start-Sleep -Seconds 2
    }
    if ($dom -match 'ERR_CERT_[A-Z_]+|ERR_NAME_NOT_RESOLVED|ERR_CONNECTION_REFUSED') { throw "Edge failed: $($Matches[0])" }
    if ($dom -notmatch '(?i)<title[^>]*>[^<]*DaMail|Sign in with StackHub|Welcome to DaMail') {
        throw "DaMail did not render in Edge ($($dom.Length) bytes)"
    }
    Write-Host "PASS: Microsoft Edge rendered https://$Domain with normal certificate validation."
} finally {
    if ($browser -and !$browser.HasExited) { Stop-Process -Id $browser.Id -ErrorAction SilentlyContinue }
    Remove-Item -LiteralPath $stdout, $stderr, $profile -Recurse -Force -ErrorAction SilentlyContinue
}
