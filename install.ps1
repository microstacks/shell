# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

#Requires -Version 5.1
[CmdletBinding()]
param([string] $Distribution, [switch] $VerifyOnly, [string] $ComponentDirectory, [switch] $WithLocalCA)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$components = @{
    AMD64 = @('@WINDOWS_AMD64_SHA256@', '@WINDOWS_EDGE_AMD64_SHA256@', '@WSL_EDGE_AMD64_SHA256@')
    ARM64 = @('@WINDOWS_ARM64_SHA256@', '@WINDOWS_EDGE_ARM64_SHA256@', '@WSL_EDGE_ARM64_SHA256@')
}
$release = '@WINDOWS_RELEASE@'
$releaseAssets = "https://github.com/microstacks/shell/releases/download/$release"
$wsl = Join-Path $env:SystemRoot 'System32\wsl.exe'
$curl = Join-Path $env:SystemRoot 'System32\curl.exe'
$installDir = Join-Path $env:LOCALAPPDATA 'Microstacks\bin'
$arch = $env:PROCESSOR_ARCHITECTURE
if (![Environment]::Is64BitProcess -or !$arch -or !$components.ContainsKey($arch) -or
    ($env:PROCESSOR_ARCHITEW6432 -and $env:PROCESSOR_ARCHITEW6432 -ne $arch)) {
    throw 'Run native 64-bit PowerShell on x64 or ARM64 Windows'
}
$pins = $components[$arch]
if (@($pins | Where-Object { $_ -cnotmatch '^sha256:[a-f0-9]{64}$' }).Count -ne 0) {
    throw "This installer is not packaged for $arch. Use install.ps1 from a Microstacks release."
}
if ($Distribution -and $Distribution -notmatch '^[a-z0-9][a-z0-9._ -]*$') { throw 'Invalid WSL distribution name' }

function Read-WslProbe([string] $Arguments) {
    $info = [Diagnostics.ProcessStartInfo]::new($wsl, $Arguments)
    $info.UseShellExecute = $false
    $info.CreateNoWindow = $true
    $info.RedirectStandardOutput = $true
    $info.RedirectStandardError = $true
    $probe = [Diagnostics.Process]::Start($info)
    try {
        $stdout = $probe.StandardOutput.ReadToEndAsync()
        $stderr = $probe.StandardError.ReadToEndAsync()
        if (!$probe.WaitForExit(15000)) {
            if (!$probe.HasExited) {
                try { $probe.Kill() } catch { if (!$probe.HasExited) { throw } }
            }
            return ''
        }
        if ($probe.ExitCode -ne 0 -or !$stdout.Wait(1000) -or !$stderr.Wait(1000)) { return '' }
        return $stdout.GetAwaiter().GetResult() -replace '\x00', ''
    } finally {
        $probe.Dispose()
    }
}

function Test-WslAvailable { (Read-WslProbe '--version') -match '\d+\.\d+\.\d+' }

function Request-WindowsRestart([string] $Reason, [switch] $AlreadyRestarting) {
    Write-Warning "Windows must restart to finish setting up WSL 2: $Reason."
    Write-Host 'After Windows restarts, run the same Microstacks install command again.'
    if ($AlreadyRestarting -or [Diagnostics.Process]::GetCurrentProcess().SessionId -eq 0) { return }
    try { $restart = Read-Host 'Save your work first. Restart Windows now? [y/N]' }
    catch [System.Management.Automation.PSInvalidOperationException] { return }
    if ($restart -match '^(y|yes)$') { Restart-Computer }
}

