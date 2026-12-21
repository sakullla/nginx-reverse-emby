<#
.SYNOPSIS
    Install, upgrade, or uninstall the native Windows NRE (Nginx Reverse Emby) Control Plane without Docker.

.DESCRIPTION
    Downloads nre-control-plane-windows-{amd64|arm64}.exe (or .zip) and its manifest, verifies
    SHA-256 and size, applies restricted Windows NTFS ACLs to the data directory and panel.env,
    optionally configures audited Windows Defender Firewall rules (prefix NRE-Panel-*), registers
    a native Windows Service (no NSSM required) for Administrators or a Scheduled Task for
    standard users, and prints the local Web UI URL together with the first-run Setup Code.

.EXAMPLE
    .\deploy-panel.ps1 -InstallService -ConfigureFirewall

.EXAMPLE
    .\deploy-panel.ps1 -ListenAddr '0.0.0.0:18080' -SkipFirewall

.EXAMPLE
    .\deploy-panel.ps1 -Upgrade

.EXAMPLE
    .\deploy-panel.ps1 -Uninstall
#>
[CmdletBinding()]
param(
    [string]$ListenAddr = $env:NRE_CONTROL_PLANE_ADDR,
    [string]$DataDir = $env:NRE_CONTROL_PLANE_DATA_DIR,
    [string]$ServiceName = 'nre-panel',
    [string]$AssetBaseUrl = $env:NRE_PANEL_ASSET_BASE_URL,
    [string]$Version = '',
    [string]$BinaryUrl = '',
    [string]$ManifestUrl = '',
    [string]$LocalBinaryPath = '',
    [string]$PublicUrl = $env:NRE_PUBLIC_URL,
    [switch]$InstallService,
    [switch]$InstallTask,
    [switch]$ConfigureFirewall,
    [switch]$SkipFirewall,
    [switch]$NoStart,
    [switch]$Upgrade,
    [switch]$Repair,
    [switch]$Uninstall,
    [switch]$PurgeData,
    [switch]$Help
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

# Ensure TLS 1.2 is enabled on Windows PowerShell 5.1.
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
} catch {
}

$DefaultAssetBaseUrl = 'https://github.com/sakullla/nginx-reverse-emby/releases/latest/download'
$DefaultListenAddr = '0.0.0.0:8080'
$ServiceDisplayName = 'NRE Control Plane'
$ServiceDescription = 'NRE (Nginx Reverse Emby) Native Control Plane'
$ScheduledTaskName = 'NRE-Panel'
$FirewallRulePrefix = 'NRE-Panel-'
$script:UseSystemScopeAcl = $false

function Show-Usage {
    Write-Output @"
Usage:
  deploy-panel.ps1 [options]
  deploy-panel.ps1 -Upgrade [-DataDir DIR] [-Version TAG] [-AssetBaseUrl URL]
  deploy-panel.ps1 -Repair  [-DataDir DIR]
  deploy-panel.ps1 -Uninstall [-DataDir DIR] [-PurgeData]

Modes:
  -Upgrade                     Download/verify new nre-control-plane.exe and restart while preserving data
  -Repair                      Alias for -Upgrade (also repairs NTFS ACLs and service registration)
  -Uninstall                   Stop and remove service/task, NRE-Panel-* firewall rules, and runtime binaries
  -PurgeData                   With -Uninstall, also remove panel.db, bootstrap.json, and the entire DataDir

Options:
  -ListenAddr ADDR             HTTP listen address (default: 0.0.0.0:8080)
  -DataDir DIR                 Data directory (default: %ProgramData%\nre-panel for Admins, %LOCALAPPDATA%\nre-panel otherwise)
  -ServiceName NAME            Windows Service name (default: nre-panel)
  -Version TAG                 Release tag to download (e.g. v1.2.3)
  -AssetBaseUrl URL            Release asset base URL (default: GitHub Releases latest/download)
  -BinaryUrl URL               Direct HTTPS URL override for nre-control-plane-windows-{amd64|arm64}.exe
  -ManifestUrl URL             Direct HTTPS URL override for .manifest.json (requires -BinaryUrl)
  -LocalBinaryPath PATH        Offline local path to nre-control-plane .exe or .zip package
  -PublicUrl URL               Optional NRE_PUBLIC_URL saved in panel.env
  -InstallService              Register and start native Windows Service (Administrator; falls back to Scheduled Task otherwise)
  -InstallTask                 Register and start Windows Scheduled Task instead of Windows Service
  -ConfigureFirewall           Create inbound Windows Firewall rules (prefix NRE-Panel-*) for binary and listen port
  -SkipFirewall                Skip Windows Firewall configuration
  -NoStart                     Stage files and configuration without starting the service/task
  -Help                        Show this help message

Examples:
  .\deploy-panel.ps1 -InstallService -ConfigureFirewall
  .\deploy-panel.ps1 -ListenAddr '127.0.0.1:8080' -SkipFirewall
  .\deploy-panel.ps1 -Upgrade -Version v1.2.0
  .\deploy-panel.ps1 -Uninstall
"@
}

