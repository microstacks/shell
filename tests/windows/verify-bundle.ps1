# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

#Requires -Version 5.1
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$directory = Join-Path ([IO.Path]::GetTempPath()) ('microstacks-wsl-verify-' + [Guid]::NewGuid())
$installer = Join-Path $PSScriptRoot '../../install.ps1'
New-Item -ItemType Directory -Path $directory | Out-Null

function Digest($Path) {
    'sha256:' + (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
}

function Expect-Failure($Expected, $Pin) {
    try {
        & $installer -VerifyOnly -BundleDirectory $directory -BundleDigest $Pin
    } catch {
        if ($_.Exception.Message -notmatch $Expected) { throw }
        return
    }
    throw "Expected installer verification to fail: $Expected"
}

function Verify-OneLineInstall {
    $systemRoot = $env:SystemRoot
    try {
        # Stop before downloads or installation while exercising the published pipeline form.
        $env:SystemRoot = Join-Path $directory 'no-windows-curl'
        Get-Content -Raw -LiteralPath $installer | Invoke-Expression
        throw 'Expected the missing Windows curl check to stop the installer'
    } catch {
        if ($_.Exception.Message -ne 'Windows curl.exe is required') { throw }
        Write-Host 'PASS: one-line install selects the default bundle before preflight'
    } finally {
        $env:SystemRoot = $systemRoot
    }
}

function Write-BridgeFixture([uint16] $Machine) {
    $bytes = [byte[]]::new(70)
    [BitConverter]::GetBytes([uint16]0x5a4d).CopyTo($bytes, 0)
    [BitConverter]::GetBytes([uint32]64).CopyTo($bytes, 0x3c)
    [BitConverter]::GetBytes([uint32]0x4550).CopyTo($bytes, 64)
    [BitConverter]::GetBytes($Machine).CopyTo($bytes, 68)
    [IO.File]::WriteAllBytes((Join-Path $directory 'sandbox-bridge.exe'), $bytes)
}

function Write-Manifest {
    $types = @{
        'sandbox-rootfs.tar.gz' = 'application/vnd.microstacks.sandbox.wsl.rootfs.v1.tar+gzip'
        'sandbox-bridge.exe' = 'application/vnd.microstacks.sandbox.wsl.bridge.v1.exe'
    }
    $layers = @(foreach ($name in $types.Keys) {
        $path = Join-Path $directory $name
        @{
            mediaType = $types[$name]
            digest = Digest $path
            size = (Get-Item -LiteralPath $path).Length
            annotations = @{ 'org.opencontainers.image.title' = $name }
        }
    })
    $manifest = Join-Path $directory 'sandbox-manifest.json'
    @{
        schemaVersion = 2
        artifactType = 'application/vnd.microstacks.sandbox.wsl.v1'
        layers = $layers
    } | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $manifest -Encoding Ascii
    Digest $manifest
}

try {
    Verify-OneLineInstall
    $machines = @{ AMD64 = 0x8664; ARM64 = 0xaa64 }
    $arch = $env:PROCESSOR_ARCHITECTURE
    [IO.File]::WriteAllText((Join-Path $directory 'sandbox-rootfs.tar.gz'), 'fixture')
    Write-BridgeFixture $machines[$arch]
    $pin = Write-Manifest
    & $installer -VerifyOnly -BundleDirectory $directory -BundleDigest $pin
    Expect-Failure 'BundleDigest must be a SHA-256 digest' 'not-a-digest'
    Expect-Failure 'Digest verification failed for manifest.json' ('sha256:' + ('0' * 64))
    $otherArch = if ($arch -eq 'ARM64') { 'AMD64' } else { 'ARM64' }
    Write-BridgeFixture $machines[$otherArch]
    Expect-Failure 'Digest verification failed for sandbox-bridge.exe' $pin
    Expect-Failure "launcher does not match the $arch PowerShell architecture" (Write-Manifest)
    Write-Host 'PASS: local Sandbox manifest, layer digests, and launcher architecture'
} finally {
    Remove-Item -LiteralPath $directory -Recurse -Force
}
