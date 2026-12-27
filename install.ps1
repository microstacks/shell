# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

#Requires -Version 5.1
[CmdletBinding()]
param(
    [string] $BundleDigest,
    [string] $BundleDirectory,
    [string[]] $IngressAllowedFrom,
    [switch] $VerifyOnly
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$registry = 'https://registry-1.docker.io/v2/microstacks/sandbox'
$tokenUrl = 'https://auth.docker.io/token?service=registry.docker.io&scope=repository:microstacks/sandbox:pull'
$artifactType = 'application/vnd.microstacks.sandbox.wsl.v1'
$bundlePins = @{
    AMD64 = 'sha256:fb5a99119a83b26e141c1e9777711597faea3d485b8fd79b3e91a64a164ae788'
    ARM64 = 'sha256:eaeaf527f6946c448def463fcc42742535d602b60896d64f2f04d6077c2d433c'
}
$bridgeMachines = @{ AMD64 = 0x8664; ARM64 = 0xaa64 }
$layerTypes = @{
    'sandbox-rootfs.tar.gz' = 'application/vnd.microstacks.sandbox.wsl.rootfs.v1.tar+gzip'
    'sandbox-bridge.exe' = 'application/vnd.microstacks.sandbox.wsl.bridge.v1.exe'
}
$distro = 'Microstacks'
$taskName = 'Microstacks Sandbox'
$firewallRuleName = 'MicrostacksSandboxRouterIngress'
$tunnelRuleName = 'MicrostacksSandboxWslTunnel'
$dnsZone = '.microstacks.local'
$wsl = Join-Path $env:SystemRoot 'System32\wsl.exe'
$curl = Join-Path $env:SystemRoot 'System32\curl.exe'
$install = Join-Path $env:LOCALAPPDATA 'Microstacks\Sandbox'

function Invoke-RegistryDownload {
    param([string] $Uri, [string] $Destination, [string] $Token = '', [string[]] $Accept = @())

    $flags = @('--disable', '--fail', '--silent', '--show-error', '--location',
        '--proto', '=https', '--proto-redir', '=https', '--connect-timeout', '15',
        '--retry', '2', '--output', $Destination)
    if ($Token) {
        # curl drops Authorization on cross-origin redirects; do not use --location-trusted.
        ('header = "Authorization: Bearer ' + $Token + '"') |
            & $curl @flags @Accept --config - $Uri
    } else {
        & $curl @flags @Accept $Uri
    }
    if ($LASTEXITCODE -ne 0) { throw "Download failed: $Uri" }
}

function Assert-Digest {
    param([string] $File, [string] $Expected)

    if ($Expected -cnotmatch '^sha256:[a-f0-9]{64}$') { throw 'Invalid SHA-256 descriptor' }
    $actual = 'sha256:' + (Get-FileHash -LiteralPath $File -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actual -cne $Expected) { throw "Digest verification failed for $(Split-Path -Leaf $File)" }
}

function Assert-BridgeArchitecture {
    param([string] $File)

    $reader = [IO.BinaryReader]::new([IO.File]::OpenRead($File))
    try {
        if ($reader.BaseStream.Length -lt 64 -or $reader.ReadUInt16() -ne 0x5a4d) {
            throw 'The Sandbox launcher is not a Windows executable'
        }
        $reader.BaseStream.Position = 0x3c
        $offset = $reader.ReadUInt32()
        if ($offset -lt 64 -or $offset -gt ($reader.BaseStream.Length - 6)) {
            throw 'The Sandbox launcher has an invalid PE header'
        }
        $reader.BaseStream.Position = $offset
        if ($reader.ReadUInt32() -ne 0x4550 -or $reader.ReadUInt16() -ne $bridgeMachines[$arch]) {
            throw "The Sandbox launcher does not match the $arch PowerShell architecture"
        }
    } finally {
        $reader.Dispose()
    }
}

function Get-Bundle {
    param([string] $Directory)

    $manifestFile = Join-Path $Directory 'manifest.json'
    if ($BundleDirectory) {
        Write-Host "Verifying local Ubuntu Sandbox bundle $BundleDigest"
        Copy-Item -LiteralPath (Join-Path $BundleDirectory 'sandbox-manifest.json') -Destination $manifestFile
    } else {
        Write-Host "Pulling from microstacks/sandbox@$BundleDigest"
        $tokenFile = Join-Path $Directory 'token.json'
        Invoke-RegistryDownload $tokenUrl $tokenFile
        $token = (Get-Content -Raw -LiteralPath $tokenFile | ConvertFrom-Json).token
        if ($token -cnotmatch '^[A-Za-z0-9._-]+$') { throw 'Invalid Docker Hub token' }
        Invoke-RegistryDownload "$registry/manifests/$BundleDigest" $manifestFile $token @(
            '--header', 'Accept: application/vnd.oci.image.manifest.v1+json'
        )
    }
    Assert-Digest $manifestFile $BundleDigest
    $manifest = Get-Content -Raw -LiteralPath $manifestFile | ConvertFrom-Json
    if ($manifest.schemaVersion -ne 2 -or $manifest.artifactType -cne $artifactType -or
        @($manifest.layers).Count -ne $layerTypes.Count) {
        throw 'The pinned manifest is not a WSL Sandbox bundle'
    }

    $seen = @{}
    foreach ($layer in $manifest.layers) {
        $name = $layer.annotations.'org.opencontainers.image.title'
        if (!$layerTypes.ContainsKey($name) -or $seen.ContainsKey($name) -or
            $layer.mediaType -cne $layerTypes[$name] -or $layer.digest -cnotmatch '^sha256:[a-f0-9]{64}$' -or
            $layer.size -le 0) {
            throw 'Invalid WSL bundle layer descriptor'
        }
        $seen[$name] = $true
        $id = $layer.digest.Substring(7, 12)
        $destination = Join-Path $Directory $name
        if ($BundleDirectory) {
            Copy-Item -LiteralPath (Join-Path $BundleDirectory $name) -Destination $destination
        } else {
            Write-Host "${id}: Pulling $name"
            Invoke-RegistryDownload "$registry/blobs/$($layer.digest)" $destination $token
        }
        if ((Get-Item -LiteralPath $destination).Length -ne $layer.size) {
            throw "Layer size mismatch for $name"
        }
        Assert-Digest $destination $layer.digest
        Write-Host "${id}: Download complete (SHA-256 verified)"
    }
    Assert-BridgeArchitecture (Join-Path $Directory 'sandbox-bridge.exe')
}

function Assert-LoopbackPort {
    param([int] $Port, [switch] $Udp)

    try {
        if ($Udp) {
            $socket = [Net.Sockets.UdpClient]::new([Net.Sockets.AddressFamily]::InterNetwork)
            try {
                $socket.ExclusiveAddressUse = $true
                $socket.Client.Bind([Net.IPEndPoint]::new([Net.IPAddress]::Loopback, $Port))
            } finally { $socket.Dispose() }
        } else {
            $listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, $Port)
            try {
                $listener.ExclusiveAddressUse = $true
                $listener.Start()
            } finally { $listener.Stop() }
        }
    } catch { throw "Sandbox requires an available local port 127.0.0.1:${Port}. $($_.Exception.Message)" }
}