function Test-WindowsServicingRestartPending {
    return (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending') -or
        (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired')
}

function Invoke-WslSetup {
    param([string[]] $Arguments)
    $setup = Start-Process -FilePath $wsl -ArgumentList $Arguments -NoNewWindow -Wait -PassThru
    if ($setup.ExitCode -in 1641, 3010) {
        Request-WindowsRestart 'the WSL installer reported a pending restart' -AlreadyRestarting:($setup.ExitCode -eq 1641)
        return $false
    }
    if ($setup.ExitCode -ne 0) { throw "WSL setup failed (exit $($setup.ExitCode)). See the Windows setup output above." }
    return $true
}

function Install-OfficialWsl {
    $version = '3.0.5'
    $checksums = @{
        AMD64 = '2313efc5873e3f8552f42e77f950fabd913c0289078fa89d2100f3421a525eaa'
        ARM64 = '0596d4e3f4df1d7c78eed39ac83576863a9fd663c90fac35f76ba7d2c8d79157'
    }
    $platform = if ($arch -eq 'AMD64') { 'x64' } else { 'arm64' }
    $asset = "wsl.$version.0.$platform.msi"
    $folder = Join-Path ([IO.Path]::GetTempPath()) ('microstacks-wsl-' + [Guid]::NewGuid())
    New-Item -ItemType Directory -Path $folder | Out-Null
    try {
        $file = Join-Path $folder $asset
        $url = "https://github.com/microsoft/WSL/releases/download/$version/$asset"
        Write-Host "Downloading Microsoft WSL $version for $platform..."
        & $curl --disable --fail --silent --show-error --location --proto '=https' --proto-redir '=https' `
            --connect-timeout 15 --max-time 600 --retry 2 --output $file $url
        if ($LASTEXITCODE -ne 0) { throw 'Could not download the Microsoft WSL installer' }
        if ((Get-FileHash -Algorithm SHA256 -LiteralPath $file).Hash -ne $checksums[$arch]) {
            throw 'Microsoft WSL installer checksum did not match'
        }
        Write-Host 'Installing Windows Subsystem for Linux...'
        $msi = Join-Path $env:SystemRoot 'System32\msiexec.exe'
        $setup = Start-Process -FilePath $msi -ArgumentList @('/i', "`"$file`"", '/qn', '/norestart') `
            -NoNewWindow -Wait -PassThru
        if ($setup.ExitCode -notin 0, 1641, 3010) { throw "Microsoft WSL installation failed (exit $($setup.ExitCode))" }
        return [int]$setup.ExitCode
    } finally {
        Remove-Item -LiteralPath $folder -Recurse -Force
    }
}

function Initialize-Wsl {
    if (!(Test-Path -LiteralPath $wsl -PathType Leaf)) {
        throw 'Windows could not find wsl.exe. Update Windows 11 and try again.'
    }
    $platform = 'VirtualMachinePlatform'
    $state = (Get-WindowsOptionalFeature -Online -FeatureName $platform).State
    if ($state -in 'EnablePending', 'DisablePending') {
        Request-WindowsRestart 'a Virtual Machine Platform change is pending'
        return $false
    }
    $exitCode = 0
    if (!(Test-WslAvailable)) {
        $exitCode = Install-OfficialWsl
        if ($exitCode -eq 1641) {
            Request-WindowsRestart 'the Microsoft WSL installer initiated a restart' -AlreadyRestarting
            return $false
        }
        $state = (Get-WindowsOptionalFeature -Online -FeatureName $platform).State
        if ($state -in 'EnablePending', 'DisablePending') {
            Request-WindowsRestart 'Windows has not finished applying the WSL installation'
            return $false
        }
    }
    if ($state -ne 'Enabled') {
        Write-Host 'Enabling Virtual Machine Platform for WSL 2...'
        Enable-WindowsOptionalFeature -Online -FeatureName $platform -All -NoRestart | Out-Null
        Request-WindowsRestart 'Virtual Machine Platform was just enabled'
        return $false
    }
    if ($exitCode -eq 3010) {
        Request-WindowsRestart 'the Microsoft WSL installer reported a pending restart'
        return $false
    }
    if (!(Get-Service -Name vmcompute -ErrorAction SilentlyContinue)) {
        if (Test-WindowsServicingRestartPending) {
            Request-WindowsRestart 'Windows servicing is pending and the WSL compute service is not available yet'
            return $false
        }
        throw 'Windows compute service (vmcompute) is missing. Restart Windows and check Virtual Machine Platform.'
    }
    if (!(Test-WslAvailable)) { throw 'Microsoft WSL was installed but wsl.exe cannot start. Check the WSL service before retrying.' }
    return $true
}

function Get-WslDistros {
    foreach ($line in ((Read-WslProbe '--list --verbose') -split '\r?\n')) {
        if ($line -match '^\s*\*?\s*(\S.*?)\s{2,}\S.*?\s{2,}([12])\s*$') {
            [pscustomobject]@{ Name = $Matches[1]; Version = [int]$Matches[2] }
        }
    }
}

function Test-Ubuntu2404([string] $Name) {
    $release = (& $wsl -d $Name -u root --exec cat /etc/os-release | Out-String) -replace '\x00', ''
    return $LASTEXITCODE -eq 0 -and $release -match '(?m)^ID="?ubuntu"?\r?$' -and
        $release -match '(?m)^VERSION_ID="?24\.04"?\r?$'
}

function Initialize-UbuntuSystemd {
    $init = ((& $wsl -d $Distribution -u root --exec cat /proc/1/comm | Out-String) -replace '\x00', '').Trim()
    if ($LASTEXITCODE -ne 0) { throw "Could not start $Distribution" }
    if ($init -eq 'systemd') { return }
    Write-Host "Enabling systemd in $Distribution..."
    $setup = @'
set -eu
conf=/etc/wsl.conf
[ ! -L "$conf" ]
input=$conf
[ -f "$input" ] || input=/dev/null
temp=$(mktemp /etc/.microstacks-wsl.XXXXXXXX)
trap 'rm -f "$temp"' EXIT
awk '
    function finish() { if (boot && !setting) print "systemd=true" }
    /^[[:space:]]*\[/ {
        finish()
        boot = (tolower($0) ~ /^[[:space:]]*\[boot\][[:space:]]*([#;].*)?$/)
        if (boot) { seen = 1; setting = 0 }
    }
    boot && tolower($0) ~ /^[[:space:]]*systemd[[:space:]]*=/ {
        if (!setting) { print "systemd=true"; setting = 1 }
        next
    }
    { print }
    END { finish(); if (!seen) print "\n[boot]\nsystemd=true" }
' "$input" > "$temp"
if [ -f "$conf" ]; then chmod --reference="$conf" "$temp"; else chmod 644 "$temp"; fi
mv -T "$temp" "$conf"
'@
    $payload = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes(($setup -replace "`r", '') + "`n"))
    & $wsl -d $Distribution -u root --exec /bin/sh -c "printf %s $payload | base64 -d | /bin/sh"
    if ($LASTEXITCODE -ne 0) { throw "Could not enable systemd in $Distribution" }
    & $wsl --terminate $Distribution
    if ($LASTEXITCODE -ne 0) { throw "Could not restart $Distribution to enable systemd" }
}

function Save-Component([string] $Directory, [string] $Asset, [string] $Pin) {
    $file = Join-Path $Directory $Asset
    $flags = @('--disable', '--fail', '--silent', '--show-error', '--location', '--proto', '=https',
        '--proto-redir', '=https', '--connect-timeout', '15', '--max-time', '120', '--retry', '2')
    if ($ComponentDirectory) {
        Copy-Item -LiteralPath (Join-Path $ComponentDirectory $Asset) -Destination $file
    } else {
        & $curl @flags --output $file "$releaseAssets/$Asset"
        if ($LASTEXITCODE -ne 0) { throw "Could not download $Asset" }
    }
    $actual = 'sha256:' + (Get-FileHash -Algorithm SHA256 -LiteralPath $file).Hash.ToLowerInvariant()
    if ($actual -cne $Pin) { throw "$Asset checksum did not match" }
    return $file
}

function Trust-LocalCa([byte[]] $Certificate, [string] $Thumbprint) {
    $store = 'Cert:\LocalMachine\Root'
    $storePath = "$store\$Thumbprint"
    if (Test-Path -LiteralPath $storePath) { return }

    Write-Host 'Trust the Microstacks Sandbox CA to enable HTTPS for local stacks.'
    try { $consent = Read-Host 'Trust this CA for all Windows users on this machine? [y/N]' }
    catch [System.Management.Automation.PSInvalidOperationException] { $consent = '' }
    if ($consent -notmatch '^(y|yes)$') {
        Write-Warning 'The CA was not trusted. Stacks that require HTTPS may not work.'
        return
    }

    $file = Join-Path $work 'microstacks-root.cer'
    [IO.File]::WriteAllBytes($file, $Certificate)
    try {
        Import-Certificate -FilePath $file -CertStoreLocation $store -ErrorAction Stop | Out-Null
    } catch {
        Write-Warning "Windows could not import the Sandbox CA. $($_.Exception.Message)"
    }
    if (!(Test-Path -LiteralPath $storePath)) {
        Write-Warning 'Windows did not trust the CA. Stacks that require HTTPS may not work.'
    }
}

function Install-LocalTls {
    $provision = @'
set -eu
umask 077
for tool in openssl; do
    if ! command -v "$tool" >/dev/null; then
        apt-get update >&2
        apt-get install -y --no-install-recommends openssl >&2
        break
    fi
done
dock() { docker --host unix:///var/run/docker.sock "$@"; }
state=/var/lib/microstacks/windows-local-ca
install -d -m 700 /var/lib/microstacks
exec 9>/var/lib/microstacks/windows-tls.lock
flock 9
if [ ! -e "$state" ] && [ ! -L "$state" ]; then
    stage=$(mktemp -d "${state}.XXXXXXXX")
    trap 'rm -rf -- "$stage"' EXIT
    cd "$stage"
    cat > ca.cnf <<'CNF'
[req]
prompt = no
distinguished_name = dn
x509_extensions = ca
[dn]
CN = Microstacks Sandbox Local CA
[ca]
basicConstraints = critical,CA:TRUE,pathlen:0
keyUsage = critical,keyCertSign,cRLSign
subjectKeyIdentifier = hash
nameConstraints = critical,permitted;DNS:.microstacks.local
CNF
    openssl ecparam -name prime256v1 -genkey -noout -out root.key
    openssl req -new -x509 -sha256 -days 3650 -config ca.cnf -key root.key -out root.crt
    rm -f ca.cnf
    mv -T "$stage" "$state"
    trap - EXIT
fi
[ -d "$state" ] && [ ! -L "$state" ] && [ "$(stat -c '%u:%a' "$state")" = 0:700 ]
cd "$state"
for file in root.crt root.key; do
    [ -f "$file" ] && [ ! -L "$file" ] && [ "$(stat -c '%u:%a' "$file")" = 0:600 ] || exit 1
done
if [ ! -s wildcard.key ]; then
    openssl ecparam -name prime256v1 -genkey -noout -out wildcard.key.new
    mv -T wildcard.key.new wildcard.key
fi
[ -f wildcard.key ] && [ ! -L wildcard.key ] && [ "$(stat -c '%u:%a' wildcard.key)" = 0:600 ]
if ! openssl x509 -checkend 2592000 -noout -in wildcard.crt >/dev/null 2>&1; then
    openssl req -new -sha256 -subj '/CN=*.microstacks.local' -key wildcard.key -out wildcard.csr
    cat > leaf.cnf <<'CNF'
[server]
basicConstraints = critical,CA:FALSE
keyUsage = critical,digitalSignature
extendedKeyUsage = serverAuth
subjectAltName = DNS:*.microstacks.local
CNF
    openssl x509 -req -sha256 -days 365 -in wildcard.csr -out wildcard.crt.new -CA root.crt -CAkey root.key \
        -set_serial "0x$(openssl rand -hex 16)" -extfile leaf.cnf -extensions server
    mv -T wildcard.crt.new wildcard.crt
    rm -f wildcard.csr leaf.cnf
fi
openssl verify -verify_hostname smoke.microstacks.local -CAfile root.crt wildcard.crt >&2
helper=alpine@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f
if ! dock image inspect "$helper" >/dev/null 2>&1; then dock pull "$helper" >&2; fi
tar -cf - wildcard.crt wildcard.key | dock run --rm --pull=never --network none -i --user 0 \
    --mount type=volume,source=microstacks-local-tls,target=/tls,volume-nocopy \
    --entrypoint /bin/sh "$helper" -ec '
        umask 077
        stage=$(mktemp -d /tls/.windows-tls.XXXXXXXX)
        trap "rm -rf -- \"\$stage\"" EXIT
        tar -xf - -C "$stage" wildcard.crt wildcard.key
        [ -s "$stage/wildcard.crt" ] && [ -s "$stage/wildcard.key" ]
        cat > "$stage/Caddyfile" <<"CADDY"
{
	auto_https disable_redirects
}

http://{$DOMAIN}:80 {
	bind {$BIND_ADDRESS:0.0.0.0}
	reverse_proxy 127.0.0.1:80
}

https://{$DOMAIN}:443 {
	bind {$BIND_ADDRESS:0.0.0.0}
	tls /run/microstacks/tls/local/wildcard.crt /run/microstacks/tls/local/wildcard.key
	reverse_proxy 127.0.0.1:80
}
CADDY
        if [ -e /tls/local ] || [ -L /tls/local ]; then
            [ -d /tls/local ] && [ ! -L /tls/local ] &&
            cmp -s "$stage/wildcard.key" /tls/local/wildcard.key || {
                echo "Refusing to replace a different local TLS certificate." >&2; exit 1;
            }
            if ! cmp -s "$stage/wildcard.crt" /tls/local/wildcard.crt; then
                mv -fT "$stage/wildcard.crt" /tls/local/wildcard.crt
            fi
            if [ ! -e /tls/local/Caddyfile ] && [ ! -L /tls/local/Caddyfile ]; then
                mv -T "$stage/Caddyfile" /tls/local/Caddyfile
            fi
        else
            mv -T "$stage" /tls/local
        fi
    '
openssl x509 -in root.crt -outform DER | base64 -w 0
'@
    $payload = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes(($provision -replace "`r", '') + "`n"))
    $publicCa = ((& $wsl -d $Distribution -u root --exec /bin/sh -c "printf %s $payload | base64 -d | /bin/sh" | Out-String) -replace '\x00', '').Trim()
    if ($LASTEXITCODE -ne 0 -or $publicCa -cnotmatch '^[A-Za-z0-9+/]+=*$') {
        throw 'Could not provision the Microstacks Sandbox TLS volume'
    }
    $cert = [Security.Cryptography.X509Certificates.X509Certificate2]::new([Convert]::FromBase64String($publicCa))
    try {
        Trust-LocalCa $cert.RawData $cert.Thumbprint
    } finally {
        $cert.Dispose()
    }
}

function Install-LocalEdge([string] $Launcher) {
    $taskName = 'Microstacks Local Edge'
    $user = [Security.Principal.WindowsIdentity]::GetCurrent().Name
    $suffix = '.microstacks.local'
    $address = '127.0.6.7'
    $rules = @(Get-DnsClientNrptRule | Where-Object { $_.Namespace -contains $suffix })
    foreach ($rule in $rules) {
        if ($rule.DisplayName -ne $taskName -or $rule.NameServers -ne $address) {
            throw "A DNS policy already owns $suffix. Remove the conflicting policy before rerunning Microstacks setup."
        }
    }
    $adapters = @(Get-NetAdapter -IncludeHidden | Where-Object Name -like 'vEthernet (WSL*' | Select-Object -ExpandProperty Name)
    if ($adapters.Count -eq 0) { throw 'Microstacks local ingress requires the WSL NAT adapter.' }
    $firewall = 'MicrostacksWindowsEdgeControl'
    # Allow the router control connection only on the private WSL adapter.
    if (Get-NetFirewallRule -Name $firewall -ErrorAction SilentlyContinue) {
        Remove-NetFirewallRule -Name $firewall
    }
    New-NetFirewallRule -Name $firewall -DisplayName 'Microstacks WSL reverse tunnels' -Direction Inbound `
        -Action Allow -Protocol TCP -LocalPort 46883 -Program $Launcher -InterfaceAlias $adapters `
        -RemoteAddress LocalSubnet | Out-Null
    $action = New-ScheduledTaskAction -Execute $Launcher -Argument "host `"$Distribution`""
    $trigger = New-ScheduledTaskTrigger -AtLogOn -User $user
    $principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
    $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 3 `
        -RestartInterval (New-TimeSpan -Minutes 1) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
    Register-ScheduledTask -TaskName $taskName -Action $action -Trigger $trigger `
        -Principal $principal -Settings $settings -Force | Out-Null
    Start-ScheduledTask -TaskName $taskName
    $ready = $false
    for ($i = 0; $i -lt 25; $i++) {
        $listeners = @(Get-NetTCPConnection -LocalAddress $address -State Listen -ErrorAction SilentlyContinue)
        $ports = @($listeners | Select-Object -ExpandProperty LocalPort)
        if ($ports -contains 53 -and (Get-ScheduledTask -TaskName $taskName).State -eq 'Running') {
            try {
                $reply = @(Resolve-DnsName -Name '_edge-ready.microstacks.local.' -Server $address -Type TXT `
                    -DnsOnly -NoHostsFile -ErrorAction Stop | ForEach-Object Strings)
                if ($reply -contains 'ready') { $ready = $true; break }
            } catch [Microsoft.Management.Infrastructure.CimException] {
                # The WSL broker may not have returned its first inventory yet.
            }
        }
        Start-Sleep -Seconds 1
    }
    if (!$ready) { throw 'The Windows local edge did not start. See Microstacks\edge.log under LOCALAPPDATA.' }
    if ($rules.Count -eq 0) {
        Add-DnsClientNrptRule -Namespace $suffix -NameServers $address -DisplayName $taskName | Out-Null
    }
    Clear-DnsClientCache
}

