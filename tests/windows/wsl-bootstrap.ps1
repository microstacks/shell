# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

#Requires -Version 5.1
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$installer = (Resolve-Path (Join-Path $PSScriptRoot '../../install.ps1')).Path
$tokens = $null
$errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($installer, [ref]$tokens, [ref]$errors)
if ($errors) { throw ($errors | Out-String) }
$initializer = $ast.Find({
    param($node)
    $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq 'Initialize-Wsl'
}, $false)
if (!$initializer) { throw 'Initialize-Wsl not found' }
. ([scriptblock]::Create($initializer.Extent.Text))

# A real file is enough for the launcher existence check; all host actions are simulated.
$wsl = $installer

function Test-WslAvailable { $script:available }

function Get-WindowsOptionalFeature([switch] $Online, [string] $FeatureName) {
    if (!$Online -or $FeatureName -ne 'VirtualMachinePlatform') { throw 'Unexpected feature query' }
    [pscustomobject]@{ State = $script:platform }
}

function Start-Process([string] $FilePath, [string[]] $ArgumentList, [switch] $NoNewWindow, [switch] $Wait, [switch] $PassThru) {
    if ($FilePath -ne $wsl -or ($ArgumentList -join ' ') -ne '--install --web-download --no-distribution' -or
        !$NoNewWindow -or !$Wait -or !$PassThru) { throw 'Unexpected WSL setup command' }
    $script:installCalls++
    $script:available = $script:readyAfterInstall
    [pscustomobject]@{ ExitCode = $script:exitCode }
}

function Enable-WindowsOptionalFeature([switch] $Online, [string] $FeatureName, [switch] $All, [switch] $NoRestart) {
    if (!$Online -or $FeatureName -ne 'VirtualMachinePlatform' -or !$All -or !$NoRestart) {
        throw 'Unexpected Virtual Machine Platform setup command'
    }
    $script:enableCalls++
}

function Get-Service([string] $Name, [string] $ErrorAction) {
    if ($Name -ne 'vmcompute' -or $ErrorAction -ne 'SilentlyContinue') { throw 'Unexpected service query' }
    if ($script:hasComputeService) { [pscustomobject]@{ Name = 'vmcompute' } }
}

function Check-Wsl([string] $Case, [bool] $Ready, [int] $Installs, [int] $Enables) {
    $script:installCalls = 0
    $script:enableCalls = 0
    if ((Initialize-Wsl) -ne $Ready -or $script:installCalls -ne $Installs -or $script:enableCalls -ne $Enables) {
        throw "Unexpected WSL setup result: $Case"
    }
    Write-Host "PASS: $Case"
}

$script:hasComputeService = $true
$script:platform = 'Enabled'
$script:exitCode = 0
$script:readyAfterInstall = $true
$script:available = $true
Check-Wsl 'existing WSL is left alone' $true 0 0
$script:available = $false
Check-Wsl 'missing WSL is installed without an extra distro' $true 1 0
$script:available = $false
$script:exitCode = 3010
Check-Wsl 'WSL setup can request a manual restart' $false 1 0
$script:available = $false
$script:exitCode = 0
$script:readyAfterInstall = $false
Check-Wsl 'a successful setup that is not ready waits for a restart' $false 1 0
$script:available = $true
$script:platform = 'Disabled'
Check-Wsl 'Virtual Machine Platform is enabled without restarting' $false 0 1
$script:platform = 'EnablePending'
Check-Wsl 'pending Virtual Machine Platform stops before download' $false 0 0
$script:platform = 'Enabled'
$script:hasComputeService = $false
try {
    $null = Initialize-Wsl
    throw 'Expected the missing compute service to stop the installer'
} catch {
    if ($_.Exception.Message -notmatch 'compute service \(vmcompute\) is missing') { throw }
    Write-Host 'PASS: missing compute service stops before download'
}
