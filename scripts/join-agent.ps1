<#
.SYNOPSIS
    Join a Windows host to an NRE (Nginx Reverse Emby) control plane as a Go Agent.

.DESCRIPTION
    Downloads nre-agent-windows-{amd64|arm64}.exe and its manifest, verifies SHA-256 and size,
    registers the agent (supports both one-time PKI enrollment tokens and fixed register tokens),
    persists configuration with restricted Windows ACLs, and installs a background Windows
    Scheduled Task (or NSSM Windows Service when available).

.EXAMPLE
    & ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -RegisterToken 'TOKEN' -InstallService

.EXAMPLE
    .\join-agent.ps1 -MasterUrl 'http://192.168.1.10:8080' -RegisterToken 'TOKEN' -FixedRegisterToken -InstallService

.EXAMPLE
    .\join-agent.ps1 -Uninstall
#>
[CmdletBinding()]
param(
    [string]$RegisterToken = $env:NRE_REGISTER_TOKEN,
    [string]$MasterUrl = $env:NRE_MASTER_URL,
    [string]$ControlUrl = $env:NRE_AGENT_CONTROL_URL,
    [string]$ControlCaSha256 = $env:NRE_AGENT_CONTROL_CA_SHA256,
    [string]$ControlTransportMode = $env:NRE_CONTROL_TRANSPORT_MODE,
    [string]$AssetBaseUrl = $env:NRE_ASSET_BASE_URL,
    [string]$AgentName = $env:NRE_AGENT_NAME,
    [string]$AgentToken = $env:NRE_AGENT_TOKEN,
    [string]$AgentUrl = $env:NRE_AGENT_URL,
    [string]$DataDir = $env:NRE_DATA_DIR,
    [string]$Version = '',
    [string]$Tags = '',
    [string]$BinaryUrl = '',
    [string]$ManifestUrl = '',
    [switch]$FixedRegisterToken,
    [switch]$ForcePkiReenroll,
    [switch]$InstallService,
    [switch]$InstallTask,
    [switch]$Uninstall,
    [switch]$Help
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

# Ensure TLS 1.2 is enabled on older Windows PowerShell 5.1 runtimes.
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
} catch {
}

$DefaultMasterUrl = '__DEFAULT_MASTER_URL__'
$DefaultAssetBaseUrl = '__DEFAULT_ASSET_BASE_URL__'
if ($DefaultMasterUrl -like '__DEFAULT_*__') { $DefaultMasterUrl = '' }
if ($DefaultAssetBaseUrl -like '__DEFAULT_*__') { $DefaultAssetBaseUrl = '' }

$ServiceName = 'nre-agent'
$ScheduledTaskName = 'NRE-Agent'

function Show-Usage {
    $exampleMaster = if ($DefaultMasterUrl) { $DefaultMasterUrl } else { 'https://panel.example.com' }
    Write-Output @"
Usage:
  join-agent.ps1 -RegisterToken TOKEN [options]
  join-agent.ps1 -Uninstall [-DataDir DIR]

Required for join:
  -RegisterToken TOKEN         Master registration token (or one-time PKI enrollment token)

Optional:
  -MasterUrl URL               Master control-plane URL, including any proxy prefix
  -ControlUrl URL              Dedicated Agent HTTPS origin
  -ControlCaSha256 HEX         Trusted enrollment CA fingerprint (SHA-256 hex)
  -ControlTransportMode MODE   Agent transport policy (compat or strict)
  -AssetBaseUrl URL            Control-plane asset base URL
  -AgentName NAME              Agent display name (default: current hostname)
  -AgentToken TOKEN            Agent heartbeat token (default: auto-generated)
  -AgentUrl URL                Optional public URL for display / direct access
  -DataDir DIR                 Install directory (default: %ProgramData%\nre-agent or %LOCALAPPDATA%\nre-agent)
  -Version VERSION             Agent version sent during registration (default: 1)
  -Tags TAGS                   Comma-separated tags, e.g. edge,windows
  -BinaryUrl URL               Download URL override for nre-agent.exe
  -ManifestUrl URL             Manifest URL override (requires -BinaryUrl)
  -FixedRegisterToken          Use reusable master token with legacy registration (no Relay mTLS)
  -ForcePkiReenroll            Re-enroll tunnel certificate
  -InstallService              Install and start background service / startup scheduled task
  -InstallTask                 Install and start native Windows Scheduled Task
  -Uninstall                   Stop and remove local NRE Agent runtime
  -Help                        Show this help message

Examples:
  & ([scriptblock]::Create((irm '$exampleMaster/join-agent.ps1'))) -RegisterToken 'TOKEN' -InstallService
  .\join-agent.ps1 -MasterUrl '$exampleMaster' -RegisterToken 'TOKEN' -FixedRegisterToken -InstallService
  .\join-agent.ps1 -Uninstall
"@
}

if ($Help) {
    Show-Usage
    return
}

function Test-IsAdministrator {
    try {
        $identity = [System.Security.Principal.WindowsIdentity]::GetCurrent()
        $principal = New-Object System.Security.Principal.WindowsPrincipal($identity)
        return $principal.IsInRole([System.Security.Principal.WindowsBuiltInRole]::Administrator)
    } catch {
        return $false
    }
}

function Get-DefaultDataDir {
    param([bool]$PreferSystemScope)
    if ($PreferSystemScope -and -not [string]::IsNullOrWhiteSpace($env:ProgramData)) {
        return (Join-Path $env:ProgramData 'nre-agent')
    }
    if (-not [string]::IsNullOrWhiteSpace($env:LOCALAPPDATA)) {
        return (Join-Path $env:LOCALAPPDATA 'nre-agent')
    }
    if (-not [string]::IsNullOrWhiteSpace($env:ProgramData)) {
        return (Join-Path $env:ProgramData 'nre-agent')
    }
    return (Join-Path $HOME '.nre-agent')
}