function Update-ExistingWindowsRouters {
    $migrate = @'
set -eu
dock() { docker --host unix:///var/run/docker.sock "$@"; }
if [ "$(dock info --format '{{.Swarm.Nodes}}')" != 1 ]; then
    printf '%s\n' 'Skipping router migration on a non-local Swarm.' >&2
    exit 0
fi
for kind in gateway router; do
    ids=$(dock service ls -q --filter label=com.microstacks.vector.map --filter "label=com.microstacks.block.type=$kind")
    for id in $ids; do
        labels=$(dock service inspect --format '{{index .Spec.Labels "com.microstacks.vector.map"}} {{index .Spec.Labels "com.microstacks.block.path"}}' "$id")
        name=${labels%% *}
        [ -n "$name" ] && [ "${labels#* }" = "$name" ] || continue
        active=$(dock service inspect --format '{{with .Spec.Mode.Replicated}}{{.Replicas}}{{end}}' "$id")
        [ "${active:-0}" -gt 0 ] || continue
        mounts=$(dock service inspect --format '{{range .Spec.TaskTemplate.ContainerSpec.Mounts}}{{println .Target}}{{end}}' "$id")
        if printf '%s\n' "$mounts" | grep -Fxq /run/microstacks-host; then continue; fi
        dock service update --detach=true --no-resolve-image \
            --mount-add type=bind,source=/run/microstacks,target=/run/microstacks-host,readonly "$id" >/dev/null
        printf 'Updated the router for %s to use the Windows edge.\n' "$name"
    done
done
'@
    $payload = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes(($migrate -replace "`r", '') + "`n"))
    & $wsl -d $Distribution -u root --exec /bin/sh -c "printf %s $payload | base64 -d | /bin/sh"
    if ($LASTEXITCODE -ne 0) { throw 'Could not switch existing Windows stack routers to the reverse-tunnel edge' }
}

