# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

#Requires -Version 5.1
param([switch] $PreviewOnly)

function Test-InstalledEdge([string] $Path, [string] $Directory) {
    return $Path -and (Split-Path -Parent $Path) -eq $Directory -and
        (Split-Path -Leaf $Path) -cmatch '^edge-[0-9a-f]{16}\.exe$'
}

function Remove-PathEntry([string] $Value, [string] $Directory) {
    return (($Value -split ';' | Where-Object { $_ -ne $Directory }) -join ';')
}

function Get-SandboxCaThumbprint([string] $Directory) {
    $config = Join-Path $Directory 'distro.txt'
    $wsl = Join-Path $env:SystemRoot 'System32\wsl.exe'
    if (!(Test-Path -LiteralPath $config -PathType Leaf) -or !(Test-Path -LiteralPath $wsl -PathType Leaf)) { return }
    $distro = ([string](Get-Content -LiteralPath $config -Raw)).Trim()
    if ($distro -notmatch '^[a-z0-9][a-z0-9._ -]*$') { return }
    $publicCa = '/var/lib/microstacks/windows-local-ca/root.crt'
    try {
        $fingerprint = (& $wsl --distribution $distro --user root --exec openssl x509 -in $publicCa -noout -sha1 -fingerprint 2>$null | Out-String) -replace '\x00', ''
        if ($LASTEXITCODE -eq 0 -and $fingerprint -match '(?m)^sha1 fingerprint=((?:[0-9a-f]{2}:){19}[0-9a-f]{2})\s*$') {
            return $Matches[1] -replace ':', ''
        }
    } catch {
        return
    }
}

function Remove-SandboxCa([string] $Directory) {
    $store = 'Cert:\LocalMachine\Root'
    $candidates = @(Get-ChildItem -LiteralPath $store | Where-Object Subject -eq 'CN=Microstacks Sandbox Local CA')
    if ($candidates.Count -eq 0) { return }
    $fingerprint = Get-SandboxCaThumbprint $Directory
    $cert = $candidates | Where-Object Thumbprint -eq $fingerprint | Select-Object -First 1
    if ($cert) {
        Remove-Item -LiteralPath "$store\$($cert.Thumbprint)"
    } else {
        Write-Warning 'The installed Sandbox CA could not be identified. Windows certificate trust was left unchanged.'
    }
}

function Remove-WindowsIntegration([string] $Directory) {
    foreach ($folder in @((Split-Path -Parent $Directory), $Directory)) {
        $item = Get-Item -LiteralPath $folder -Force -ErrorAction SilentlyContinue
        if ($item -and (!$item.PSIsContainer -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint))) {
            throw "Refusing to modify an unexpected Microstacks directory: $folder"
        }
    }

    $taskName = 'Microstacks Local Edge'
    $task = Get-ScheduledTask -TaskName $taskName -TaskPath '\' -ErrorAction SilentlyContinue
    if ($task) {
        $actions = @($task.Actions)
        if ($actions.Count -ne 1 -or !(Test-InstalledEdge $actions[0].Execute $Directory)) {
            throw 'The Microstacks edge task does not belong to this installation. Run the uninstaller as the Windows user who installed it.'
        }
    }
    $firewallName = 'MicrostacksWindowsEdgeControl'
    $firewall = Get-NetFirewallRule -Name $firewallName -ErrorAction SilentlyContinue
    if ($firewall) {
        $filters = @($firewall | Get-NetFirewallApplicationFilter)
        if ($filters.Count -ne 1 -or !(Test-InstalledEdge $filters[0].Program $Directory)) {
            throw 'The Microstacks firewall rule does not belong to this installation. No settings were changed.'
        }
    }

    if ($task) {
        if ($task.State -eq 'Running') { Stop-ScheduledTask -TaskName $taskName -TaskPath '\' }
        Unregister-ScheduledTask -TaskName $taskName -TaskPath '\' -Confirm:$false
    }
    if ($firewall) { Remove-NetFirewallRule -Name $firewallName }

    $rules = @(Get-DnsClientNrptRule | Where-Object {
        $_.DisplayName -eq $taskName -and
        @($_.Namespace).Count -eq 1 -and $_.Namespace -contains '.microstacks.local' -and
        @($_.NameServers).Count -eq 1 -and $_.NameServers -contains '127.0.6.7'
    })
    foreach ($rule in $rules) { Remove-DnsClientNrptRule -Name $rule.Name -Force }
    if ($rules.Count -gt 0) { Clear-DnsClientCache }

    Remove-SandboxCa $Directory
    if (Test-Path -LiteralPath $Directory -PathType Container) {
        Get-ChildItem -LiteralPath $Directory -File -Force | Where-Object {
            $_.Name -in 'stack.exe', 'distro.txt' -or $_.Name -cmatch '^edge-[0-9a-f]{16}\.exe$'
        } | ForEach-Object { Remove-Item -LiteralPath $_.FullName -Force }
    }
}

function Invoke-MicrostacksUninstall {
    [CmdletBinding(SupportsShouldProcess)]
    param()

    $ErrorActionPreference = 'Stop'
    Set-StrictMode -Version Latest
    if ($env:OS -ne 'Windows_NT') { throw 'The Microstacks PowerShell uninstaller is for Windows.' }
    $installDir = Join-Path $env:LOCALAPPDATA 'Microstacks\bin'
    if (!$PSCmdlet.ShouldProcess($installDir, 'Remove Microstacks Windows integration')) { return }
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = [Security.Principal.WindowsPrincipal]::new($identity)
    if (!$principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
        throw 'Run the uninstaller in Administrator PowerShell as the Windows user who installed Microstacks.'
    }
    Remove-WindowsIntegration $installDir
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if ($null -ne $userPath) {
        $newPath = Remove-PathEntry $userPath $installDir
        if ($newPath -cne $userPath) { [Environment]::SetEnvironmentVariable('Path', $newPath, 'User') }
    }
    $env:Path = Remove-PathEntry $env:Path $installDir
    Write-Host 'Microstacks Windows integration was removed. WSL, Ubuntu, Docker and their data were left unchanged.'
}

Invoke-MicrostacksUninstall -WhatIf:$PreviewOnly