function Trim-TrailingSlash {
    param([string]$Value)
    if ([string]::IsNullOrWhiteSpace($Value)) {
        return ''
    }
    return $Value.Trim().TrimEnd('/')
}

function Normalize-MasterUrl {
    param([string]$Value)
    $normalized = Trim-TrailingSlash $Value
    $normalized = $normalized -replace '/panel-api/public/join-agent\.(ps1|sh)$', ''
    $normalized = $normalized -replace '/api/public/join-agent\.(ps1|sh)$', ''
    $normalized = $normalized -replace '/join-agent\.ps1$', ''
    $normalized = $normalized -replace '/panel-api$', ''
    return (Trim-TrailingSlash $normalized)
}

function Test-ValidMasterUrl {
    param([string]$Value)
    return ($Value -match '^https?://[^\s/?#@]+(/[^\s?#]*)?$')
}

function Get-WindowsArch {
    $raw = ''
    try {
        $osArch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture
        if ($null -ne $osArch) {
            $raw = $osArch.ToString().ToLowerInvariant()
        }
    } catch {
    }
    if ([string]::IsNullOrWhiteSpace($raw)) {
        $envArch = if (-not [string]::IsNullOrWhiteSpace($env:PROCESSOR_ARCHITEW6432)) {
            $env:PROCESSOR_ARCHITEW6432
        } else {
            $env:PROCESSOR_ARCHITECTURE
        }
        if ($envArch) {
            $raw = $envArch.ToLowerInvariant()
        }
    }
    switch ($raw) {
        'x64' { return 'amd64' }
        'amd64' { return 'amd64' }
        'arm64' { return 'arm64' }
        default { throw "Unsupported Windows architecture: $raw (supported: amd64, arm64)" }
    }
}

function New-RandomHexToken {
    param([int]$ByteCount = 24)
    $bytes = New-Object byte[] $ByteCount
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try {
        $rng.GetBytes($bytes)
    } finally {
        $rng.Dispose()
    }
    return ([System.BitConverter]::ToString($bytes).Replace('-', '').ToLowerInvariant())
}

function Set-RestrictedAcl {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][ValidateSet('directory', 'file')][string]$Kind
    )
    try {
        $sid = [System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value
        $inheritance = if ($Kind -eq 'directory') { 'OICI' } else { '' }
        $sddl = "D:P(A;$inheritance;GA;;;$sid)(A;$inheritance;GA;;;SY)(A;$inheritance;GA;;;BA)"
        $sections = [System.Security.AccessControl.AccessControlSections]::Access
        if ($Kind -eq 'directory') {
            $acl = [System.IO.Directory]::GetAccessControl($Path, $sections)
            $acl.SetSecurityDescriptorSddlForm($sddl, $sections)
            [System.IO.Directory]::SetAccessControl($Path, $acl)
        } else {
            $acl = [System.IO.File]::GetAccessControl($Path, $sections)
            $acl.SetSecurityDescriptorSddlForm($sddl, $sections)
            [System.IO.File]::SetAccessControl($Path, $acl)
        }
    } catch {
        Write-Warning "Failed to tighten ACL on ${Path}: $($_.Exception.Message)"
    }
}

function Ensure-RealDirectory {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [switch]$Private
    )
    if (Test-Path -LiteralPath $Path) {
        $item = Get-Item -LiteralPath $Path -Force
        if (($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint) -ne 0) {
            throw "Refusing to use symbolic link or junction directory: $Path"
        }
        if (-not $item.PSIsContainer) {
            throw "Expected directory path but found file: $Path"
        }
    } else {
        New-Item -ItemType Directory -Path $Path -Force | Out-Null
    }
    if ($Private) {
        Set-RestrictedAcl -Path $Path -Kind 'directory'
    }
}

function Read-AgentEnv {
    param([string]$EnvPath)
    $values = @{}
    if (-not (Test-Path -LiteralPath $EnvPath -PathType Leaf)) {
        return $values
    }
    foreach ($rawLine in [System.IO.File]::ReadAllLines($EnvPath)) {
        $line = $rawLine.Trim()
        if ([string]::IsNullOrWhiteSpace($line) -or $line.StartsWith('#')) {
            continue
        }
        $idx = $line.IndexOf('=')
        if ($idx -le 0) {
            continue
        }
        $key = $line.Substring(0, $idx).Trim()
        $val = $line.Substring($idx + 1).Trim()
        if ($val.Length -ge 2 -and $val.StartsWith("'") -and $val.EndsWith("'")) {
            $val = $val.Substring(1, $val.Length - 2).Replace("'\''", "'")
        } elseif ($val.Length -ge 2 -and $val.StartsWith('"') -and $val.EndsWith('"')) {
            $val = $val.Substring(1, $val.Length - 2)
        }
        $values[$key] = $val
    }
    return $values
}

function Write-Utf8NoBomFile {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][string]$Content,
        [switch]$Private
    )
    $tmpPath = "$Path.tmp.$PID"
    $encoding = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllText($tmpPath, $Content, $encoding)
    if ($Private) {
        Set-RestrictedAcl -Path $tmpPath -Kind 'file'
    }
    Move-Item -LiteralPath $tmpPath -Destination $Path -Force
    if ($Private) {
        Set-RestrictedAcl -Path $Path -Kind 'file'
    }
}