if (!$VerifyOnly) {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = [Security.Principal.WindowsPrincipal]::new($identity)
    if (!$principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
        throw 'Run this installer in Administrator PowerShell as the Windows user who will run stack.exe'
    }
    if (!(Initialize-Wsl)) { return }
    $distros = @(Get-WslDistros)
    $names = @($distros | ForEach-Object { $_.Name })
    $config = Join-Path $installDir 'distro.txt'
    if (!$Distribution -and (Test-Path -LiteralPath $config -PathType Leaf)) {
        $saved = (Get-Content -Raw -LiteralPath $config).Trim()
        if ($names -contains $saved) { $Distribution = $saved }
    }
    if (!$Distribution) {
        $Distribution = 'Ubuntu-24.04'
        if ($names -notcontains $Distribution -and
            @($distros | Where-Object { $_.Name -eq 'Ubuntu' -and $_.Version -eq 2 }).Count -gt 0 -and
            (Test-Ubuntu2404 'Ubuntu')) { $Distribution = 'Ubuntu' }
    }
    $selected = $distros | Where-Object Name -EQ $Distribution | Select-Object -First 1
    $newDistro = !$selected
    if (!$selected) {
        if ($Distribution -ne 'Ubuntu-24.04') { throw "WSL distribution '$Distribution' is not registered" }
        Write-Host 'Installing official Ubuntu 24.04 for WSL...'
        if (!(Invoke-WslSetup @('--install', '--web-download', '-d', 'Ubuntu-24.04', '--no-launch'))) { return }
        $selected = Get-WslDistros | Where-Object Name -EQ $Distribution | Select-Object -First 1
        if (!$selected) { throw 'Ubuntu registration is not complete. Open Ubuntu 24.04 once from Start, then rerun this command.' }
    }
    if ($selected.Version -ne 2) {
        if (!$newDistro) {
            throw "$Distribution is running under WSL 1. Convert that distro to WSL 2 before installing Microstacks."
        }
        if (!(Invoke-WslSetup @('--set-version', 'Ubuntu-24.04', '2'))) { return }
    }
    if (!(Test-Ubuntu2404 $Distribution)) { throw "The selected distro '$Distribution' is not Ubuntu 24.04" }
}