function Get-JsonPropertyValue {
    param(
        [object]$Object,
        [Parameter(Mandatory = $true)][string]$Name
    )
    if ($null -eq $Object) {
        return $null
    }
    $prop = $Object.PSObject.Properties[$Name]
    if ($null -eq $prop) {
        return $null
    }
    return $prop.Value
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

function Get-DefaultPanelDataDir {
    param([bool]$PreferSystemScope)
    if ($PreferSystemScope -and -not [string]::IsNullOrWhiteSpace($env:ProgramData)) {
        return (Join-Path $env:ProgramData 'nre-panel')
    }
    if (-not [string]::IsNullOrWhiteSpace($env:LOCALAPPDATA)) {
        return (Join-Path $env:LOCALAPPDATA 'nre-panel')
    }
    if (-not [string]::IsNullOrWhiteSpace($env:ProgramData)) {
        return (Join-Path $env:ProgramData 'nre-panel')
    }
    return (Join-Path $HOME '.nre-panel')
}

function Get-WindowsArch {
    $raw = $env:PROCESSOR_ARCHITEW6432
    if ([string]::IsNullOrWhiteSpace($raw)) {
        try {
            $raw = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
        } catch {
            $raw = $env:PROCESSOR_ARCHITECTURE
        }
    }
    switch ($raw) {
        'x64' { return 'amd64' }
        'amd64' { return 'amd64' }
        'arm64' { return 'arm64' }
        default { throw "Unsupported Windows architecture: $raw (supported: amd64, arm64)" }
    }
}

function Get-ListenPortFromAddr {
    param([string]$Address)
    $addr = if ([string]::IsNullOrWhiteSpace($Address)) { $DefaultListenAddr } else { $Address.Trim() }
    if ($addr -match ':(\d+)$') {
        $port = [int]$Matches[1]
        if ($port -ge 1 -and $port -le 65535) {
            return $port
        }
    }
    throw "Invalid -ListenAddr '$addr' (expected HOST:PORT such as 0.0.0.0:8080)"
}

function Get-LocalWebUrl {
    param([string]$Address)
    $port = Get-ListenPortFromAddr -Address $Address
    return "http://127.0.0.1:$port"
}

function Get-Sha256HexBytes {
    param([Parameter(Mandatory = $true)][byte[]]$Bytes)
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try {
        $hash = $sha.ComputeHash($Bytes)
    } finally {
        $sha.Dispose()
    }
    return ([System.BitConverter]::ToString($hash).Replace('-', '').ToLowerInvariant())
}

function Set-RestrictedAcl {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][ValidateSet('directory', 'file')][string]$Kind,
        [Nullable[bool]]$SystemScope = $null
    )
    $useSystemScope = if ($null -ne $SystemScope) { [bool]$SystemScope } else { [bool]$script:UseSystemScopeAcl }
    $inheritance = if ($Kind -eq 'directory') { 'OICI' } else { '' }
    if ($useSystemScope) {
        $sddl = "D:P(A;$inheritance;GA;;;SY)(A;$inheritance;GA;;;BA)"
    } else {
        $sid = [System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value
        $sddl = "D:P(A;$inheritance;GA;;;$sid)(A;$inheritance;GA;;;SY)(A;$inheritance;GA;;;BA)"
    }
    $sections = [System.Security.AccessControl.AccessControlSections]::Access
    $acl = if ($Kind -eq 'directory') {
        New-Object System.Security.AccessControl.DirectorySecurity
    } else {
        New-Object System.Security.AccessControl.FileSecurity
    }
    $acl.SetSecurityDescriptorSddlForm($sddl, $sections)
    $item = Get-Item -LiteralPath $Path -Force
    if ($PSVersionTable.PSEdition -eq 'Desktop') {
        $item.SetAccessControl($acl)
    } else {
        [System.IO.FileSystemAclExtensions]::SetAccessControl($item, $acl)
    }
    if (-not (Get-Acl -LiteralPath $Path).AreAccessRulesProtected) {
        throw "Failed to disable inherited permissions for private path: $Path"
    }
}

function Clear-ReadOnlyAttribute {
    param([string]$Path)
    if ([string]::IsNullOrWhiteSpace($Path) -or -not (Test-Path -LiteralPath $Path)) {
        return
    }
    try {
        $item = Get-Item -LiteralPath $Path -Force -ErrorAction SilentlyContinue
        if ($null -ne $item -and (($item.Attributes -band [System.IO.FileAttributes]::ReadOnly) -ne 0)) {
            $item.Attributes = $item.Attributes -band (-bnot [System.IO.FileAttributes]::ReadOnly)
        }
    } catch {
    }
}

function Remove-FileBestEffort {
    param([string]$Path)
    if ([string]::IsNullOrWhiteSpace($Path) -or -not (Test-Path -LiteralPath $Path -PathType Leaf)) {
        return
    }
    try {
        Clear-ReadOnlyAttribute -Path $Path
        Remove-Item -LiteralPath $Path -Force -ErrorAction SilentlyContinue
    } catch {
    }
}

function Ensure-RealDirectory {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [switch]$Private
    )
    if (-not (Test-Path -LiteralPath $Path)) {
        [void][System.IO.Directory]::CreateDirectory($Path)
    }
    if ($Private) {
        Set-RestrictedAcl -Path $Path -Kind 'directory'
    }
}

function Write-Utf8NoBomFile {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][AllowEmptyString()][string]$Content,
        [switch]$Private
    )
    $parent = Split-Path -Parent $Path
    if (-not [string]::IsNullOrWhiteSpace($parent) -and -not (Test-Path -LiteralPath $parent)) {
        [void][System.IO.Directory]::CreateDirectory($parent)
    }
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    $tmpPath = "$Path.tmp.$([guid]::NewGuid().ToString('N'))"
    try {
        [System.IO.File]::WriteAllText($tmpPath, $Content, $utf8NoBom)
        if ($Private) {
            Set-RestrictedAcl -Path $tmpPath -Kind 'file'
        }
        if (Test-Path -LiteralPath $Path -PathType Leaf) {
            Clear-ReadOnlyAttribute -Path $Path
            [System.IO.File]::Copy($tmpPath, $Path, $true)
            Remove-FileBestEffort -Path $tmpPath
        } else {
            [System.IO.File]::Move($tmpPath, $Path)
        }
        if ($Private) {
            Set-RestrictedAcl -Path $Path -Kind 'file'
        }
    } catch {
        Remove-FileBestEffort -Path $tmpPath
        throw
    }
}

function Format-EnvValue {
    param([AllowEmptyString()][string]$Value)
    if ($null -eq $Value) {
        $Value = ''
    }
    $escaped = $Value.Replace("'", "'\''")
    return "'$escaped'"
}

function Read-PanelEnv {
    param([Parameter(Mandatory = $true)][string]$Path)
    $map = @{}
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) {
        return $map
    }
    $lines = [System.IO.File]::ReadAllLines($Path)
    foreach ($rawLine in $lines) {
        $line = $rawLine.Trim()
        if ([string]::IsNullOrWhiteSpace($line) -or $line.StartsWith('#')) {
            continue
        }
        if ($line.StartsWith('export ')) {
            $line = $line.Substring(7).Trim()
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
            $val = $val.Substring(1, $val.Length - 2).Replace('\"', '"')
        }
        $map[$key] = $val
    }
    return $map
}

function Write-PanelEnv {
    param(
        [Parameter(Mandatory = $true)][string]$EnvPath,
        [Parameter(Mandatory = $true)][string]$ListenAddrValue,
        [Parameter(Mandatory = $true)][string]$DataDirValue,
        [Parameter(Mandatory = $true)][string]$LogPathValue,
        [string]$PublicUrlValue = ''
    )
    $lines = New-Object System.Collections.Generic.List[string]
    $lines.Add('# NRE Control Plane Windows environment configuration')
    $lines.Add("NRE_CONTROL_PLANE_ADDR=$(Format-EnvValue $ListenAddrValue)")
    $lines.Add("NRE_CONTROL_PLANE_DATA_DIR=$(Format-EnvValue $DataDirValue)")
    $lines.Add("NRE_LOG_FILE=$(Format-EnvValue $LogPathValue)")
    if (-not [string]::IsNullOrWhiteSpace($PublicUrlValue)) {
        $lines.Add("NRE_PUBLIC_URL=$(Format-EnvValue $PublicUrlValue)")
    }
    $content = ($lines -join "`r`n") + "`r`n"
    Write-Utf8NoBomFile -Path $EnvPath -Content $content -Private
}

