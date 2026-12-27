# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

#Requires -Version 5.1
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$wsl = (Resolve-Path (Join-Path $PSScriptRoot '../../install.ps1')).Path
$tokens = $null
$errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($wsl, [ref]$tokens, [ref]$errors)
if ($errors) { throw ($errors | Out-String) }
foreach ($fn in $ast.FindAll({
    param($node)
    $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and
    $node.Name -in 'Invoke-WslSetup', 'Initialize-Wsl', 'Get-WslDistros', 'Test-WslAvailable'
}, $false)) {
    . ([scriptblock]::Create($fn.Extent.Text))
}

function Read-WslProbe([string] $Arguments) {
    switch ($Arguments) {
        '--version' { if ($script:wslReady) { 'WSL version: 2.7.8.0' } }
        '--list --verbose' { $script:inventory }
        default { throw "Unexpected WSL probe: $Arguments" }
    }
}

function Get-WindowsOptionalFeature([switch] $Online, [string] $FeatureName) {
    if (!$Online -or $FeatureName -ne 'VirtualMachinePlatform') { throw 'Unexpected feature check' }
    [pscustomobject]@{ State = $script:platform }
}

function Enable-WindowsOptionalFeature([switch] $Online, [string] $FeatureName, [switch] $All, [switch] $NoRestart) {
    if (!$Online -or !$All -or !$NoRestart -or $FeatureName -ne 'VirtualMachinePlatform') {
        throw 'Unexpected Windows feature change'
    }
    $script:featureInstalls++
}

function Get-Service([string] $Name, [string] $ErrorAction) {
    if ($Name -ne 'vmcompute' -or $ErrorAction -ne 'SilentlyContinue') { throw 'Unexpected service check' }
    [pscustomobject]@{ Name = $Name }
}

function Start-Process([string] $FilePath, [string[]] $ArgumentList, [switch] $NoNewWindow, [switch] $Wait, [switch] $PassThru) {
    if ($FilePath -ne $wsl -or !$NoNewWindow -or !$Wait -or !$PassThru) { throw 'Unexpected setup process' }
    if (($ArgumentList -join ' ') -ne $script:expectedArgs) { throw "Unexpected setup arguments: $ArgumentList" }
    $script:setupCalls++
    if ($script:exitCode -eq 0) { $script:wslReady = $true }
    [pscustomobject]@{ ExitCode = $script:exitCode }
}

$script:inventory = "  NAME            STATE           VERSION`n* Ubuntu-24.04    Stopped         2`n  Other Distro    Wird ausgef.    1"
$distros = @(Get-WslDistros)
if ($distros.Count -ne 2 -or $distros[0].Name -ne 'Ubuntu-24.04' -or $distros[0].Version -ne 2 -or
    $distros[1].Name -ne 'Other Distro' -or $distros[1].Version -ne 1) { throw 'Wrong WSL distro inventory' }
$script:inventory = ''
if (@(Get-WslDistros).Count -ne 0) { throw 'An empty WSL inventory should be supported' }
Write-Host 'PASS: WSL 2, WSL 1, and empty distro inventory'

$script:setupCalls = 0
$script:featureInstalls = 0
$script:exitCode = 0
$script:platform = 'Enabled'
$script:wslReady = $true
if (!(Initialize-Wsl) -or $script:setupCalls -ne 0) { throw 'Existing WSL should be reused' }
$script:wslReady = $false
$script:expectedArgs = '--install --web-download --no-distribution'
if (!(Initialize-Wsl) -or $script:setupCalls -ne 1) { throw 'Missing WSL was not installed' }
$script:wslReady = $false
$script:exitCode = 3010
if ((Initialize-Wsl) -or $script:setupCalls -ne 2) { throw 'WSL reboot should pause the install' }
$script:wslReady = $true
$script:platform = 'Disabled'
if ((Initialize-Wsl) -or $script:setupCalls -ne 2 -or $script:featureInstalls -ne 1) {
    throw 'Virtual Machine Platform should be enabled without rebooting'
}
Write-Host 'PASS: WSL setup, reuse, and reboot handling'
$script:exitCode = 0
$script:expectedArgs = '--install --web-download -d Ubuntu-24.04 --no-launch'
if (!(Invoke-WslSetup @('--install', '--web-download', '-d', 'Ubuntu-24.04', '--no-launch')) -or
    $script:setupCalls -ne 3) { throw 'Official Ubuntu install did not run' }
Write-Host 'PASS: installer uses official Ubuntu without launching an interactive shell'