function Write-AgentEnv {
    param(
        [Parameter(Mandatory = $true)][string]$EnvPath,
        [Parameter(Mandatory = $true)][hashtable]$EnvMap
    )
    $orderedKeys = @(
        'NRE_MASTER_URL',
        'NRE_AGENT_ID',
        'NRE_AGENT_NAME',
        'NRE_AGENT_TOKEN',
        'NRE_AGENT_URL',
        'NRE_AGENT_VERSION',
        'NRE_AGENT_TAGS',
        'NRE_AGENT_CAPABILITIES',
        'NRE_DATA_DIR',
        'NRE_PKI_DOMAIN_ID',
        'NRE_AGENT_CONTROL_URL',
        'NRE_AGENT_CONTROL_CA_SHA256',
        'NRE_CONTROL_TRANSPORT_MODE'
    )
    $lines = New-Object System.Collections.Generic.List[string]
    foreach ($key in $orderedKeys) {
        if ($EnvMap.ContainsKey($key) -and $null -ne $EnvMap[$key]) {
            $val = [string]$EnvMap[$key]
            if ($key -in @('NRE_AGENT_CONTROL_URL', 'NRE_AGENT_CONTROL_CA_SHA256', 'NRE_CONTROL_TRANSPORT_MODE') -and [string]::IsNullOrWhiteSpace($val)) {
                continue
            }
            $lines.Add("$key=$val")
        }
    }
    Write-Utf8NoBomFile -Path $EnvPath -Content (($lines -join "`r`n") + "`r`n") -Private
}

function Get-CompanionManifestUrl {
    param([string]$Url)
    $fragment = ''
    $query = ''
    $base = $Url
    $hashIndex = $base.IndexOf('#')
    if ($hashIndex -ge 0) {
        $fragment = $base.Substring($hashIndex)
        $base = $base.Substring(0, $hashIndex)
    }
    $queryIndex = $base.IndexOf('?')
    if ($queryIndex -ge 0) {
        $query = $base.Substring($queryIndex)
        $base = $base.Substring(0, $queryIndex)
    }
    return "$base.manifest.json$query$fragment"
}

function Test-UsesAuthenticatedControl {
    param(
        [string]$CtrlUrl,
        [string]$CtrlCaSha256,
        [string]$CtrlMode,
        [string]$Dir
    )
    if (-not [string]::IsNullOrWhiteSpace($CtrlUrl) -or -not [string]::IsNullOrWhiteSpace($CtrlCaSha256)) {
        return $true
    }
    if ($CtrlMode -eq 'strict') {
        return $true
    }
    if (-not [string]::IsNullOrWhiteSpace($Dir)) {
        if ((Test-Path -LiteralPath (Join-Path $Dir '.agent-control-migration.json')) -or
            (Test-Path -LiteralPath (Join-Path $Dir '.strict-control-transport'))) {
            return $true
        }
    }
    return $false
}