function Get-CompanionManifestUrl {
    param([Parameter(Mandatory = $true)][string]$BinaryUrlValue)
    $uri = [Uri]$BinaryUrlValue
    if ([string]::IsNullOrEmpty($uri.Query)) {
        return "$BinaryUrlValue.manifest.json"
    }
    $builder = New-Object System.UriBuilder($uri)
    $builder.Path = $builder.Path + '.manifest.json'
    return $builder.Uri.AbsoluteUri
}

function Invoke-AssetDownload {
    param(
        [Parameter(Mandatory = $true)][string]$Url,
        [Parameter(Mandatory = $true)][string]$OutFile,
        [int]$MaxAttempts = 3
    )
    if ($Url -notmatch '^https://') {
        throw "Refusing to download control plane binary over non-HTTPS URL: $Url"
    }
    $lastErr = $null
    for ($attempt = 1; $attempt -le $MaxAttempts; $attempt++) {
        try {
            Remove-FileBestEffort -Path $OutFile
            Invoke-WebRequest -Uri $Url -OutFile $OutFile -UseBasicParsing -TimeoutSec 120 | Out-Null
            return
        } catch {
            $lastErr = $_
            Remove-FileBestEffort -Path $OutFile
            if ($attempt -lt $MaxAttempts) {
                Start-Sleep -Seconds ([Math]::Min(5, $attempt * 2))
            }
        }
    }
    throw "Failed to download $Url after $MaxAttempts attempts: $($lastErr.Exception.Message)"
}

function Verify-BinaryManifest {
    param(
        [Parameter(Mandatory = $true)][string]$BinaryPath,
        [Parameter(Mandatory = $true)][string]$ManifestPath,
        [Parameter(Mandatory = $true)][string]$ExpectedFilename,
        [Parameter(Mandatory = $true)][string]$ExpectedPlatform
    )
    if (-not (Test-Path -LiteralPath $BinaryPath -PathType Leaf)) {
        throw "Binary not found for verification: $BinaryPath"
    }
    if (-not (Test-Path -LiteralPath $ManifestPath -PathType Leaf)) {
        throw "Manifest not found for verification: $ManifestPath"
    }
    $manifest = (Get-Content -LiteralPath $ManifestPath -Raw -Encoding UTF8) | ConvertFrom-Json
    $schemaVersion = Get-JsonPropertyValue -Object $manifest -Name 'schema_version'
    $filename = [string](Get-JsonPropertyValue -Object $manifest -Name 'filename')
    $platform = [string](Get-JsonPropertyValue -Object $manifest -Name 'platform')
    $expectedSha = ([string](Get-JsonPropertyValue -Object $manifest -Name 'sha256')).ToLowerInvariant()
    $expectedSize = [int64](Get-JsonPropertyValue -Object $manifest -Name 'size')

    if ($schemaVersion -ne 1) {
        throw "Unsupported manifest schema_version: $schemaVersion"
    }
    if ($filename -ne $ExpectedFilename) {
        throw "Manifest filename mismatch: got '$filename', expected '$ExpectedFilename'"
    }
    if ($platform -ne $ExpectedPlatform) {
        throw "Manifest platform mismatch: got '$platform', expected '$ExpectedPlatform'"
    }
    $actualBytes = [System.IO.File]::ReadAllBytes($BinaryPath)
    if ($actualBytes.LongLength -ne $expectedSize) {
        throw "Binary size mismatch: got $($actualBytes.LongLength), expected $expectedSize"
    }
    $actualSha = Get-Sha256HexBytes -Bytes $actualBytes
    if ($actualSha -ne $expectedSha) {
        throw "SHA-256 mismatch for ${ExpectedFilename}: got $actualSha, expected $expectedSha"
    }
}

