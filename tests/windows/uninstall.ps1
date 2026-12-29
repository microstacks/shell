# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$source = Join-Path $PSScriptRoot '../../uninstall.ps1'
$tokens = $null
$errors = $null
$ast = [Management.Automation.Language.Parser]::ParseFile($source, [ref]$tokens, [ref]$errors)
if ($errors.Count) { throw ($errors -join "`n") }
foreach ($fn in $ast.FindAll({ param($node) $node -is [Management.Automation.Language.FunctionDefinitionAst] }, $false)) {
    . ([scriptblock]::Create($fn.Extent.Text))
}

$work = Join-Path ([IO.Path]::GetTempPath()) ('microstacks-uninstall-test-' + [Guid]::NewGuid())
$bin = Join-Path $work 'Microstacks/bin'
New-Item -ItemType Directory -Path $bin -Force | Out-Null
$edge = Join-Path $bin 'edge-0123456789abcdef.exe'
$script:events = [Collections.Generic.List[string]]::new()
$script:installed = $true
$script:taskPath = $edge
$script:firewallPath = $edge
$taskName = 'Microstacks Local Edge'
$script:certificates = @(
    [pscustomobject]@{ Subject = 'CN=Microstacks Sandbox Local CA'; Thumbprint = 'A' * 40 }
    [pscustomobject]@{ Subject = 'CN=Microstacks Sandbox Local CA'; Thumbprint = 'B' * 40 }
    [pscustomobject]@{ Subject = 'CN=Other CA'; Thumbprint = 'C' * 40 }
)

function Get-ScheduledTask([string] $TaskName, [string] $TaskPath, [string] $ErrorAction) {
    if ($script:installed) { @{ State = 'Running'; Actions = @(@{ Execute = $script:taskPath }) } }
}
function Stop-ScheduledTask([string] $TaskName, [string] $TaskPath) { $script:events.Add("stop:$TaskName") }
function Unregister-ScheduledTask([string] $TaskName, [string] $TaskPath, [switch] $Confirm) { $script:events.Add("task:$TaskName") }
function Get-NetFirewallRule([string] $Name, [string] $ErrorAction) { if ($script:installed) { @{ Name = $Name } } }
function Get-NetFirewallApplicationFilter {
    param([Parameter(ValueFromPipeline)] $Rule)
    process { @{ Program = $script:firewallPath } }
}
function Remove-NetFirewallRule([string] $Name) { $script:events.Add("firewall:$Name") }
function Get-DnsClientNrptRule {
    if ($script:installed) {
        [pscustomobject]@{ Name = 'owned'; DisplayName = $taskName; Namespace = '.microstacks.local'; NameServers = '127.0.6.7' }
        [pscustomobject]@{ Name = 'foreign'; DisplayName = 'Other DNS'; Namespace = '.microstacks.local'; NameServers = '127.0.6.7' }
        [pscustomobject]@{ Name = 'mixed'; DisplayName = $taskName; Namespace = @('.microstacks.local', '.other.local'); NameServers = '127.0.6.7' }
    }
}
function Remove-DnsClientNrptRule([string] $Name, [switch] $Force) { $script:events.Add("dns:$Name") }
function Clear-DnsClientCache { $script:events.Add('flush') }
function Get-SandboxCaThumbprint([string] $Directory) { return 'B' * 40 }
function Get-ChildItem([string] $LiteralPath, [switch] $File, [switch] $Force) {
    if ($LiteralPath -eq 'Cert:\LocalMachine\Root') { return $script:certificates }
    Microsoft.PowerShell.Management\Get-ChildItem -LiteralPath $LiteralPath -File:$File -Force:$Force
}
function Remove-Item([string] $LiteralPath, [switch] $Recurse, [switch] $Force) {
    if ($LiteralPath -like 'Cert:\LocalMachine\Root\*') {
        $script:events.Add('cert:' + $LiteralPath.Substring($LiteralPath.LastIndexOf('\') + 1))
        return
    }
    Microsoft.PowerShell.Management\Remove-Item -LiteralPath $LiteralPath -Recurse:$Recurse -Force:$Force
}

try {
    foreach ($name in @('stack.exe', 'distro.txt', 'edge-0123456789abcdef.exe', 'notes.txt')) {
        New-Item -Path (Join-Path $bin $name) -ItemType File | Out-Null
    }
    $script:taskPath = Join-Path $work 'edge-0123456789abcdef.exe'
    try { Remove-WindowsIntegration $bin; throw 'Expected a foreign task to be rejected.' }
    catch { if ($_.Exception.Message -notlike 'The Microstacks edge task does not belong*') { throw } }
    if ($events.Count -ne 0) { throw 'Uninstall modified a foreign installation.' }
    $script:taskPath = $edge
    $script:firewallPath = Join-Path $work 'other.exe'
    try { Remove-WindowsIntegration $bin; throw 'Expected a foreign firewall rule to be rejected.' }
    catch { if ($_.Exception.Message -notlike 'The Microstacks firewall rule does not belong*') { throw } }
    if ($events.Count -ne 0) { throw 'Uninstall modified settings before validating ownership.' }
    $script:firewallPath = $edge

    Remove-WindowsIntegration $bin
    $expected = @("stop:$taskName", "task:$taskName", 'firewall:MicrostacksWindowsEdgeControl', 'dns:owned', 'flush', ('cert:' + ('B' * 40)))
    if (($events -join ',') -ne ($expected -join ',')) { throw "Unexpected uninstall actions: $events" }
    if ((Get-ChildItem -LiteralPath $bin -File).Name -ne 'notes.txt') { throw 'Uninstall changed unrelated files.' }
    if ((Remove-PathEntry "$bin;other;$bin;tools" $bin) -ne 'other;tools') { throw 'Uninstall changed unrelated PATH entries.' }

    $script:installed = $false
    $script:certificates = @()
    $events.Clear()
    Remove-WindowsIntegration $bin
    if ($events.Count -ne 0) { throw 'Uninstall is not idempotent.' }
    Write-Host 'PASS: Windows uninstall removes only matching integration and CA, preserves unrelated files, and is safe to rerun.'

    $previousOS = $env:OS
    $previousAppData = $env:LOCALAPPDATA
    try {
        $env:OS = 'Windows_NT'
        $env:LOCALAPPDATA = $work
        $scriptText = Get-Content -LiteralPath $source -Raw
        $preview = $scriptText.Replace('Invoke-MicrostacksUninstall -WhatIf:$PreviewOnly', 'Invoke-MicrostacksUninstall -WhatIf')
        if ($preview -ceq $scriptText) { throw 'Refusing to execute the uninstaller without preview mode.' }
        & { $preview | Invoke-Expression }
        Write-Host 'PASS: the PowerShell download-and-run pipeline reaches the preview guard.'
    } finally {
        $env:OS = $previousOS
        $env:LOCALAPPDATA = $previousAppData
    }
} finally {
    Remove-Item -LiteralPath $work -Recurse -Force
}