function Invoke-AssetDownload {
    param(
        [Parameter(Mandatory = $true)][string]$Url,
        [Parameter(Mandatory = $true)][string]$Destination,
        [bool]$RequireHttps
    )
    if ($RequireHttps -and -not $Url.StartsWith('https://', [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "Refusing to download Agent asset over non-HTTPS URL during authenticated enrollment: $Url"
    }
    $params = @{
        Uri             = $Url
        OutFile         = $Destination
        UseBasicParsing = $true
        TimeoutSec      = 600
    }
    Invoke-WebRequest @params | Out-Null
}

function Verify-BinaryManifest {
    param(
        [Parameter(Mandatory = $true)][string]$BinaryPath,
        [Parameter(Mandatory = $true)][string]$ManifestPath,
        [Parameter(Mandatory = $true)][string]$ExpectedFilename,
        [Parameter(Mandatory = $true)][string]$ExpectedPlatform
    )
    if (-not (Test-Path -LiteralPath $ManifestPath -PathType Leaf)) {
        throw "Package manifest missing: $ManifestPath"
    }
    $manifest = Get-Content -LiteralPath $ManifestPath -Raw | ConvertFrom-Json
    if ([int]$manifest.schema_version -ne 1) {
        throw "Unsupported package manifest schema: $($manifest.schema_version)"
    }
    if ([string]$manifest.filename -ne $ExpectedFilename) {
        throw "Package manifest filename mismatch: got '$($manifest.filename)', expected '$ExpectedFilename'"
    }
    if ([string]$manifest.platform -ne $ExpectedPlatform) {
        throw "Package manifest platform mismatch: got '$($manifest.platform)', expected '$ExpectedPlatform'"
    }
    $expectedSize = [int64]$manifest.size
    if ($expectedSize -le 0) {
        throw "Package manifest size must be positive"
    }
    $expectedSha = ([string]$manifest.sha256).Trim().ToLowerInvariant()
    if ($expectedSha -notmatch '^[0-9a-f]{64}$') {
        throw "Package manifest SHA-256 is invalid"
    }

    $actualSize = (Get-Item -LiteralPath $BinaryPath).Length
    if ($actualSize -ne $expectedSize) {
        throw "Package size mismatch: got $actualSize bytes, expected $expectedSize bytes"
    }
    $actualSha = (Get-FileHash -LiteralPath $BinaryPath -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actualSha -ne $expectedSha) {
        throw "Package SHA-256 mismatch: got $actualSha, expected $expectedSha"
    }
}

function Copy-OrDownloadBinary {
    param(
        [Parameter(Mandatory = $true)][string]$AssetName,
        [Parameter(Mandatory = $true)][string]$ExpectedPlatform,
        [Parameter(Mandatory = $true)][string]$DestPath,
        [string]$LocalScriptDir,
        [string]$CustomBinaryUrl,
        [string]$CustomManifestUrl,
        [string]$AssetsRootUrl,
        [string]$NormalizedMasterUrl,
        [bool]$AuthenticatedControl
    )
    $localPath = ''
    if (-not [string]::IsNullOrWhiteSpace($LocalScriptDir)) {
        $candidate1 = Join-Path $LocalScriptDir "..\panel\public\agent-assets\$AssetName"
        $candidate2 = Join-Path $LocalScriptDir $AssetName
        if (Test-Path -LiteralPath $candidate1 -PathType Leaf) {
            $localPath = $candidate1
        } elseif (Test-Path -LiteralPath $candidate2 -PathType Leaf) {
            $localPath = $candidate2
        }
    }

    $destManifestPath = "$DestPath.manifest.json"
    $useLocalBootstrap = $AuthenticatedControl -and $NormalizedMasterUrl.StartsWith('http://', [System.StringComparison]::OrdinalIgnoreCase)

    if (-not [string]::IsNullOrWhiteSpace($localPath)) {
        $localManifest = "$localPath.manifest.json"
        if (-not (Test-Path -LiteralPath $localManifest -PathType Leaf)) {
            throw "Package manifest missing: $localManifest"
        }
        Write-Host "[JOIN] Using local Agent binary: $localPath"
        Copy-Item -LiteralPath $localPath -Destination $DestPath -Force
        Copy-Item -LiteralPath $localManifest -Destination $destManifestPath -Force
    } elseif (-not [string]::IsNullOrWhiteSpace($CustomBinaryUrl)) {
        $dlManifestUrl = if (-not [string]::IsNullOrWhiteSpace($CustomManifestUrl)) {
            $CustomManifestUrl
        } else {
            Get-CompanionManifestUrl $CustomBinaryUrl
        }
        Write-Host "[JOIN] Downloading $AssetName from $CustomBinaryUrl ..."
        Invoke-AssetDownload -Url $CustomBinaryUrl -Destination $DestPath -RequireHttps:$AuthenticatedControl
        Invoke-AssetDownload -Url $dlManifestUrl -Destination $destManifestPath -RequireHttps:$AuthenticatedControl
    } elseif ($useLocalBootstrap -and -not $AssetsRootUrl.StartsWith('https://', [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "Place the trusted Agent binary ($AssetName) and manifest ($AssetName.manifest.json) beside join-agent.ps1 for HTTP panel enrollment"
    } else {
        if ([string]::IsNullOrWhiteSpace($AssetsRootUrl)) {
            throw "Missing nre-agent binary source. Re-run with -AssetBaseUrl URL or -BinaryUrl URL."
        }
        Write-Host "[JOIN] Downloading $AssetName from $AssetsRootUrl ..."
        Invoke-AssetDownload -Url "$AssetsRootUrl/$AssetName" -Destination $DestPath -RequireHttps:$AuthenticatedControl
        Invoke-AssetDownload -Url "$AssetsRootUrl/$AssetName.manifest.json" -Destination $destManifestPath -RequireHttps:$AuthenticatedControl
    }

    try {
        Verify-BinaryManifest -BinaryPath $DestPath -ManifestPath $destManifestPath -ExpectedFilename $AssetName -ExpectedPlatform $ExpectedPlatform
        Write-Host "[JOIN] Verified SHA-256 manifest for $AssetName"
    } catch {
        Remove-Item -LiteralPath $DestPath -Force -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath $destManifestPath -Force -ErrorAction SilentlyContinue
        throw
    }
}

function Invoke-NativeAgentProcess {
    param(
        [Parameter(Mandatory = $true)][string]$FilePath,
        [Parameter(Mandatory = $true)][string[]]$Arguments,
        [Parameter(Mandatory = $true)][hashtable]$Environment,
        [string]$StdinText = ''
    )
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $FilePath
    $psi.Arguments = ($Arguments -join ' ')
    $psi.UseShellExecute = $false
    $psi.RedirectStandardInput = $true
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.CreateNoWindow = $true
    $psi.StandardOutputEncoding = New-Object System.Text.UTF8Encoding($false)
    $psi.StandardErrorEncoding = New-Object System.Text.UTF8Encoding($false)

    foreach ($entry in $Environment.GetEnumerator()) {
        if ($null -ne $entry.Value -and $entry.Value -ne '') {
            $psi.EnvironmentVariables[[string]$entry.Key] = [string]$entry.Value
        } else {
            if ($psi.EnvironmentVariables.ContainsKey([string]$entry.Key)) {
                $psi.EnvironmentVariables.Remove([string]$entry.Key)
            }
        }
    }

    $process = New-Object System.Diagnostics.Process
    $process.StartInfo = $psi
    [void]$process.Start()

    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    $stdinWriter = New-Object System.IO.StreamWriter($process.StandardInput.BaseStream, $utf8NoBom)
    if ($StdinText) {
        $stdinWriter.Write($StdinText)
    }
    $stdinWriter.Flush()
    $stdinWriter.Close()

    $stdoutTask = $process.StandardOutput.ReadToEndAsync()
    $stderrTask = $process.StandardError.ReadToEndAsync()
    $process.WaitForExit()
    $stdout = $stdoutTask.GetAwaiter().GetResult()
    $stderr = $stderrTask.GetAwaiter().GetResult()

    return [pscustomobject]@{
        ExitCode = $process.ExitCode
        Stdout   = $stdout
        Stderr   = $stderr
    }
}

function Stop-ExistingWindowsAgent {
    param([string]$TargetBinPath)
    if (Get-Command Get-ScheduledTask -ErrorAction SilentlyContinue) {
        $task = Get-ScheduledTask -TaskName $ScheduledTaskName -ErrorAction SilentlyContinue
        if ($null -ne $task) {
            try {
                Stop-ScheduledTask -TaskName $ScheduledTaskName -ErrorAction SilentlyContinue
            } catch {
            }
        }
    }
    $svc = Get-Service -Name $ServiceName -ErrorAction SilentlyContinue
    if ($null -ne $svc -and $svc.Status -ne 'Stopped') {
        try {
            Stop-Service -Name $ServiceName -Force -ErrorAction SilentlyContinue
        } catch {
        }
    }
    if (-not [string]::IsNullOrWhiteSpace($TargetBinPath)) {
        $normalizedTarget = [System.IO.Path]::GetFullPath($TargetBinPath)
        Get-Process -Name 'nre-agent' -ErrorAction SilentlyContinue | ForEach-Object {
            try {
                if ($_.Path -and ([System.IO.Path]::GetFullPath($_.Path) -ieq $normalizedTarget)) {
                    Stop-Process -Id $_.Id -Force -ErrorAction SilentlyContinue
                }
            } catch {
            }
        }
        Start-Sleep -Milliseconds 400
    }
}

function Write-AgentLauncher {
    param(
        [Parameter(Mandatory = $true)][string]$LauncherPath,
        [Parameter(Mandatory = $true)][string]$EnvPath,
        [Parameter(Mandatory = $true)][string]$BinPath,
        [Parameter(Mandatory = $true)][string]$WorkingDir
    )
    $escapedEnv = $EnvPath.Replace("'", "''")
    $escapedBin = $BinPath.Replace("'", "''")
    $escapedDir = $WorkingDir.Replace("'", "''")
    $launcherContent = @"
`$ErrorActionPreference = 'Stop'
`$envFile = '$escapedEnv'
`$binPath = '$escapedBin'
`$dataDir = '$escapedDir'

if (Test-Path -LiteralPath `$envFile -PathType Leaf) {
    foreach (`$rawLine in [System.IO.File]::ReadAllLines(`$envFile)) {
        `$line = `$rawLine.Trim()
        if ([string]::IsNullOrWhiteSpace(`$line) -or `$line.StartsWith('#')) { continue }
        `$idx = `$line.IndexOf('=')
        if (`$idx -le 0) { continue }
        `$key = `$line.Substring(0, `$idx).Trim()
        `$val = `$line.Substring(`$idx + 1).Trim()
        if (`$val.Length -ge 2 -and `$val.StartsWith("'") -and `$val.EndsWith("'")) {
            `$val = `$val.Substring(1, `$val.Length - 2).Replace("'\''", "'")
        } elseif (`$val.Length -ge 2 -and `$val.StartsWith('"') -and `$val.EndsWith('"')) {
            `$val = `$val.Substring(1, `$val.Length - 2)
        }
        [System.Environment]::SetEnvironmentVariable(`$key, `$val, 'Process')
    }
}

Set-Location -LiteralPath `$dataDir
& `$binPath
exit `$LASTEXITCODE
"@
    Write-Utf8NoBomFile -Path $LauncherPath -Content ($launcherContent + "`r`n")
}

function Install-ScheduledTaskRuntime {
    param(
        [Parameter(Mandatory = $true)][string]$LauncherPath,
        [Parameter(Mandatory = $true)][string]$WorkingDir,
        [bool]$IsAdmin
    )
    $psExe = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
    if (-not (Test-Path -LiteralPath $psExe -PathType Leaf)) {
        $psExe = 'powershell.exe'
    }
    $taskArgs = "-NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$LauncherPath`""

    if (Get-Command Register-ScheduledTask -ErrorAction SilentlyContinue) {
        $action = New-ScheduledTaskAction -Execute $psExe -Argument $taskArgs -WorkingDirectory $WorkingDir
        if ($IsAdmin) {
            $trigger = New-ScheduledTaskTrigger -AtStartup
            $principal = New-ScheduledTaskPrincipal -UserId 'NT AUTHORITY\SYSTEM' -LogonType ServiceAccount -RunLevel Highest
        } else {
            $trigger = New-ScheduledTaskTrigger -AtLogOn
            $currentUser = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
            $principal = New-ScheduledTaskPrincipal -UserId $currentUser -LogonType Interactive -RunLevel Limited
        }
        $settings = New-ScheduledTaskSettingsSet `
            -AllowStartIfOnBatteries `
            -DontStopIfGoingOnBatteries `
            -ExecutionTimeLimit ([TimeSpan]::Zero) `
            -MultipleInstances IgnoreNew `
            -RestartCount 999 `
            -RestartInterval (New-TimeSpan -Minutes 1)

        Register-ScheduledTask -TaskName $ScheduledTaskName -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Description 'NRE Go Agent' -Force | Out-Null
        Start-ScheduledTask -TaskName $ScheduledTaskName
        Write-Host "[JOIN] Installed and started Windows Scheduled Task: $ScheduledTaskName"
        return
    }

    $scheduleFlag = if ($IsAdmin) { 'ONSTART' } else { 'ONLOGON' }
    $runCommand = "`"$psExe`" $taskArgs"
    $schtasksArgs = @('/Create', '/F', '/TN', $ScheduledTaskName, '/SC', $scheduleFlag, '/TR', $runCommand)
    if ($IsAdmin) {
        $schtasksArgs += @('/RU', 'SYSTEM', '/RL', 'HIGHEST')
    }
    & schtasks.exe @schtasksArgs | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to create Scheduled Task '$ScheduledTaskName' via schtasks.exe (exit code $LASTEXITCODE)"
    }
    & schtasks.exe /Run /TN $ScheduledTaskName | Out-Null
    Write-Host "[JOIN] Installed and started Windows Scheduled Task: $ScheduledTaskName"
}

function Install-NssmServiceRuntime {
    param(
        [Parameter(Mandatory = $true)][string]$NssmPath,
        [Parameter(Mandatory = $true)][string]$LauncherPath,
        [Parameter(Mandatory = $true)][string]$WorkingDir
    )
    $psExe = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
    if (-not (Test-Path -LiteralPath $psExe -PathType Leaf)) {
        $psExe = 'powershell.exe'
    }
    $serviceArgs = "-NoProfile -NonInteractive -ExecutionPolicy Bypass -File `"$LauncherPath`""
    $existingSvc = Get-Service -Name $ServiceName -ErrorAction SilentlyContinue
    if ($null -eq $existingSvc) {
        & $NssmPath install $ServiceName $psExe $serviceArgs | Out-Null
        if ($LASTEXITCODE -ne 0) {
            throw "nssm install failed with exit code $LASTEXITCODE"
        }
    } else {
        & $NssmPath set $ServiceName Application $psExe | Out-Null
        & $NssmPath set $ServiceName AppParameters $serviceArgs | Out-Null
    }
    & $NssmPath set $ServiceName AppDirectory $WorkingDir | Out-Null
    & $NssmPath set $ServiceName DisplayName 'NRE Go Agent' | Out-Null
    & $NssmPath set $ServiceName Start SERVICE_AUTO_START | Out-Null
    & $NssmPath set $ServiceName AppStdout (Join-Path $WorkingDir 'agent.stdout.log') | Out-Null
    & $NssmPath set $ServiceName AppStderr (Join-Path $WorkingDir 'agent.stderr.log') | Out-Null
    & $NssmPath start $ServiceName | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "nssm start failed with exit code $LASTEXITCODE"
    }
    Write-Host "[JOIN] Installed and started Windows Service via NSSM: $ServiceName"
}