function Invoke-Wsl {
    param([string[]] $Arguments)

    & $wsl @Arguments
    if ($LASTEXITCODE -ne 0) { throw "WSL command failed (exit $LASTEXITCODE): $($Arguments[0])" }
}

function Test-WslAvailable {
    $info = [Diagnostics.ProcessStartInfo]::new($wsl, '--version')
    $info.UseShellExecute = $false
    $info.CreateNoWindow = $true
    $info.RedirectStandardOutput = $true
    $probe = [Diagnostics.Process]::Start($info)
    try {
        $stdout = $probe.StandardOutput.ReadToEndAsync()
        if (!$probe.WaitForExit(15000)) {
            if (!$probe.HasExited) {
                try { $probe.Kill() } catch { if (!$probe.HasExited) { throw } }
            }
            return $false
        }
        if (!$stdout.Wait(1000)) { return $false }
        return $probe.ExitCode -eq 0 -and ($stdout.GetAwaiter().GetResult() -replace '\x00', '') -match '\d+\.\d+\.\d+'
    } finally {
        $probe.Dispose()
    }
}

function Initialize-Wsl {
    if (!(Test-Path -LiteralPath $wsl -PathType Leaf)) {
        throw 'Windows could not find wsl.exe. Update Windows 11 and try again.'
    }

    $platform = 'VirtualMachinePlatform'
    $restart = 'Restart Windows, then run the Microstacks installer again.'
    $state = (Get-WindowsOptionalFeature -Online -FeatureName $platform).State
    if ($state -in 'EnablePending', 'DisablePending') {
        Write-Warning $restart
        return $false
    }

    if (!(Test-WslAvailable)) {
        Write-Host 'Installing Windows Subsystem for Linux...'
        $setup = Start-Process -FilePath $wsl -ArgumentList '--install', '--web-download', '--no-distribution' `
            -NoNewWindow -Wait -PassThru
        if ($setup.ExitCode -in 1641, 3010) {
            Write-Warning $restart
            return $false
        }
        if ($setup.ExitCode -ne 0) {
            throw "WSL installation failed (exit $($setup.ExitCode)). See the Windows setup output above."
        }
        $state = (Get-WindowsOptionalFeature -Online -FeatureName $platform).State
        if ($state -in 'EnablePending', 'DisablePending' -or !(Test-WslAvailable)) {
            Write-Warning $restart
            return $false
        }
    }

    if ($state -ne 'Enabled') {
        Write-Host 'Enabling Virtual Machine Platform for WSL 2...'
        Enable-WindowsOptionalFeature -Online -FeatureName $platform -All -NoRestart | Out-Null
        Write-Warning $restart
        return $false
    }
    if (!(Get-Service -Name vmcompute -ErrorAction SilentlyContinue)) {
        throw 'The Windows compute service (vmcompute) is missing. Restart Windows and check Virtual Machine Platform before retrying.'
    }
    return $true
}

$arch = $env:PROCESSOR_ARCHITECTURE
if (![Environment]::Is64BitProcess -or !$arch -or !$bridgeMachines.ContainsKey($arch) -or
    ($env:PROCESSOR_ARCHITEW6432 -and $env:PROCESSOR_ARCHITEW6432 -ne $arch)) {
    throw 'Run native 64-bit PowerShell on x64 or ARM64 Windows'
}
if (!$BundleDigest) { $BundleDigest = $bundlePins[$arch] }
if ($BundleDigest -cnotmatch '^sha256:[a-f0-9]{64}$') {
    throw 'BundleDigest must be a SHA-256 digest of an Ubuntu 24.04 Sandbox bundle'
}
if ($BundleDirectory -and !(Test-Path -LiteralPath $BundleDirectory -PathType Container)) {
    throw "Bundle directory not found: $BundleDirectory"
}
if ((!$VerifyOnly -or !$BundleDirectory) -and !(Test-Path -LiteralPath $curl -PathType Leaf)) {
    throw 'Windows curl.exe is required'
}

if (!$VerifyOnly) {
    $program = Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'Microstacks\Sandbox'
    $firewallProfile = @('Private', 'Domain')
    $firewallSources = @('LocalSubnet')
    if ($PSBoundParameters.ContainsKey('IngressAllowedFrom')) {
        if (!$IngressAllowedFrom.Count) { throw 'Specify at least one IPv4 address or CIDR' }
        foreach ($source in $IngressAllowedFrom) {
            if ($source -notmatch '^(?:[0-9]{1,3}\.){3}[0-9]{1,3}(?:/(?:[1-9]|[12][0-9]|3[0-2]))?$') {
                throw "Expected a restricted IPv4 address or CIDR, got $source"
            }
            $ip = $source.Split('/')[0]
            if (@($ip.Split('.') | Where-Object { [int] $_ -gt 255 }).Count -gt 0) {
                throw "Invalid IPv4 address: $source"
            }
        }
        # Permit the explicit allowlist even on a cloud NIC using the Public profile.
        $firewallProfile = @('Any')
        $firewallSources = $IngressAllowedFrom
    }
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = [Security.Principal.WindowsPrincipal]::new($identity)
    if (!$principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
        throw 'Run this installer in administrator PowerShell as the user who will run stack'
    }
    if ((Test-Path -LiteralPath $install) -or (Test-Path -LiteralPath $program)) {
        throw 'A Microstacks installation already exists; it was not changed'
    }
    if (Get-ScheduledTask -TaskName $taskName -ErrorAction SilentlyContinue) {
        throw 'A Microstacks Sandbox scheduled task already exists; it was not changed'
    }
    if (Get-NetFirewallRule -Name $firewallRuleName, $tunnelRuleName -ErrorAction SilentlyContinue) {
        throw 'A Microstacks Sandbox ingress firewall rule already exists; it was not changed'
    }
    $existing = @(Get-DnsClientNrptRule | Where-Object { @($_.Namespace) -contains $dnsZone -or
        @($_.Namespace) -contains 'microstacks.local' })
    if ($existing.Count -gt 0) { throw 'An existing DNS rule for microstacks.local was not changed' }
    foreach ($port in 53, 80) { Assert-LoopbackPort $port }
    Assert-LoopbackPort 53 -Udp
    if (!(Initialize-Wsl)) { return }
    # A new WSL installation can return a nonzero exit code when no distributions exist.
    $distros = @(& $wsl --list --quiet 2>$null | ForEach-Object { ($_ -replace '\x00', '').Trim() })
    if ($LASTEXITCODE -eq 0 -and $distros -contains $distro) {
        throw "The $distro WSL distribution already exists; it was not changed"
    }
}

$work = Join-Path ([IO.Path]::GetTempPath()) ('microstacks-wsl-' + [Guid]::NewGuid())
$created = $false
$imported = $false
$taskCreated = $false
$programCreated = $false
$firewallCreated = $false
$tunnelRuleCreated = $false
$dnsRule = $null
New-Item -Path $work -ItemType Directory | Out-Null
try {
    Get-Bundle $work
    if ($VerifyOnly) {
        Write-Host "Verified Sandbox bundle $BundleDigest"
        return
    }

    New-Item -Path $install -ItemType Directory | Out-Null
    $created = $true
    New-Item -Path $program -ItemType Directory | Out-Null
    $programCreated = $true
    $guest = Join-Path $install 'distro'
    $bridge = Join-Path $program 'sandbox-bridge.exe'
    Copy-Item -LiteralPath (Join-Path $work 'sandbox-bridge.exe') -Destination $bridge
    Copy-Item -LiteralPath $bridge -Destination (Join-Path $program 'stack.exe')

    $rootfs = Join-Path $work 'sandbox-rootfs.tar'
    $inputFile = [IO.File]::OpenRead((Join-Path $work 'sandbox-rootfs.tar.gz'))
    try {
        $archive = [IO.Compression.GZipStream]::new($inputFile, [IO.Compression.CompressionMode]::Decompress)
        try {
            $outputFile = [IO.File]::Create($rootfs)
            try { $archive.CopyTo($outputFile) } finally { $outputFile.Dispose() }
        } finally { $archive.Dispose() }
    } finally { $inputFile.Dispose() }

    Write-Host 'Starting the Microstacks Sandbox (Ubuntu 24.04 on WSL 2)...'
    Invoke-Wsl @('--import', $distro, $guest, $rootfs, '--version', '2')
    $imported = $true
    $guestOS = Invoke-Wsl @('--distribution', $distro, '--user', 'root', '--exec', 'cat', '/etc/os-release') | Out-String
    if ($guestOS -notmatch '(?m)^ID="?ubuntu"?\r?$' -or $guestOS -notmatch '(?m)^VERSION_ID="?24\.04"?\r?$') {
        throw 'The imported Sandbox is not Ubuntu 24.04. Use a new Windows bundle.'
    }
    Invoke-Wsl @('--distribution', $distro, '--user', 'root', '--exec', 'systemctl', 'start', 'docker.service')

    $routes = (Invoke-Wsl @('--distribution', $distro, '--user', 'root', '--exec', '/usr/sbin/ip', '-j', '-4', 'route', 'show', 'default') |
        Out-String | ConvertFrom-Json)
    $wslNic = $(foreach ($route in $routes) {
        Get-NetIPAddress -AddressFamily IPv4 -IPAddress $route.gateway -ErrorAction SilentlyContinue |
            Where-Object { $_.InterfaceAlias -like 'vEthernet (WSL*' }
    }) | Select-Object -First 1
    if (!$wslNic) { throw 'Direct ingress requires the default WSL NAT gateway; no matching Windows WSL interface was found' }
    New-NetFirewallRule -Name $tunnelRuleName -DisplayName 'Microstacks Sandbox WSL reverse tunnel' `
        -Program $bridge -Direction Inbound -Action Allow -Protocol TCP -LocalPort 46883 `
        -Profile Any -InterfaceAlias $wslNic.InterfaceAlias -RemoteAddress LocalSubnet -EdgeTraversalPolicy Block | Out-Null
    $tunnelRuleCreated = $true

    $trigger = New-ScheduledTaskTrigger -AtLogOn -User $identity.Name
    $action = New-ScheduledTaskAction -Execute $bridge -Argument 'host' -WorkingDirectory $install
    $taskUser = New-ScheduledTaskPrincipal -UserId $identity.Name -LogonType Interactive -RunLevel Limited
    $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew `
        -RestartCount 10 -RestartInterval (New-TimeSpan -Minutes 1) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
    Register-ScheduledTask -TaskName $taskName -Trigger $trigger -Action $action -Principal $taskUser `
        -Settings $settings -ErrorAction Stop | Out-Null
    $taskCreated = $true
    Start-ScheduledTask -TaskName $taskName

    # Let the Windows edge claim loopback before guest Overlay starts DNS.
    $edgeListening = $false
    for ($attempt = 0; $attempt -lt 30; $attempt++) {
        $listeners = @(Get-NetTCPConnection -LocalAddress '127.0.0.1' -LocalPort 80 -State Listen -ErrorAction SilentlyContinue)
        foreach ($listener in $listeners) {
            $process = Get-Process -Id $listener.OwningProcess -ErrorAction SilentlyContinue
            if ($process -and $process.Path -eq $bridge) {
                $edgeListening = $true
                break
            }
        }
        if ($edgeListening) { break }
        Start-Sleep -Seconds 1
    }
    if (!$edgeListening) { throw "Windows edge did not open port 80. Check $install\edge.log" }
    Invoke-Wsl @('--distribution', $distro, '--user', 'root', '--exec', '/usr/local/bin/sandbox-prepare')

    $ready = $false
    for ($attempt = 0; $attempt -lt 45; $attempt++) {
        # The Windows listener reports ready after reading the guest inventory.
        $probe = & $curl --disable --noproxy '*' --fail --silent --max-time 2 `
            'http://127.0.0.1/.microstacks-sandbox-ready'
        if ($LASTEXITCODE -eq 0 -and $probe -ceq 'microstacks-wsl-v3' -and
            (Get-ScheduledTask -TaskName $taskName).State -eq 'Running') {
            $ready = $true
            break
        }
        Start-Sleep -Seconds 1
    }
    if (!$ready) { throw "The Windows edge did not start. Check the scheduled task and $install\edge.log" }

    New-NetFirewallRule -Name $firewallRuleName -DisplayName 'Microstacks Sandbox router ingress' `
        -Program $bridge -Direction Inbound -Action Allow -Protocol TCP `
        -Profile $firewallProfile -RemoteAddress $firewallSources -EdgeTraversalPolicy Block | Out-Null
    $firewallCreated = $true

    $dnsRule = Add-DnsClientNrptRule -Namespace $dnsZone -NameServers '127.0.0.1' -PassThru `
        -DisplayName 'Microstacks Sandbox' -Comment 'Managed by the Microstacks Windows installer'
    Clear-DnsClientCache
    $stackVersion = & (Join-Path $program 'stack.exe') --version
    if ($LASTEXITCODE -ne 0 -or !$stackVersion) { throw 'Windows stack.exe could not run Stack in the Sandbox' }
    Set-Content -LiteralPath (Join-Path $install 'bundle.digest') -Value $BundleDigest -Encoding Ascii
    Set-Content -LiteralPath (Join-Path $install 'dns.rule') -Value $dnsRule.Name -Encoding Ascii

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (($userPath -split ';') -notcontains $program) {
        $newPath = (@($userPath, $program) | Where-Object { $_ }) -join ';'
        [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
    }
    if (($env:Path -split ';') -notcontains $program) { $env:Path += ";$program" }

    Write-Host "$stackVersion is ready. Run stack info, then stack deploy github.com/microstacks/wordpress."
} catch {
    $installError = $_
    if ($created) {
        $log = Join-Path $install 'edge.log'
        if (Test-Path -LiteralPath $log -PathType Leaf) {
            Write-Warning "Windows edge log: $log"
            Get-Content -LiteralPath $log -Tail 20 -ErrorAction SilentlyContinue | ForEach-Object { Write-Warning $_ }
        }
    }
    if ($firewallCreated) { Remove-NetFirewallRule -Name $firewallRuleName -ErrorAction SilentlyContinue }
    if ($tunnelRuleCreated) { Remove-NetFirewallRule -Name $tunnelRuleName -ErrorAction SilentlyContinue }
    if ($dnsRule) {
        Remove-DnsClientNrptRule -Name $dnsRule.Name -Force -ErrorAction SilentlyContinue
        Clear-DnsClientCache -ErrorAction SilentlyContinue
    }
    if ($taskCreated) {
        Stop-ScheduledTask -TaskName $taskName -ErrorAction SilentlyContinue
        Unregister-ScheduledTask -TaskName $taskName -Confirm:$false -ErrorAction SilentlyContinue
    }
    if ($programCreated) { Remove-Item -LiteralPath $program -Recurse -Force -ErrorAction SilentlyContinue }
    if ($imported) {
        & $wsl --unregister $distro | Out-Null
        if ($LASTEXITCODE -ne 0) {
            $created = $false
            Write-Warning 'Could not unregister the incomplete Sandbox; its disk was left in place'
        }
    }
    if ($created) {
        # Do not touch any WSL files after a failed import, which may have left a registered distro.
        if (Test-Path -LiteralPath (Join-Path $install 'distro')) {
            Write-Warning "Inspect the incomplete Sandbox installation at $install before retrying"
        } else {
            Remove-Item -LiteralPath $install -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
    throw $installError
} finally {
    Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
}
