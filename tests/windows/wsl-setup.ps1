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
    $node.Name -in 'Invoke-WslSetup', 'Initialize-Wsl', 'Get-WslDistros', 'Test-WslAvailable', 'Trust-LocalCa'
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
    if ($script:computeAvailable) { [pscustomobject]@{ Name = $Name } }
}

function Test-WindowsServicingRestartPending { $script:servicingPending }

function Request-WindowsRestart([string] $Reason, [switch] $AlreadyRestarting) {
    $script:restarts += [pscustomobject]@{ Reason = $Reason; AlreadyRestarting = [bool]$AlreadyRestarting }
}

function Install-OfficialWsl {
    $script:msiCalls++
    if ($script:msiExit -eq 0) { $script:wslReady = $true }
    return $script:msiExit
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
$script:msiCalls = 0
$script:msiExit = 0
$script:featureInstalls = 0
$script:exitCode = 0
$script:platform = 'Enabled'
$script:wslReady = $true
$script:computeAvailable = $true
$script:servicingPending = $false
$script:restarts = @()
if (!(Initialize-Wsl) -or $script:msiCalls -ne 0) { throw 'Existing WSL should be reused' }
$script:wslReady = $false
if (!(Initialize-Wsl) -or $script:msiCalls -ne 1 -or $script:setupCalls -ne 0) { throw 'Missing WSL should use the official MSI, not the Windows stub' }
$script:wslReady = $false
$script:msiExit = 3010
if ((Initialize-Wsl) -or $script:msiCalls -ne 2) { throw 'WSL reboot should pause the install' }
if ($script:restarts.Count -ne 1 -or $script:restarts[0].AlreadyRestarting) { throw 'WSL exit 3010 should offer a restart' }
$script:msiExit = 1641
if ((Initialize-Wsl) -or $script:msiCalls -ne 3 -or !$script:restarts[1].AlreadyRestarting) { throw 'WSL exit 1641 should not offer another restart' }
$script:wslReady = $true
$script:platform = 'Disabled'
if ((Initialize-Wsl) -or $script:msiCalls -ne 3 -or $script:featureInstalls -ne 1) {
    throw 'Virtual Machine Platform should be enabled without rebooting'
}
$script:platform = 'EnablePending'
if ((Initialize-Wsl) -or $script:featureInstalls -ne 1) { throw 'A pending platform change should pause setup' }
$script:platform = 'Enabled'
$script:computeAvailable = $false
$script:servicingPending = $true
if ((Initialize-Wsl) -or $script:restarts.Count -ne 5 -or $script:restarts[4].Reason -notlike '*compute service*') {
    throw 'Pending Windows servicing with no compute service should pause for a restart'
}
$script:servicingPending = $false
$missingService = $false
try { [void](Initialize-Wsl) }
catch { if ($_.Exception.Message -notlike '*vmcompute*') { throw }; $missingService = $true }
if (!$missingService -or $script:restarts.Count -ne 5) { throw 'Do not offer repeated restarts when compute service is missing without pending servicing' }
Write-Host 'PASS: WSL setup, reuse, and reboot handling'
$script:exitCode = 0
$script:expectedArgs = '--install --web-download -d Ubuntu-24.04 --no-launch'
if (!(Invoke-WslSetup @('--install', '--web-download', '-d', 'Ubuntu-24.04', '--no-launch')) -or
    $script:setupCalls -ne 1) { throw 'Official Ubuntu install did not run' }
Write-Host 'PASS: installer uses official Ubuntu without launching an interactive shell'

$tlsParams = @($ast.ParamBlock.Parameters | Where-Object { $_.Name.VariablePath.UserPath -eq 'WithLocalCA' })
if ($tlsParams.Count -ne 1 -or $tlsParams[0].StaticType -ne [switch] -or $null -ne $tlsParams[0].DefaultValue) {
    throw 'Local HTTPS must be an opt-in installer switch'
}
$tlsCalls = @($ast.FindAll({
    param($node)
    $node -is [System.Management.Automation.Language.CommandAst] -and $node.GetCommandName() -eq 'Install-LocalTls'
}, $true))
if ($tlsCalls.Count -ne 1) { throw 'Expected one TLS provisioning call' }
$tlsGuard = $tlsCalls[0].Parent
while ($tlsGuard -and $tlsGuard -isnot [System.Management.Automation.Language.IfStatementAst]) {
    $tlsGuard = $tlsGuard.Parent
}
if (!$tlsGuard) { throw 'TLS provisioning must be conditional' }

function Install-LocalTls { $script:tlsProvisions++ }
$script:tlsProvisions = 0
$tlsSetup = [scriptblock]::Create($tlsGuard.Extent.Text)
$WithLocalCA = [switch] $false
& $tlsSetup
if ($script:tlsProvisions -ne 0) { throw 'The default install must not provision TLS' }
$WithLocalCA = [switch] $true
& $tlsSetup
if ($script:tlsProvisions -ne 1) { throw 'Explicit opt-in should provision TLS' }
Write-Host 'PASS: the default installer skips TLS provisioning and the CA prompt'

function Test-Path([string] $LiteralPath) {
    if ($LiteralPath -ne 'Cert:\LocalMachine\Root\0123') { throw "Unexpected trust store check: $LiteralPath" }
    return $script:machineTrusted
}

function Read-Host([string] $Prompt) {
    if ($Prompt -notlike '*all Windows users*') { throw 'Certificate prompt should disclose machine-wide trust' }
    $script:trustPrompts++
    if ($script:noConsole) { throw [System.Management.Automation.PSInvalidOperationException]::new('Noninteractive') }
    return $script:trustAnswer
}

function Import-Certificate([string] $FilePath, [string] $CertStoreLocation, [string] $ErrorAction) {
    if ($CertStoreLocation -ne 'Cert:\LocalMachine\Root' -or $ErrorAction -ne 'Stop' -or
        ([IO.File]::ReadAllBytes($FilePath) -join ',') -ne '1,2,3') { throw 'Unexpected machine CA import' }
    $script:machineTrusted = $true
    $script:trustImports++
}

$script:machineTrusted = $false
$script:trustPrompts = 0
$script:trustImports = 0
$script:trustAnswer = ''
$script:noConsole = $false
$work = Join-Path ([IO.Path]::GetTempPath()) ('microstacks-test-ca-' + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $work | Out-Null
try {
    Trust-LocalCa ([byte[]](1,2,3)) '0123'
    if ($script:trustImports -ne 0) { throw 'Pressing Enter must not trust a CA' }
    $script:noConsole = $true
    Trust-LocalCa ([byte[]](1,2,3)) '0123'
    if ($script:trustImports -ne 0) { throw 'A noninteractive installer must not trust a CA' }
    $script:noConsole = $false
    $script:trustAnswer = 'yes'
    Trust-LocalCa ([byte[]](1,2,3)) '0123'
    if ($script:trustImports -ne 1 -or !$script:machineTrusted) { throw 'Approval must trust the CA machine-wide' }
    Trust-LocalCa ([byte[]](1,2,3)) '0123'
    if ($script:trustImports -ne 1 -or $script:trustPrompts -ne 3) { throw 'Reinstall must reuse machine trust' }
} finally { Remove-Item -LiteralPath $work -Recurse -Force }
Write-Host 'PASS: machine-wide trust requires explicit approval and is reused on reinstall'