function Invoke-UninstallAgent {
    param([string]$TargetDataDir)
    $resolvedDir = if (-not [string]::IsNullOrWhiteSpace($TargetDataDir)) {
        [System.IO.Path]::GetFullPath($TargetDataDir)
    } else {
        $sysDir = Get-DefaultDataDir -PreferSystemScope:$true
        $usrDir = Get-DefaultDataDir -PreferSystemScope:$false
        if (Test-Path -LiteralPath $sysDir) { $sysDir } else { $usrDir }
    }
    $binPath = Join-Path (Join-Path $resolvedDir 'bin') 'nre-agent.exe'
    Stop-ExistingWindowsAgent -TargetBinPath $binPath

    if (Get-Command Unregister-ScheduledTask -ErrorAction SilentlyContinue) {
        if (Get-ScheduledTask -TaskName $ScheduledTaskName -ErrorAction SilentlyContinue) {
            Unregister-ScheduledTask -TaskName $ScheduledTaskName -Confirm:$false -ErrorAction SilentlyContinue
        }
    } else {
        & schtasks.exe /Delete /TN $ScheduledTaskName /F 2>$null | Out-Null
    }

    if (Get-Service -Name $ServiceName -ErrorAction SilentlyContinue) {
        $nssmCmd = Get-Command nssm.exe -ErrorAction SilentlyContinue
        if ($null -ne $nssmCmd) {
            & $nssmCmd.Source remove $ServiceName confirm 2>$null | Out-Null
        } else {
            & sc.exe delete $ServiceName 2>$null | Out-Null
        }
    }

    if (Test-Path -LiteralPath $resolvedDir) {
        Remove-Item -LiteralPath $resolvedDir -Recurse -Force
    }
    Write-Host "[UNINSTALL] Local Windows agent runtime removed ($resolvedDir). Delete the agent record from the control panel if it is no longer needed."
}

