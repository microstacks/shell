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

try {
    $types = @{
        'sandbox-rootfs.tar.gz' = 'application/vnd.microstacks.sandbox.wsl.rootfs.v1.tar+gzip'
        'sandbox-bridge.exe' = 'application/vnd.microstacks.sandbox.wsl.bridge.v1.exe'
    }
    $layers = @(foreach ($name in $types.Keys) {
        $path = Join-Path $directory $name
        [IO.File]::WriteAllText($path, 'fixture')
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
    $pin = Digest $manifest
    & $installer -VerifyOnly -BundleDirectory $directory -BundleDigest $pin
    Expect-Failure 'Digest verification failed for manifest.json' ('sha256:' + ('0' * 64))
    [IO.File]::WriteAllText((Join-Path $directory 'sandbox-bridge.exe'), 'changed')
    Expect-Failure 'Digest verification failed for sandbox-bridge.exe' $pin
    Write-Host 'PASS: local Sandbox manifest and layer digest verification'
} finally {
    Remove-Item -LiteralPath $directory -Recurse -Force
}