$work = Join-Path ([IO.Path]::GetTempPath()) ('microstacks-windows-' + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $work | Out-Null
try {
    Write-Host 'Downloading Windows and WSL runtime components...'
    $platform = $arch.ToLowerInvariant()
    $launcherFile = Save-Component $work "stack-windows-$platform.exe" $pins[0]
    $edgeFile = Save-Component $work "edge-windows-$platform.exe" $pins[1]
    $guestFile = Save-Component $work "edge-linux-$platform" $pins[2]
    if ($VerifyOnly) {
        Write-Host "Verified the $arch Windows and WSL runtime components."
        return
    }

    Write-Host "Setting up Microstacks in $Distribution..."
    Initialize-UbuntuSystemd
    $localAssets = 'release'
    if ($ComponentDirectory -and (Test-Path -LiteralPath (Join-Path $ComponentDirectory 'install.sh') -PathType Leaf)) {
        $componentPath = (Resolve-Path -LiteralPath $ComponentDirectory).Path
        $ubuntuPath = ((& $wsl -d $Distribution -u root --exec wslpath -u $componentPath | Out-String) -replace '\x00', '').Trim()
        if ($LASTEXITCODE -ne 0 -or !$ubuntuPath.StartsWith('/')) { throw 'Could not locate the local Linux release assets in WSL' }
        $localAssets = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($ubuntuPath))
    }
    $linuxSetup = @'
set -eu
version=$1
if [ "$(cat /proc/1/comm)" != systemd ]; then
    echo 'Enable systemd in /etc/wsl.conf and restart this Ubuntu distro before retrying.' >&2
    exit 1
fi
stack=/usr/local/bin/stack
installed=$({ "$stack" --version || true; } 2>/dev/null)
installed=${installed#Microstacks version }
installed=${installed%%+*}
if [ -x "$stack" ] && [ ! -L "$stack" ] &&
    LC_ALL=C grep -aqF 'github.com/microstacks/shell' "$stack" &&
    [ "$installed" = "$version" ] &&
    "$stack" info 2>/dev/null | grep -Fxq 'Health: healthy'; then
    printf '%s\n' 'Using the existing Microstacks installation.'
    exit 0
fi
if [ "$2" != release ]; then
    assets=$(printf %s "$2" | base64 -d)
    MICROSTACKS_RELEASE_DIR="$assets" sh "$assets/install.sh" --external-dns
    exit 0
fi
if ! command -v curl >/dev/null 2>&1; then
    apt-get update
    apt-get install -y ca-certificates curl
fi
installer=$(mktemp)
trap 'rm -f "$installer"' EXIT
curl -fsSL --proto '=https' --proto-redir '=https' "https://github.com/microstacks/shell/releases/download/v$version/install.sh" -o "$installer"
sh "$installer" --external-dns
'@
    # Preserve shell quoting across Windows PowerShell's native argument marshalling.
    $payload = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes(($linuxSetup -replace "`r", '') + "`n"))
    & $wsl -d $Distribution -u root --exec /bin/sh -c "printf %s $payload | base64 -d | /bin/sh -s -- $($release.Substring(1)) $localAssets"
    if ($LASTEXITCODE -ne 0) { throw "Linux Microstacks installation failed in $Distribution (exit $LASTEXITCODE)" }

    $guestPath = ((& $wsl -d $Distribution -u root --exec wslpath -u $guestFile | Out-String) -replace '\x00', '').Trim()
    if ($LASTEXITCODE -ne 0 -or !$guestPath.StartsWith('/')) { throw 'Could not locate the WSL edge helper' }
    $installGuest = @'
set -eu
source=$(printf %s __GUEST_PATH__ | base64 -d)
dest=/usr/local/libexec/microstacks
install -d -m 0755 "$dest"
tmp=$(mktemp "$dest/.windows-edge.XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
install -m 0755 -- "$source" "$tmp"
[ "$(sha256sum "$tmp" | cut -d ' ' -f 1)" = __GUEST_PIN__ ]
mv -fT "$tmp" "$dest/windows-edge"
'@
    $pathPayload = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($guestPath))
    $installGuest = $installGuest.Replace('__GUEST_PATH__', $pathPayload).Replace('__GUEST_PIN__', $pins[2].Substring(7)) -replace "`r", ''
    $helperSetup = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($installGuest + "`n"))
    & $wsl -d $Distribution -u root --exec /bin/sh -c "printf %s $helperSetup | base64 -d | /bin/sh"
    if ($LASTEXITCODE -ne 0) { throw 'Could not install the WSL edge helper' }

    if ($WithLocalCA) {
        Install-LocalTls
    }
    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    $launcher = Join-Path $installDir 'stack.exe'
    $launcherHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $launcherFile).Hash
    $edgeHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $edgeFile).Hash
    $edgeLauncher = Join-Path $installDir ('edge-' + $edgeHash.Substring(0, 16).ToLowerInvariant() + '.exe')
    if (!(Test-Path -LiteralPath $edgeLauncher) -or
        (Get-FileHash -Algorithm SHA256 -LiteralPath $edgeLauncher).Hash -ne $edgeHash) {
        Copy-Item -LiteralPath $edgeFile -Destination $edgeLauncher -Force
    }
    $previousEdge = Get-ScheduledTask -TaskName 'Microstacks Local Edge' -ErrorAction SilentlyContinue
    if ($previousEdge) {
        Stop-ScheduledTask -TaskName 'Microstacks Local Edge'
        for ($i = 0; $i -lt 15; $i++) {
            if ((Get-ScheduledTask -TaskName 'Microstacks Local Edge').State -ne 'Running') { break }
            Start-Sleep -Seconds 1
        }
    }
    if (!(Test-Path -LiteralPath $launcher) -or (Get-FileHash -Algorithm SHA256 -LiteralPath $launcher).Hash -ne $launcherHash) {
        Copy-Item -LiteralPath $launcherFile -Destination $launcher -Force
    }
    [IO.File]::WriteAllText((Join-Path $installDir 'distro.txt'), $Distribution + "`n")
    & $launcher info
    if ($LASTEXITCODE -ne 0) { throw "stack.exe could not reach Microstacks in $Distribution" }
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $entries = @($userPath -split ';' | Where-Object { $_ -and $_ -ne $installDir })
    [Environment]::SetEnvironmentVariable('Path', ((@($installDir) + $entries) -join ';'), 'User')
    if (($env:Path -split ';')[0] -ne $installDir) { $env:Path = "$installDir;$env:Path" }
    Install-LocalEdge $edgeLauncher
    if ($previousEdge) { Update-ExistingWindowsRouters }
    Write-Host 'Microstacks is ready. Open a new Command Prompt and run stack.exe info.'
} finally {
    Remove-Item -LiteralPath $work -Recurse -Force
}