if ($Uninstall) {
    Invoke-UninstallAgent -TargetDataDir $DataDir
    return
}

if (-not [string]::IsNullOrWhiteSpace($ManifestUrl) -and [string]::IsNullOrWhiteSpace($BinaryUrl)) {
    throw "-ManifestUrl requires -BinaryUrl"
}

if ($ControlTransportMode -and $ControlTransportMode -notin @('compat', 'strict')) {
    throw "Invalid -ControlTransportMode: $ControlTransportMode (expected compat or strict)"
}

$isAdmin = Test-IsAdministrator
$arch = Get-WindowsArch
$platform = "windows-$arch"
$assetName = "nre-agent-$platform.exe"

if ([string]::IsNullOrWhiteSpace($DataDir)) {
    $DataDir = Get-DefaultDataDir -PreferSystemScope:($isAdmin -or $InstallService)
}
$DataDir = [System.IO.Path]::GetFullPath($DataDir)

$BinDir = Join-Path $DataDir 'bin'
$EnvFile = Join-Path $DataDir 'agent.env'
$BinPath = Join-Path $BinDir 'nre-agent.exe'
$BinTmpPath = Join-Path $BinDir "nre-agent.tmp.$PID.exe"
$LauncherPath = Join-Path $BinDir 'run-agent.ps1'