function Copy-OrDownloadPanelBinary {
    param(
        [Parameter(Mandatory = $true)][string]$AssetName,
        [Parameter(Mandatory = $true)][string]$ExpectedPlatform,
        [Parameter(Mandatory = $true)][string]$DestPath,
        [string]$ResolvedAssetBaseUrl = '',
        [string]$CustomBinaryUrl = '',
        [string]$CustomManifestUrl = '',
        [string]$LocalSourcePath = '',
        [string]$LocalScriptDir = '',
        [bool]$AllowSiblingBinary = $true
    )
    $destManifest = "$DestPath.manifest.json"
    $extractTempDir = $null
    try {
        if (-not [string]::IsNullOrWhiteSpace($LocalSourcePath)) {
            $fullLocal = [System.IO.Path]::GetFullPath($LocalSourcePath)
            if (-not (Test-Path -LiteralPath $fullLocal -PathType Leaf)) {
                throw "Local package not found: $fullLocal"
            }
            if ($fullLocal.EndsWith('.zip', [System.StringComparison]::OrdinalIgnoreCase)) {
                $extractTempDir = Join-Path ([System.IO.Path]::GetTempPath()) ("nre-panel-zip-" + [guid]::NewGuid().ToString('N'))
                [void][System.IO.Directory]::CreateDirectory($extractTempDir)
                Expand-Archive -LiteralPath $fullLocal -DestinationPath $extractTempDir -Force
                $zipBin = Join-Path $extractTempDir $AssetName
                $zipManifest = "$zipBin.manifest.json"
                if (-not (Test-Path -LiteralPath $zipBin -PathType Leaf) -or -not (Test-Path -LiteralPath $zipManifest -PathType Leaf)) {
                    throw "Zip package does not contain expected '$AssetName' and '$AssetName.manifest.json'"
                }
                [System.IO.File]::Copy($zipBin, $DestPath, $true)
                [System.IO.File]::Copy($zipManifest, $destManifest, $true)
            } else {
                $localManifest = "$fullLocal.manifest.json"
                if (-not (Test-Path -LiteralPath $localManifest -PathType Leaf)) {
                    throw "Companion manifest not found alongside local binary: $localManifest"
                }
                [System.IO.File]::Copy($fullLocal, $DestPath, $true)
                [System.IO.File]::Copy($localManifest, $destManifest, $true)
            }
        } elseif ($AllowSiblingBinary -and [string]::IsNullOrWhiteSpace($CustomBinaryUrl) -and -not [string]::IsNullOrWhiteSpace($LocalScriptDir) -and (Test-Path -LiteralPath (Join-Path $LocalScriptDir $AssetName) -PathType Leaf) -and (Test-Path -LiteralPath (Join-Path $LocalScriptDir "$AssetName.manifest.json") -PathType Leaf)) {
            [System.IO.File]::Copy((Join-Path $LocalScriptDir $AssetName), $DestPath, $true)
            [System.IO.File]::Copy((Join-Path $LocalScriptDir "$AssetName.manifest.json"), $destManifest, $true)
        } else {
            $binUrl = if (-not [string]::IsNullOrWhiteSpace($CustomBinaryUrl)) {
                $CustomBinaryUrl
            } else {
                "$($ResolvedAssetBaseUrl.TrimEnd('/'))/$AssetName"
            }
            $manUrl = if (-not [string]::IsNullOrWhiteSpace($CustomManifestUrl)) {
                $CustomManifestUrl
            } else {
                Get-CompanionManifestUrl -BinaryUrlValue $binUrl
            }
            Invoke-AssetDownload -Url $binUrl -OutFile $DestPath
            Invoke-AssetDownload -Url $manUrl -OutFile $destManifest
        }

        Verify-BinaryManifest -BinaryPath $DestPath -ManifestPath $destManifest -ExpectedFilename $AssetName -ExpectedPlatform $ExpectedPlatform
    } catch {
        Remove-FileBestEffort -Path $DestPath
        Remove-FileBestEffort -Path $destManifest
        throw
    } finally {
        if ($null -ne $extractTempDir -and (Test-Path -LiteralPath $extractTempDir)) {
            Remove-Item -LiteralPath $extractTempDir -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
}

function Install-VerifiedBinary {
    param(
        [Parameter(Mandatory = $true)][string]$SourcePath,
        [Parameter(Mandatory = $true)][string]$DestPath
    )
    $sourceManifest = "$SourcePath.manifest.json"
    $destManifest = "$DestPath.manifest.json"
    $backup = "$DestPath.bak.$([guid]::NewGuid().ToString('N'))"
    $hadExisting = Test-Path -LiteralPath $DestPath -PathType Leaf
    $hadExistingManifest = Test-Path -LiteralPath $destManifest -PathType Leaf

    try {
        if ($hadExisting) {
            [System.IO.File]::Move($DestPath, $backup)
        }
        if ($hadExistingManifest) {
            [System.IO.File]::Move($destManifest, "$backup.manifest.json")
        }
        [System.IO.File]::Copy($SourcePath, $DestPath, $true)
        [System.IO.File]::Copy($sourceManifest, $destManifest, $true)
    } catch {
        Remove-FileBestEffort -Path $DestPath
        Remove-FileBestEffort -Path $destManifest
        if ($hadExisting -and (Test-Path -LiteralPath $backup -PathType Leaf)) {
            [System.IO.File]::Move($backup, $DestPath)
        }
        if ($hadExistingManifest -and (Test-Path -LiteralPath "$backup.manifest.json" -PathType Leaf)) {
            [System.IO.File]::Move("$backup.manifest.json", $destManifest)
        }
        throw
    }
    Remove-FileBestEffort -Path $SourcePath
    Remove-FileBestEffort -Path $sourceManifest
    Remove-FileBestEffort -Path $backup
    Remove-FileBestEffort -Path "$backup.manifest.json"
}

function Invoke-ScCommand {
    param(
        [Parameter(Mandatory = $true)][string]$Arguments,
        [switch]$IgnoreError
    )
    $scExe = Join-Path $env:SystemRoot 'System32\sc.exe'
    if (-not (Test-Path -LiteralPath $scExe -PathType Leaf)) {
        $scExe = 'sc.exe'
    }
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $scExe
    $psi.Arguments = $Arguments
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.CreateNoWindow = $true

    $process = New-Object System.Diagnostics.Process
    $process.StartInfo = $psi
    [void]$process.Start()

    $stdoutTask = $process.StandardOutput.ReadToEndAsync()
    $stderrTask = $process.StandardError.ReadToEndAsync()
    $process.WaitForExit()
    $stdout = $stdoutTask.GetAwaiter().GetResult()
    $stderr = $stderrTask.GetAwaiter().GetResult()

    if (-not $IgnoreError -and $process.ExitCode -ne 0) {
        $detail = (@($stdout, $stderr) | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }) -join ' '
        $detail = ($detail -replace '[\r\n]+', ' ').Trim()
        throw "sc.exe $Arguments failed (exit code $($process.ExitCode)): $detail"
    }

    return [pscustomobject]@{
        ExitCode = $process.ExitCode
        Stdout   = $stdout
        Stderr   = $stderr
    }
}

function Wait-ServiceStatus {
    param(
        [Parameter(Mandatory = $true)][string]$Name,
        [Parameter(Mandatory = $true)][string]$DesiredStatus,
        [int]$TimeoutSeconds = 30,
        [switch]$AllowMissing
    )
    $deadline = [DateTime]::UtcNow.AddSeconds($TimeoutSeconds)
    while ([DateTime]::UtcNow -lt $deadline) {
        $svc = Get-Service -Name $Name -ErrorAction SilentlyContinue
        if ($null -eq $svc) {
            return [bool]$AllowMissing
        }
        if ([string]$svc.Status -ieq $DesiredStatus) {
            return $true
        }
        Start-Sleep -Milliseconds 250
    }
    $finalSvc = Get-Service -Name $Name -ErrorAction SilentlyContinue
    if ($null -eq $finalSvc) {
        return [bool]$AllowMissing
    }
    return ([string]$finalSvc.Status -ieq $DesiredStatus)
}

function Stop-PanelServiceAndWait {
    param([string]$TargetServiceName = $ServiceName)
    [void](Invoke-ScCommand -Arguments "stop $TargetServiceName" -IgnoreError)
    if (-not (Wait-ServiceStatus -Name $TargetServiceName -DesiredStatus 'Stopped' -TimeoutSeconds 30 -AllowMissing)) {
        throw "Windows Service '$TargetServiceName' did not stop within 30 seconds"
    }
}

function Remove-ExistingPanelService {
    param([string]$TargetServiceName = $ServiceName)
    $svc = Get-Service -Name $TargetServiceName -ErrorAction SilentlyContinue
    if ($null -eq $svc) {
        return
    }
    if ($svc.Status -ne 'Stopped') {
        Stop-PanelServiceAndWait -TargetServiceName $TargetServiceName
    }
    [void](Invoke-ScCommand -Arguments "delete $TargetServiceName" -IgnoreError)
    [void](Wait-ServiceStatus -Name $TargetServiceName -DesiredStatus 'Stopped' -TimeoutSeconds 15 -AllowMissing)
}

function Remove-PanelScheduledTask {
    if (Get-Command Get-ScheduledTask -ErrorAction SilentlyContinue) {
        $existing = Get-ScheduledTask -TaskName $ScheduledTaskName -ErrorAction SilentlyContinue
        if ($null -ne $existing) {
            try { Stop-ScheduledTask -TaskName $ScheduledTaskName -ErrorAction SilentlyContinue } catch {}
            Unregister-ScheduledTask -TaskName $ScheduledTaskName -Confirm:$false -ErrorAction SilentlyContinue
        }
        return
    }
    & schtasks.exe /End /TN $ScheduledTaskName 2>$null | Out-Null
    & schtasks.exe /Delete /TN $ScheduledTaskName /F 2>$null | Out-Null
}

function Stop-ExistingPanelProcesses {
    param([string]$TargetBinPath)
    if ([string]::IsNullOrWhiteSpace($TargetBinPath)) {
        return
    }
    $fullTarget = [System.IO.Path]::GetFullPath($TargetBinPath)
    $procs = Get-Process -Name 'nre-control-plane' -ErrorAction SilentlyContinue
    foreach ($p in @($procs)) {
        try {
            if ($p.Path -and ([System.IO.Path]::GetFullPath($p.Path) -ieq $fullTarget)) {
                Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue
            }
        } catch {
        }
    }
}

function Write-PanelLauncher {
    param([Parameter(Mandatory = $true)][string]$LauncherPath)
    # ASCII-only launcher so Windows PowerShell 5.1 handles international paths reliably.
    $launcherContent = @'
$ErrorActionPreference = 'Stop'
$dataDir = Split-Path -Parent $PSScriptRoot
Set-Location -LiteralPath $dataDir
& (Join-Path $PSScriptRoot 'nre-control-plane.exe') --env-file (Join-Path $dataDir 'panel.env')
exit $LASTEXITCODE
'@
    Write-Utf8NoBomFile -Path $LauncherPath -Content ($launcherContent + "`r`n")
}

function Install-PanelScheduledTask {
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
            $currentUser = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
            $trigger = New-ScheduledTaskTrigger -AtLogOn -User $currentUser
            $principal = New-ScheduledTaskPrincipal -UserId $currentUser -LogonType Interactive -RunLevel Limited
        }
        $settings = New-ScheduledTaskSettingsSet `
            -AllowStartIfOnBatteries `
            -DontStopIfGoingOnBatteries `
            -ExecutionTimeLimit ([TimeSpan]::Zero) `
            -MultipleInstances IgnoreNew `
            -RestartCount 999 `
            -RestartInterval (New-TimeSpan -Minutes 1)

        Register-ScheduledTask -TaskName $ScheduledTaskName -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Description $ServiceDisplayName -Force | Out-Null
        Start-ScheduledTask -TaskName $ScheduledTaskName
        Write-Host "[SERVICE] Installed and started Windows Scheduled Task: $ScheduledTaskName"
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
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to start Scheduled Task '$ScheduledTaskName' (exit code $LASTEXITCODE)"
    }
    Write-Host "[SERVICE] Installed and started Windows Scheduled Task: $ScheduledTaskName"
}