$existingEnv = Read-AgentEnv -EnvPath $EnvFile
if ([string]::IsNullOrWhiteSpace($MasterUrl) -and $existingEnv.ContainsKey('NRE_MASTER_URL')) {
    $MasterUrl = $existingEnv['NRE_MASTER_URL']
}
if ([string]::IsNullOrWhiteSpace($MasterUrl)) {
    $MasterUrl = $DefaultMasterUrl
    if ([string]::IsNullOrWhiteSpace($AssetBaseUrl)) {
        $AssetBaseUrl = $DefaultAssetBaseUrl
    }
}
if ([string]::IsNullOrWhiteSpace($AgentName) -and $existingEnv.ContainsKey('NRE_AGENT_NAME')) {
    $AgentName = $existingEnv['NRE_AGENT_NAME']
}
if ([string]::IsNullOrWhiteSpace($AgentName)) {
    $AgentName = $env:COMPUTERNAME
    if ([string]::IsNullOrWhiteSpace($AgentName)) {
        $AgentName = [System.Net.Dns]::GetHostName()
    }
}
$agentId = if ($existingEnv.ContainsKey('NRE_AGENT_ID')) { $existingEnv['NRE_AGENT_ID'] } else { '' }
$pkiDomainId = if ($existingEnv.ContainsKey('NRE_PKI_DOMAIN_ID')) { $existingEnv['NRE_PKI_DOMAIN_ID'] } else { '' }
if ($existingEnv.ContainsKey('NRE_AGENT_TOKEN') -and -not [string]::IsNullOrWhiteSpace($existingEnv['NRE_AGENT_TOKEN'])) {
    $AgentToken = $existingEnv['NRE_AGENT_TOKEN']
}
if ([string]::IsNullOrWhiteSpace($AgentUrl) -and $existingEnv.ContainsKey('NRE_AGENT_URL')) {
    $AgentUrl = $existingEnv['NRE_AGENT_URL']
}
if ([string]::IsNullOrWhiteSpace($Version)) {
    $Version = if ($existingEnv.ContainsKey('NRE_AGENT_VERSION') -and $existingEnv['NRE_AGENT_VERSION']) { $existingEnv['NRE_AGENT_VERSION'] } else { '1' }
}
if ([string]::IsNullOrWhiteSpace($Tags) -and $existingEnv.ContainsKey('NRE_AGENT_TAGS')) {
    $Tags = $existingEnv['NRE_AGENT_TAGS']
}
$agentCapabilities = if ($existingEnv.ContainsKey('NRE_AGENT_CAPABILITIES') -and $existingEnv['NRE_AGENT_CAPABILITIES']) {
    $existingEnv['NRE_AGENT_CAPABILITIES']
} else {
    'http_rules,l4,cert_install'
}
if ([string]::IsNullOrWhiteSpace($ControlUrl) -and $existingEnv.ContainsKey('NRE_AGENT_CONTROL_URL')) {
    $ControlUrl = $existingEnv['NRE_AGENT_CONTROL_URL']
}
if ([string]::IsNullOrWhiteSpace($ControlCaSha256) -and $existingEnv.ContainsKey('NRE_AGENT_CONTROL_CA_SHA256')) {
    $ControlCaSha256 = $existingEnv['NRE_AGENT_CONTROL_CA_SHA256']
}
if ([string]::IsNullOrWhiteSpace($ControlTransportMode) -and $existingEnv.ContainsKey('NRE_CONTROL_TRANSPORT_MODE')) {
    $ControlTransportMode = $existingEnv['NRE_CONTROL_TRANSPORT_MODE']
}

if ([string]::IsNullOrWhiteSpace($RegisterToken)) {
    throw "Missing -RegisterToken"
}
if ([string]::IsNullOrWhiteSpace($MasterUrl)) {
    throw "Missing -MasterUrl and no embedded control-plane URL is available"
}
$MasterUrl = Normalize-MasterUrl $MasterUrl
if (-not (Test-ValidMasterUrl $MasterUrl)) {
    throw "Invalid -MasterUrl: $MasterUrl (expected http://host:port or https://host with optional proxy path)"
}
$AssetBaseUrl = Trim-TrailingSlash $AssetBaseUrl
if ([string]::IsNullOrWhiteSpace($AssetBaseUrl)) {
    $AssetBaseUrl = "$MasterUrl/panel-api/public/agent-assets"
}
$AgentUrl = Trim-TrailingSlash $AgentUrl

if ([string]::IsNullOrWhiteSpace($AgentToken)) {
    $AgentToken = New-RandomHexToken -ByteCount 24
}

$authenticatedControl = Test-UsesAuthenticatedControl -CtrlUrl $ControlUrl -CtrlCaSha256 $ControlCaSha256 -CtrlMode $ControlTransportMode -Dir $DataDir
if ($authenticatedControl -and $FixedRegisterToken) {
    throw "Trusted Agent enrollment requires a one-time enrollment token (do not combine with -FixedRegisterToken)"
}
if ($FixedRegisterToken -and $ForcePkiReenroll) {
    throw "-FixedRegisterToken cannot be combined with -ForcePkiReenroll"
}

Ensure-RealDirectory -Path $DataDir
Ensure-RealDirectory -Path $BinDir

$scriptDir = if (-not [string]::IsNullOrWhiteSpace($PSScriptRoot)) { $PSScriptRoot } else { '' }
Remove-Item -LiteralPath $BinTmpPath -Force -ErrorAction SilentlyContinue
Remove-Item -LiteralPath "$BinTmpPath.manifest.json" -Force -ErrorAction SilentlyContinue

Write-Host "[JOIN] Preparing $assetName in $BinPath"
Copy-OrDownloadBinary `
    -AssetName $assetName `
    -ExpectedPlatform $platform `
    -DestPath $BinTmpPath `
    -LocalScriptDir $scriptDir `
    -CustomBinaryUrl $BinaryUrl `
    -CustomManifestUrl $ManifestUrl `
    -AssetsRootUrl $AssetBaseUrl `
    -NormalizedMasterUrl $MasterUrl `
    -AuthenticatedControl:$authenticatedControl

$tagList = @()
if (-not [string]::IsNullOrWhiteSpace($Tags)) {
    $tagList = @($Tags.Split(',') | ForEach-Object { $_.Trim() } | Where-Object { $_ -ne '' })
}
$capList = @($agentCapabilities.Split(',') | ForEach-Object { $_.Trim() } | Where-Object { $_ -ne '' })
if ($capList.Count -eq 0) {
    $capList = @('http_rules', 'l4', 'cert_install')
}

$payloadObj = [ordered]@{
    agent_id       = $agentId
    name           = $AgentName
    agent_url      = $AgentUrl
    agent_token    = $AgentToken
    version        = $Version
    platform       = $platform
    tags           = $tagList
    capabilities   = $capList
    mode           = 'pull'
    register_token = $RegisterToken
}
$payloadJson = $payloadObj | ConvertTo-Json -Depth 5 -Compress

if (-not [string]::IsNullOrWhiteSpace($ControlCaSha256)) {
    Ensure-RealDirectory -Path (Join-Path $DataDir 'pki') -Private
    Ensure-RealDirectory -Path (Join-Path $DataDir 'pki\identities') -Private
    Ensure-RealDirectory -Path (Join-Path $DataDir 'pki\identities\agent') -Private

    $targetDisplay = if ($ControlUrl) { $ControlUrl } else { $MasterUrl }
    Write-Host "[JOIN] Enrolling Go agent with pinned CA at $targetDisplay ..."
    $enrollArgs = @('enroll-control')
    if ($ForcePkiReenroll) {
        $enrollArgs += '--reenroll'
    }
    $enrollEnv = @{
        NRE_MASTER_URL               = $MasterUrl
        NRE_AGENT_CONTROL_URL        = $ControlUrl
        NRE_AGENT_CONTROL_CA_SHA256  = $ControlCaSha256
        NRE_CONTROL_TRANSPORT_MODE   = $ControlTransportMode
        NRE_DATA_DIR                 = $DataDir
        NRE_AGENT_ID                 = $agentId
        NRE_AGENT_TOKEN              = $AgentToken
    }
    $result = Invoke-NativeAgentProcess -FilePath $BinTmpPath -Arguments $enrollArgs -Environment $enrollEnv -StdinText $payloadJson
    if ($result.ExitCode -ne 0) {
        Remove-Item -LiteralPath $BinTmpPath -Force -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath "$BinTmpPath.manifest.json" -Force -ErrorAction SilentlyContinue
        throw "Agent PKI enrollment failed (exit code $($result.ExitCode)): $($result.Stderr.Trim())"
    }
    $reply = $result.Stdout | ConvertFrom-Json
    if (-not $reply.pki -or -not $reply.pki.agent_id -or -not $reply.pki.agent_token) {
        throw "Enrollment response is missing PKI agent identity metadata"
    }
    $agentId = [string]$reply.pki.agent_id
    $AgentToken = [string]$reply.pki.agent_token
    if ($reply.pki.security_snapshot -and $reply.pki.security_snapshot.pki_domain_id) {
        $pkiDomainId = [string]$reply.pki.security_snapshot.pki_domain_id
    }
    $certId = if ($reply.pki.tunnel_credential) { [string]$reply.pki.tunnel_credential.certificate_id } else { '' }
    Write-Host "[JOIN] Enrolled agent $agentId (certificate $certId)"
} else {
    $registerEndpoint = "$MasterUrl/panel-api/agents/register"
    Write-Host "[JOIN] Registering Go agent to: $registerEndpoint"
    $headers = @{
        'X-Register-Token' = $RegisterToken
        'X-Agent-Token'    = $AgentToken
    }
    $reply = Invoke-RestMethod -Method Post -Uri $registerEndpoint -Headers $headers -ContentType 'application/json; charset=utf-8' -Body $payloadJson
    if ($reply.agent -and $reply.agent.id) {
        $agentId = [string]$reply.agent.id
    } elseif ($reply.pki -and $reply.pki.agent_id) {
        $agentId = [string]$reply.pki.agent_id
    }
    if ([string]::IsNullOrWhiteSpace($agentId)) {
        throw "Registered agent id missing from register response"
    }
    Write-Host "[JOIN] Registered agent $agentId"
}

$envMap = @{
    NRE_MASTER_URL              = $MasterUrl
    NRE_AGENT_ID                = $agentId
    NRE_AGENT_NAME              = $AgentName
    NRE_AGENT_TOKEN             = $AgentToken
    NRE_AGENT_URL               = $AgentUrl
    NRE_AGENT_VERSION           = $Version
    NRE_AGENT_TAGS              = $Tags
    NRE_AGENT_CAPABILITIES      = $agentCapabilities
    NRE_DATA_DIR                = $DataDir
    NRE_PKI_DOMAIN_ID           = $pkiDomainId
    NRE_AGENT_CONTROL_URL       = $ControlUrl
    NRE_AGENT_CONTROL_CA_SHA256 = $ControlCaSha256
    NRE_CONTROL_TRANSPORT_MODE  = $ControlTransportMode
}
Write-AgentEnv -EnvPath $EnvFile -EnvMap $envMap
Write-AgentLauncher -LauncherPath $LauncherPath -EnvPath $EnvFile -BinPath $BinPath -WorkingDir $DataDir

Stop-ExistingWindowsAgent -TargetBinPath $BinPath
Move-Item -LiteralPath $BinTmpPath -Destination $BinPath -Force
Move-Item -LiteralPath "$BinTmpPath.manifest.json" -Destination "$BinPath.manifest.json" -Force

Write-Host "[JOIN] Agent binary: $BinPath"
Write-Host "[JOIN] Agent env:    $EnvFile"

if ($InstallTask) {
    Install-ScheduledTaskRuntime -LauncherPath $LauncherPath -WorkingDir $DataDir -IsAdmin:$isAdmin
} elseif ($InstallService) {
    $nssmCmd = Get-Command nssm.exe -ErrorAction SilentlyContinue
    if ($isAdmin -and $null -ne $nssmCmd) {
        Install-NssmServiceRuntime -NssmPath $nssmCmd.Source -LauncherPath $LauncherPath -WorkingDir $DataDir
    } else {
        Install-ScheduledTaskRuntime -LauncherPath $LauncherPath -WorkingDir $DataDir -IsAdmin:$isAdmin
    }
} else {
    Write-Host "[JOIN] Start command:"
    Write-Host "  powershell.exe -NoProfile -ExecutionPolicy Bypass -File `"$LauncherPath`""
}