function Install-NativePanelWindowsService {
    param(
        [Parameter(Mandatory = $true)][string]$BinPath,
        [Parameter(Mandatory = $true)][string]$EnvPath,
        [Parameter(Mandatory = $true)][string]$RootDataDir,
        [string]$TargetServiceName = $ServiceName
    )
    Ensure-RealDirectory -Path (Join-Path $RootDataDir 'logs')
    Remove-PanelScheduledTask

    $scBinPath = '\"' + $BinPath + '\" --env-file \"' + $EnvPath + '\" --service-name \"' + $TargetServiceName + '\"'
    $existingSvc = Get-Service -Name $TargetServiceName -ErrorAction SilentlyContinue
    $configuredInPlace = $false

    if ($null -ne $existingSvc) {
        if ($existingSvc.Status -ne 'Stopped') {
            Stop-PanelServiceAndWait -TargetServiceName $TargetServiceName
        }
        $configRes = Invoke-ScCommand -Arguments "config $TargetServiceName binPath= `"$scBinPath`" start= auto obj= LocalSystem DisplayName= `"$ServiceDisplayName`"" -IgnoreError
        if ($configRes.ExitCode -eq 0) {
            $configuredInPlace = $true
        } else {
            Remove-ExistingPanelService -TargetServiceName $TargetServiceName
        }
    }

    if (-not $configuredInPlace) {
        [void](Invoke-ScCommand -Arguments "create $TargetServiceName binPath= `"$scBinPath`" start= auto DisplayName= `"$ServiceDisplayName`"")
    }

    [void](Invoke-ScCommand -Arguments "description $TargetServiceName `"$ServiceDescription`"" -IgnoreError)
    [void](Invoke-ScCommand -Arguments "failure $TargetServiceName reset= 86400 actions= restart/5000/restart/15000/restart/30000")
    [void](Invoke-ScCommand -Arguments "failureflag $TargetServiceName 1")

    Start-Service -Name $TargetServiceName
    if (-not (Wait-ServiceStatus -Name $TargetServiceName -DesiredStatus 'Running' -TimeoutSeconds 20)) {
        $logPath = Join-Path (Join-Path $RootDataDir 'logs') 'control-plane.log'
        throw "Windows Service '$TargetServiceName' failed to reach Running state. Inspect logs at: $logPath"
    }
    Write-Host "[SERVICE] Installed and started native Windows Service: $TargetServiceName ($ServiceDisplayName)"
}

function Get-FirewallCopyCommand {
    param([int]$Port)
    return "New-NetFirewallRule -DisplayName '${FirewallRulePrefix}Web-$Port' -Direction Inbound -Protocol TCP -LocalPort $Port -Action Allow"
}

function Set-PanelFirewallRules {
    param(
        [Parameter(Mandatory = $true)][string]$BinPath,
        [Parameter(Mandatory = $true)][int]$Port,
        [bool]$IsAdmin
    )
    if (-not $IsAdmin) {
        Write-Warning "[FIREWALL] Skipping automatic Windows Firewall configuration (Administrator privileges required)."
        Write-Host "[FIREWALL] Run in an elevated PowerShell if LAN/external access is needed:"
        Write-Host "           $(Get-FirewallCopyCommand -Port $Port)"
        return $false
    }
    if (-not (Get-Command New-NetFirewallRule -ErrorAction SilentlyContinue)) {
        Write-Warning "[FIREWALL] NetSecurity module (New-NetFirewallRule) is unavailable on this host."
        return $false
    }

    # Replace only NRE-Panel-* rules; never touch user-managed rules.
    [void](Remove-PanelFirewallRules -IsAdmin:$true -Quiet)

    $binRuleName = "${FirewallRulePrefix}Binary"
    $portRuleName = "${FirewallRulePrefix}Web-$Port"

    New-NetFirewallRule `
        -DisplayName $binRuleName `
        -Direction Inbound `
        -Program $BinPath `
        -Action Allow `
        -Profile Any `
        -Description 'Allow NRE Control Plane binary inbound traffic (managed by deploy-panel.ps1)' | Out-Null

    New-NetFirewallRule `
        -DisplayName $portRuleName `
        -Direction Inbound `
        -Protocol TCP `
        -LocalPort $Port `
        -Action Allow `
        -Profile Any `
        -Description "Allow NRE Control Plane Web UI TCP port $Port (managed by deploy-panel.ps1)" | Out-Null

    Write-Host "[FIREWALL] Created Windows Defender Firewall inbound rules: $binRuleName, $portRuleName (TCP $Port)"
    return $true
}

function Remove-PanelFirewallRules {
    param(
        [bool]$IsAdmin,
        [switch]$Quiet
    )
    if (-not $IsAdmin) {
        if (-not $Quiet) {
            Write-Warning "[FIREWALL] Non-administrator uninstall cannot remove Windows Firewall rules; if '${FirewallRulePrefix}*' rules exist, remove them from an elevated PowerShell."
        }
        return @()
    }
    if (-not (Get-Command Get-NetFirewallRule -ErrorAction SilentlyContinue)) {
        return @()
    }
    $removed = New-Object System.Collections.Generic.List[string]
    $existing = @(Get-NetFirewallRule -ErrorAction SilentlyContinue | Where-Object {
        $_.DisplayName -like "${FirewallRulePrefix}*"
    })
    foreach ($rule in $existing) {
        Remove-NetFirewallRule -Name $rule.Name -ErrorAction SilentlyContinue
        $removed.Add([string]$rule.DisplayName)
    }
    if (-not $Quiet -and $removed.Count -gt 0) {
        Write-Host "[FIREWALL] Removed NRE-managed firewall rules: $($removed -join ', ')"
    }
    return $removed.ToArray()
}

function Extract-SetupCodeFromLog {
    param([Parameter(Mandatory = $true)][string]$LogPath)
    if (-not (Test-Path -LiteralPath $LogPath -PathType Leaf)) {
        return ''
    }
    $lines = [System.IO.File]::ReadAllLines($LogPath)
    for ($i = $lines.Length - 1; $i -ge 0; $i--) {
        if ($lines[$i] -match '\[setup\]\s+One-time Setup Code:\s*([A-Za-z0-9_-]+)') {
            return $Matches[1]
        }
    }
    return ''
}

function Test-ValidNreHealthResponse {
    param(
        [int]$StatusCode,
        [AllowEmptyString()][string]$Body
    )
    if ($StatusCode -ne 200 -or [string]::IsNullOrWhiteSpace($Body)) {
        return $false
    }
    try {
        $parsed = $Body | ConvertFrom-Json
        $okVal = Get-JsonPropertyValue -Object $parsed -Name 'ok'
        $roleVal = [string](Get-JsonPropertyValue -Object $parsed -Name 'role')
        return (($okVal -eq $true) -and ($roleVal.Trim() -ieq 'master'))
    } catch {
        return $false
    }
}

function Wait-PanelHealthAndSetupCode {
    param(
        [Parameter(Mandatory = $true)][string]$ListenAddrValue,
        [Parameter(Mandatory = $true)][string]$LogPath,
        [int]$TimeoutSeconds = 20
    )
    $url = "$(Get-LocalWebUrl -Address $ListenAddrValue)/healthz"
    $healthy = $false
    $deadline = [DateTime]::UtcNow.AddSeconds($TimeoutSeconds)
    while ([DateTime]::UtcNow -lt $deadline) {
        try {
            $resp = Invoke-WebRequest -Uri $url -UseBasicParsing -TimeoutSec 2
            if (Test-ValidNreHealthResponse -StatusCode ([int]$resp.StatusCode) -Body ([string]$resp.Content)) {
                $healthy = $true
                break
            }
        } catch {
        }
        Start-Sleep -Milliseconds 400
    }
    $setupCode = Extract-SetupCodeFromLog -LogPath $LogPath
    return [pscustomobject]@{
        Healthy   = $healthy
        HealthUrl = $url
        SetupCode = $setupCode
    }
}

function Resolve-ExistingPanelDataDir {
    param(
        [string]$ExplicitDataDir,
        [bool]$IsAdmin = (Test-IsAdministrator)
    )
    if (-not [string]::IsNullOrWhiteSpace($ExplicitDataDir)) {
        return [System.IO.Path]::GetFullPath($ExplicitDataDir)
    }
    $primaryDir = Get-DefaultPanelDataDir -PreferSystemScope:$IsAdmin
    if (Test-Path -LiteralPath $primaryDir -PathType Container) {
        return $primaryDir
    }
    if ($IsAdmin) {
        $fallbackDir = Get-DefaultPanelDataDir -PreferSystemScope:$false
        if (Test-Path -LiteralPath $fallbackDir -PathType Container) {
            return $fallbackDir
        }
    }
    return $primaryDir
}

function Resolve-AssetBaseUrl {
    param(
        [string]$ExplicitBaseUrl,
        [string]$TagVersion
    )
    if (-not [string]::IsNullOrWhiteSpace($ExplicitBaseUrl)) {
        return $ExplicitBaseUrl.Trim().TrimEnd('/')
    }
    if (-not [string]::IsNullOrWhiteSpace($TagVersion)) {
        return "https://github.com/sakullla/nginx-reverse-emby/releases/download/$($TagVersion.Trim())"
    }
    return $DefaultAssetBaseUrl
}

function Invoke-UpgradePanel {
    param(
        [bool]$IsAdmin,
        [string]$Arch,
        [string]$Platform,
        [string]$AssetName,
        [string]$ExplicitDataDir,
        [string]$ResolvedAssetBaseUrl,
        [string]$CustomBinaryUrl,
        [string]$CustomManifestUrl,
        [string]$LocalSourcePath,
        [string]$LocalScriptDir,
        [string]$TargetServiceName,
        [bool]$AllowSiblingBinary = $false,
        [switch]$PreferInstallService,
        [switch]$PreferInstallTask,
        [switch]$SkipStart
    )
    $resolvedDir = Resolve-ExistingPanelDataDir -ExplicitDataDir $ExplicitDataDir -IsAdmin:$IsAdmin
    $binDir = Join-Path $resolvedDir 'bin'
    $binPath = Join-Path $binDir 'nre-control-plane.exe'
    $envPath = Join-Path $resolvedDir 'panel.env'
    $logPath = Join-Path (Join-Path $resolvedDir 'logs') 'control-plane.log'

    Ensure-RealDirectory -Path $resolvedDir -Private
    Ensure-RealDirectory -Path $binDir
    Ensure-RealDirectory -Path (Join-Path $resolvedDir 'logs')

    $stagedPath = Join-Path $binDir ("nre-control-plane.upgrade." + [guid]::NewGuid().ToString('N') + ".exe")
    Copy-OrDownloadPanelBinary `
        -AssetName $AssetName `
        -ExpectedPlatform $Platform `
        -DestPath $stagedPath `
        -ResolvedAssetBaseUrl $ResolvedAssetBaseUrl `
        -CustomBinaryUrl $CustomBinaryUrl `
        -CustomManifestUrl $CustomManifestUrl `
        -LocalSourcePath $LocalSourcePath `
        -LocalScriptDir $LocalScriptDir `
        -AllowSiblingBinary:$AllowSiblingBinary

    $hadService = $IsAdmin -and ($null -ne (Get-Service -Name $TargetServiceName -ErrorAction SilentlyContinue))
    if ($hadService) {
        Stop-PanelServiceAndWait -TargetServiceName $TargetServiceName
    }
    Stop-ExistingPanelProcesses -TargetBinPath $binPath

    Install-VerifiedBinary -SourcePath $stagedPath -DestPath $binPath

    # Repair private ACLs on sensitive files without overwriting existing data/tokens.
    if (Test-Path -LiteralPath $envPath -PathType Leaf) {
        Set-RestrictedAcl -Path $envPath -Kind 'file'
    } else {
        Write-PanelEnv -EnvPath $envPath -ListenAddrValue $DefaultListenAddr -DataDirValue $resolvedDir -LogPathValue $logPath
    }
    $bootstrapPath = Join-Path $resolvedDir 'bootstrap.json'
    if (Test-Path -LiteralPath $bootstrapPath -PathType Leaf) {
        Set-RestrictedAcl -Path $bootstrapPath -Kind 'file'
    }

    if (-not $SkipStart) {
        if ($PreferInstallTask) {
            $launcher = Join-Path $binDir 'run-panel.ps1'
            Write-PanelLauncher -LauncherPath $launcher
            Install-PanelScheduledTask -LauncherPath $launcher -WorkingDir $resolvedDir -IsAdmin:$IsAdmin
        } elseif ($IsAdmin -and ($hadService -or $PreferInstallService)) {
            Install-NativePanelWindowsService -BinPath $binPath -EnvPath $envPath -RootDataDir $resolvedDir -TargetServiceName $TargetServiceName
        } else {
            $launcher = Join-Path $binDir 'run-panel.ps1'
            Write-PanelLauncher -LauncherPath $launcher
            Install-PanelScheduledTask -LauncherPath $launcher -WorkingDir $resolvedDir -IsAdmin:$IsAdmin
        }
    }

    Write-Host "[UPGRADE] NRE Control Plane upgraded cleanly ($binPath). Existing data and configuration preserved."
}

function Invoke-UninstallPanel {
    param(
        [string]$ExplicitDataDir,
        [string]$TargetServiceName = $ServiceName,
        [bool]$IsAdmin = (Test-IsAdministrator),
        [switch]$PurgeAllData
    )
    $resolvedDir = Resolve-ExistingPanelDataDir -ExplicitDataDir $ExplicitDataDir -IsAdmin:$IsAdmin
    $binDir = Join-Path $resolvedDir 'bin'
    $binPath = Join-Path $binDir 'nre-control-plane.exe'

    if ($IsAdmin) {
        Remove-ExistingPanelService -TargetServiceName $TargetServiceName
    } else {
        $existingSvc = Get-Service -Name $TargetServiceName -ErrorAction SilentlyContinue
        if ($null -ne $existingSvc) {
            Write-Warning "[SERVICE] Windows Service '$TargetServiceName' exists but requires Administrator privileges to stop/remove; skipping system service removal during non-admin uninstall."
        }
    }
    Remove-PanelScheduledTask
    Stop-ExistingPanelProcesses -TargetBinPath $binPath
    [void](Remove-PanelFirewallRules -IsAdmin:$IsAdmin)

    if (Test-Path -LiteralPath $resolvedDir) {
        if ($PurgeAllData) {
            Get-ChildItem -LiteralPath $resolvedDir -Recurse -Force -ErrorAction SilentlyContinue | ForEach-Object {
                Clear-ReadOnlyAttribute -Path $_.FullName
            }
            Remove-Item -LiteralPath $resolvedDir -Recurse -Force
            Write-Host "[UNINSTALL] Removed NRE Control Plane runtime and purged all data at $resolvedDir."
        } else {
            foreach ($runtimeRel in @('bin', 'logs', 'panel.env')) {
                $target = Join-Path $resolvedDir $runtimeRel
                if (Test-Path -LiteralPath $target) {
                    Remove-Item -LiteralPath $target -Recurse -Force -ErrorAction SilentlyContinue
                }
            }
            Write-Host "[UNINSTALL] Removed NRE Control Plane runtime ($TargetServiceName). Preserved database/bootstrap data under $resolvedDir (pass -PurgeData to delete all data)."
        }
    } else {
        Write-Host "[UNINSTALL] NRE Control Plane service/task cleaned up (directory not found: $resolvedDir)."
    }
}

if ($Help) {
    Show-Usage
    return
}

if ($ConfigureFirewall -and $SkipFirewall) {
    throw 'Choose only one of -ConfigureFirewall and -SkipFirewall'
}
if ($InstallService -and $InstallTask) {
    throw 'Choose only one of -InstallService and -InstallTask'
}
if ($Uninstall -and ($Upgrade -or $Repair -or $InstallService -or $InstallTask -or $ConfigureFirewall)) {
    throw '-Uninstall cannot be combined with install, upgrade, or firewall creation options'
}
if (-not [string]::IsNullOrWhiteSpace($ManifestUrl) -and [string]::IsNullOrWhiteSpace($BinaryUrl)) {
    throw '-ManifestUrl requires -BinaryUrl'
}

$isAdmin = Test-IsAdministrator
$script:UseSystemScopeAcl = $isAdmin

if ($Uninstall) {
    Invoke-UninstallPanel -ExplicitDataDir $DataDir -TargetServiceName $ServiceName -IsAdmin:$isAdmin -PurgeAllData:$PurgeData
    return
}

$arch = Get-WindowsArch
$platform = "windows-$arch"
$assetName = "nre-control-plane-$platform.exe"
$scriptDir = if (-not [string]::IsNullOrWhiteSpace($PSScriptRoot)) { $PSScriptRoot } else { '' }
$resolvedAssetBaseUrl = Resolve-AssetBaseUrl -ExplicitBaseUrl $AssetBaseUrl -TagVersion $Version
$explicitRemoteSource = (-not [string]::IsNullOrWhiteSpace($Version)) -or (-not [string]::IsNullOrWhiteSpace($AssetBaseUrl)) -or (-not [string]::IsNullOrWhiteSpace($BinaryUrl))

if ($Upgrade -or $Repair) {
    $allowRepairSibling = (-not $Upgrade) -and (-not $explicitRemoteSource)
    Invoke-UpgradePanel `
        -IsAdmin:$isAdmin `
        -Arch $arch `
        -Platform $platform `
        -AssetName $assetName `
        -ExplicitDataDir $DataDir `
        -ResolvedAssetBaseUrl $resolvedAssetBaseUrl `
        -CustomBinaryUrl $BinaryUrl `
        -CustomManifestUrl $ManifestUrl `
        -LocalSourcePath $LocalBinaryPath `
        -LocalScriptDir $scriptDir `
        -TargetServiceName $ServiceName `
        -AllowSiblingBinary:$allowRepairSibling `
        -PreferInstallService:$InstallService `
        -PreferInstallTask:$InstallTask `
        -SkipStart:$NoStart
    return
}

$effectiveListenAddr = if ([string]::IsNullOrWhiteSpace($ListenAddr)) { $DefaultListenAddr } else { $ListenAddr.Trim() }
$listenPort = Get-ListenPortFromAddr -Address $effectiveListenAddr
$effectiveDataDir = if ([string]::IsNullOrWhiteSpace($DataDir)) {
    Get-DefaultPanelDataDir -PreferSystemScope:$isAdmin
} else {
    [System.IO.Path]::GetFullPath($DataDir)
}

$binDir = Join-Path $effectiveDataDir 'bin'
$binPath = Join-Path $binDir 'nre-control-plane.exe'
$envPath = Join-Path $effectiveDataDir 'panel.env'
$logPath = Join-Path (Join-Path $effectiveDataDir 'logs') 'control-plane.log'

Ensure-RealDirectory -Path $effectiveDataDir -Private
Ensure-RealDirectory -Path $binDir
Ensure-RealDirectory -Path (Join-Path $effectiveDataDir 'logs')

$stagedPath = Join-Path $binDir ("nre-control-plane.stage." + [guid]::NewGuid().ToString('N') + ".exe")
Copy-OrDownloadPanelBinary `
    -AssetName $AssetName `
    -ExpectedPlatform $platform `
    -DestPath $stagedPath `
    -ResolvedAssetBaseUrl $resolvedAssetBaseUrl `
    -CustomBinaryUrl $BinaryUrl `
    -CustomManifestUrl $ManifestUrl `
    -LocalSourcePath $LocalBinaryPath `
    -LocalScriptDir $scriptDir `
    -AllowSiblingBinary:(-not $explicitRemoteSource)

if ($isAdmin -and ($null -ne (Get-Service -Name $ServiceName -ErrorAction SilentlyContinue))) {
    Stop-PanelServiceAndWait -TargetServiceName $ServiceName
}
Stop-ExistingPanelProcesses -TargetBinPath $binPath
Install-VerifiedBinary -SourcePath $stagedPath -DestPath $binPath

if (-not (Test-Path -LiteralPath $envPath -PathType Leaf)) {
    Write-PanelEnv -EnvPath $envPath -ListenAddrValue $effectiveListenAddr -DataDirValue $effectiveDataDir -LogPathValue $logPath -PublicUrlValue $PublicUrl
} else {
    Set-RestrictedAcl -Path $envPath -Kind 'file'
}

$firewallConfigured = $false
if ($ConfigureFirewall) {
    $firewallConfigured = Set-PanelFirewallRules -BinPath $binPath -Port $listenPort -IsAdmin:$isAdmin
} elseif ($SkipFirewall) {
    Write-Host "[FIREWALL] Skipped Windows Defender Firewall rule creation (-SkipFirewall)."
} else {
    Write-Host "[FIREWALL] No firewall rule was added automatically. Pass -ConfigureFirewall as Administrator or run:"
    Write-Host "           $(Get-FirewallCopyCommand -Port $listenPort)"
}

$runtimeMode = 'stopped (-NoStart)'
if (-not $NoStart) {
    if ($InstallTask) {
        $launcherPath = Join-Path $binDir 'run-panel.ps1'
        Write-PanelLauncher -LauncherPath $launcherPath
        Install-PanelScheduledTask -LauncherPath $launcherPath -WorkingDir $effectiveDataDir -IsAdmin:$isAdmin
        $runtimeMode = "Windows Scheduled Task ($ScheduledTaskName)"
    } elseif ($isAdmin -or $InstallService) {
        if ($isAdmin) {
            Install-NativePanelWindowsService -BinPath $binPath -EnvPath $envPath -RootDataDir $effectiveDataDir -TargetServiceName $ServiceName
            $runtimeMode = "Native Windows Service ($ServiceName)"
        } else {
            Write-Warning "[SERVICE] Native Windows Service registration requires Administrator privileges; falling back to per-user Scheduled Task '$ScheduledTaskName'."
            Write-Host "[INFO] Scheduled Task runs after you sign in (non-admin) and cannot configure Windows Firewall or bind privileged ports without elevation."
            $launcherPath = Join-Path $binDir 'run-panel.ps1'
            Write-PanelLauncher -LauncherPath $launcherPath
            Install-PanelScheduledTask -LauncherPath $launcherPath -WorkingDir $effectiveDataDir -IsAdmin:$false
            $runtimeMode = "User Scheduled Task ($ScheduledTaskName)"
        }
    } else {
        Write-Host "[INFO] Standard user mode: registering per-user Scheduled Task '$ScheduledTaskName' (runs at logon; run as Administrator with -InstallService for boot-time Windows Service)."
        $launcherPath = Join-Path $binDir 'run-panel.ps1'
        Write-PanelLauncher -LauncherPath $launcherPath
        Install-PanelScheduledTask -LauncherPath $launcherPath -WorkingDir $effectiveDataDir -IsAdmin:$false
        $runtimeMode = "User Scheduled Task ($ScheduledTaskName)"
    }
}

$localUrl = Get-LocalWebUrl -Address $effectiveListenAddr
$probe = if (-not $NoStart) {
    Wait-PanelHealthAndSetupCode -ListenAddrValue $effectiveListenAddr -LogPath $logPath
} else {
    [pscustomobject]@{ Healthy = $false; HealthUrl = "$localUrl/healthz"; SetupCode = '' }
}

Write-Host ""
Write-Host "================================================================="
Write-Host " NRE Control Plane (Native Windows) Installation Complete"
Write-Host "================================================================="
Write-Host " Web UI URL:      $localUrl"
if (-not [string]::IsNullOrWhiteSpace($probe.SetupCode)) {
    Write-Host " Setup Code:      $($probe.SetupCode)"
} elseif (-not (Test-Path -LiteralPath (Join-Path $effectiveDataDir 'bootstrap.json') -PathType Leaf)) {
    Write-Host " Setup Code:      Check $logPath (or run: & '$binPath' --env-file '$envPath' logs)"
}
Write-Host " Runtime Mode:    $runtimeMode"
Write-Host " Data Dir:        $effectiveDataDir"
Write-Host " Config Env:      $envPath"
Write-Host " Log File:        $logPath"
Write-Host " Firewall:        $(if ($firewallConfigured) { "Configured (${FirewallRulePrefix}*)" } else { 'Not modified' })"
Write-Host " Local Ops CLI:"
Write-Host "   & '$binPath' --env-file '$envPath' status"
Write-Host "   & '$binPath' --env-file '$envPath' logs"
Write-Host "   & '$binPath' --env-file '$envPath' diagnose"
Write-Host "================================================================="
