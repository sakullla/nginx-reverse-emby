<#
.SYNOPSIS
    Join, upgrade, or uninstall a Windows host as an NRE (Nginx Reverse Emby) Go Agent.

.DESCRIPTION
    Downloads nre-agent-windows-{amd64|arm64}.exe and its manifest, verifies SHA-256 and size,
    registers the agent (supports pinned-CA PKI enrollment via enroll-control, direct one-time
    PKI enrollment token registration with local ECDSA P-256 key/CSR/response staging, and
    legacy fixed register tokens), persists configuration with restricted Windows ACLs, and
    installs a native Windows Service (no NSSM required) when running as Administrator or a
    Windows Scheduled Task fallback for non-admin / -InstallTask installs.

    Use -Upgrade (or -Repair) to verify and replace an existing agent binary using saved
    agent.env settings (from panel assets or GitHub Releases via -AssetBaseUrl) and migrate
    or restart the Windows Service cleanly.

.EXAMPLE
    & ([scriptblock]::Create((irm 'https://panel.example.com/join-agent.ps1'))) -RegisterToken 'TOKEN' -InstallService

.EXAMPLE
    .\join-agent.ps1 -MasterUrl 'http://192.168.1.10:8080' -RegisterToken 'TOKEN' -FixedRegisterToken -InstallService

.EXAMPLE
    & ([scriptblock]::Create((irm 'https://panel.example.com/panel-api/public/join-agent.ps1'))) -Upgrade

.EXAMPLE
    .\join-agent.ps1 -Upgrade -AssetBaseUrl 'https://github.com/owner/repo/releases/latest/download'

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
    [switch]$ConfigureFirewall,
    [switch]$SkipFirewall,
    [switch]$Upgrade,
    [switch]$Repair,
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
$ServiceDisplayName = 'NRE Go Agent'
$ServiceDescription = 'NRE (Nginx Reverse Emby) Go Agent'
$ScheduledTaskName = 'NRE-Agent'
$FirewallRulePrefix = 'NRE-Agent-'
$script:UseSystemScopeAcl = $false

function Show-Usage {
    $exampleMaster = if ($DefaultMasterUrl) { $DefaultMasterUrl } else { 'https://panel.example.com' }
    Write-Output @"
Usage:
  join-agent.ps1 -RegisterToken TOKEN [options]
  join-agent.ps1 -Upgrade [-MasterUrl URL] [-AssetBaseUrl URL] [-DataDir DIR]
  join-agent.ps1 -Repair  [-MasterUrl URL] [-AssetBaseUrl URL] [-DataDir DIR]
  join-agent.ps1 -Uninstall [-DataDir DIR]

Required for join:
  -RegisterToken TOKEN         Master registration token (or one-time PKI enrollment token)

Modes:
  -Upgrade                     Upgrade existing agent binary (SHA-256 verified) and migrate/restart service
  -Repair                      Alias for -Upgrade (repairs binary, ACLs, and native Windows Service)
  -Uninstall                   Stop and remove local NRE Agent runtime

Optional:
  -MasterUrl URL               Master control-plane URL, including any proxy prefix
  -ControlUrl URL              Dedicated Agent HTTPS origin
  -ControlCaSha256 HEX         Trusted enrollment CA fingerprint (SHA-256 hex)
  -ControlTransportMode MODE   Agent transport policy (compat or strict)
  -AssetBaseUrl URL            Agent asset base URL (panel /panel-api/public/agent-assets or GitHub Releases URL)
  -AgentName NAME              Agent display name (default: current hostname)
  -AgentToken TOKEN            Agent heartbeat token (default: auto-generated)
  -AgentUrl URL                Optional public URL for display / direct access
  -DataDir DIR                 Install directory (default: %ProgramData%\nre-agent for admins, %LOCALAPPDATA%\nre-agent otherwise)
  -Version VERSION             Agent version sent during registration (default: 1)
  -Tags TAGS                   Comma-separated tags, e.g. edge,windows
  -BinaryUrl URL               Download URL override for nre-agent.exe
  -ManifestUrl URL             Manifest URL override (requires -BinaryUrl)
  -FixedRegisterToken          Use reusable master token with legacy registration (no Relay mTLS)
  -ForcePkiReenroll            Re-enroll tunnel certificate
  -InstallService              Install and start native Windows Service (Administrator; Scheduled Task fallback for non-admin)
  -InstallTask                 Install and start native Windows Scheduled Task
  -ConfigureFirewall           Create inbound Windows Defender Firewall rule (prefix NRE-Agent-*) for nre-agent.exe (requires Administrator)
  -SkipFirewall                Skip Windows Defender Firewall rule configuration
  -Help                        Show this help message

Examples:
  & ([scriptblock]::Create((irm '$exampleMaster/join-agent.ps1'))) -RegisterToken 'TOKEN' -InstallService
  .\join-agent.ps1 -MasterUrl '$exampleMaster' -RegisterToken 'TOKEN' -FixedRegisterToken -InstallService
  & ([scriptblock]::Create((irm '$exampleMaster/panel-api/public/join-agent.ps1'))) -Upgrade
  .\join-agent.ps1 -Upgrade -AssetBaseUrl 'https://github.com/owner/repo/releases/latest/download'
  .\join-agent.ps1 -Uninstall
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

function ConvertTo-JsonStringLiteral {
    param([AllowEmptyString()][string]$Value)
    if ($null -eq $Value) {
        $Value = ''
    }
    $sb = New-Object System.Text.StringBuilder
    [void]$sb.Append('"')
    for ($i = 0; $i -lt $Value.Length; $i++) {
        $ch = $Value[$i]
        switch ([int][char]$ch) {
            0x22 { [void]$sb.Append('\"') }
            0x5C { [void]$sb.Append('\\') }
            0x08 { [void]$sb.Append('\b') }
            0x0C { [void]$sb.Append('\f') }
            0x0A { [void]$sb.Append('\n') }
            0x0D { [void]$sb.Append('\r') }
            0x09 { [void]$sb.Append('\t') }
            default {
                if ([int][char]$ch -lt 0x20) {
                    [void]$sb.AppendFormat('\u{0:x4}', [int][char]$ch)
                } else {
                    [void]$sb.Append($ch)
                }
            }
        }
    }
    [void]$sb.Append('"')
    return $sb.ToString()
}

function Extract-JsonObjectRaw {
    param(
        [Parameter(Mandatory = $true)][string]$JsonText,
        [Parameter(Mandatory = $true)][string]$Key
    )
    $wanted = ConvertTo-JsonStringLiteral $Key
    $len = $JsonText.Length
    $inString = $false
    $escaped = $false
    for ($i = 0; $i -lt $len; $i++) {
        $ch = $JsonText[$i]
        if ($inString) {
            if ($escaped) {
                $escaped = $false
            } elseif ($ch -eq '\') {
                $escaped = $true
            } elseif ($ch -eq '"') {
                $inString = $false
            }
            continue
        }
        if ($ch -eq '"') {
            if ($i + $wanted.Length -le $len -and $JsonText.Substring($i, $wanted.Length) -ceq $wanted) {
                $j = $i + $wanted.Length
                while ($j -lt $len -and [char]::IsWhiteSpace($JsonText[$j])) { $j++ }
                if ($j -lt $len -and $JsonText[$j] -eq ':') {
                    $j++
                    while ($j -lt $len -and [char]::IsWhiteSpace($JsonText[$j])) { $j++ }
                    if ($j -lt $len -and $JsonText[$j] -eq '{') {
                        $start = $j
                        $depth = 0
                        $quoted = $false
                        $esc = $false
                        for ($k = $start; $k -lt $len; $k++) {
                            $c = $JsonText[$k]
                            if ($quoted) {
                                if ($esc) { $esc = $false }
                                elseif ($c -eq '\') { $esc = $true }
                                elseif ($c -eq '"') { $quoted = $false }
                            } elseif ($c -eq '"') {
                                $quoted = $true
                            } elseif ($c -eq '{') {
                                $depth++
                            } elseif ($c -eq '}') {
                                $depth--
                                if ($depth -eq 0) {
                                    return $JsonText.Substring($start, $k - $start + 1)
                                }
                            }
                        }
                        return $null
                    }
                }
            }
            $inString = $true
        }
    }
    return $null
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
    # A translated process can report its emulated architecture on ARM64.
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
        # In admin/system scope, restrict DACL to NT AUTHORITY\SYSTEM and BUILTIN\Administrators
        # without an individual admin SID so the SYSTEM service and elevated admin tools share
        # a clean, deterministic security descriptor.
        $sddl = "D:P(A;$inheritance;GA;;;SY)(A;$inheritance;GA;;;BA)"
    } else {
        $sid = [System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value
        $sddl = "D:P(A;$inheritance;GA;;;$sid)(A;$inheritance;GA;;;SY)(A;$inheritance;GA;;;BA)"
    }
    $sections = [System.Security.AccessControl.AccessControlSections]::Access
    # Supply only the DACL. Reapplying an entire descriptor can require
    # SeSecurityPrivilege to write audit rules on an already protected file.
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

function Repair-PrivateTreeAcl {
    param(
        [Parameter(Mandatory = $true)][string]$RootDataDir,
        [Parameter(Mandatory = $true)][string]$EnvPath
    )
    if (Test-Path -LiteralPath $EnvPath -PathType Leaf) {
        Assert-SafeNonSymlinkPath -Path $EnvPath -ExpectedKind 'file' -Label 'Agent env file'
        Set-RestrictedAcl -Path $EnvPath -Kind 'file'
    }
    $pkiRoot = Join-Path $RootDataDir 'pki'
    if (-not (Test-Path -LiteralPath $pkiRoot -PathType Container)) {
        return
    }
    Assert-SafeNonSymlinkPath -Path $pkiRoot -ExpectedKind 'directory' -Label 'PKI directory'
    Set-RestrictedAcl -Path $pkiRoot -Kind 'directory'
    $items = Get-ChildItem -LiteralPath $pkiRoot -Recurse -Force -ErrorAction SilentlyContinue
    foreach ($item in $items) {
        if (($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint) -ne 0) {
            continue
        }
        $kind = if ($item.PSIsContainer) { 'directory' } else { 'file' }
        Set-RestrictedAcl -Path $item.FullName -Kind $kind
    }
}

function Assert-SafeNonSymlinkPath {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][ValidateSet('directory', 'file')][string]$ExpectedKind,
        [Parameter(Mandatory = $true)][string]$Label
    )
    if (-not (Test-Path -LiteralPath $Path)) {
        return
    }
    $item = Get-Item -LiteralPath $Path -Force
    if (($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint) -ne 0) {
        throw "$Label must not be a symbolic link or junction: $Path"
    }
    if ($ExpectedKind -eq 'directory' -and -not $item.PSIsContainer) {
        throw "$Label must be a directory: $Path"
    }
    if ($ExpectedKind -eq 'file' -and $item.PSIsContainer) {
        throw "$Label must be a file: $Path"
    }
}

function Ensure-RealDirectory {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [switch]$Private
    )
    if (Test-Path -LiteralPath $Path) {
        Assert-SafeNonSymlinkPath -Path $Path -ExpectedKind 'directory' -Label 'Directory'
    } else {
        New-Item -ItemType Directory -Path $Path -Force | Out-Null
    }
    Assert-SafeNonSymlinkPath -Path $Path -ExpectedKind 'directory' -Label 'Directory'
    if ($Private) {
        Set-RestrictedAcl -Path $Path -Kind 'directory'
    }
}

function Ensure-TunnelPkiDirectoryChain {
    param([Parameter(Mandatory = $true)][string]$RootDataDir)
    Ensure-RealDirectory -Path $RootDataDir
    Ensure-RealDirectory -Path (Join-Path $RootDataDir 'pki') -Private
    Ensure-RealDirectory -Path (Join-Path $RootDataDir 'pki\identities') -Private
    Ensure-RealDirectory -Path (Join-Path $RootDataDir 'pki\identities\agent') -Private
}

# --- Pure .NET ASN.1 DER / ECDSA P-256 key + PKCS#10 CSR helpers (PS 5.1 & 7+) ---

function Join-ByteArrays {
    param([Parameter(Mandatory = $true)][object[]]$Parts)
    $ms = New-Object System.IO.MemoryStream
    try {
        foreach ($part in $Parts) {
            if ($null -eq $part) { continue }
            $bytes = [byte[]]$part
            if ($bytes.Length -gt 0) {
                $ms.Write($bytes, 0, $bytes.Length)
            }
        }
        return , ([byte[]]$ms.ToArray())
    } finally {
        $ms.Dispose()
    }
}

function Encode-DerLength {
    param([Parameter(Mandatory = $true)][int]$Length)
    if ($Length -lt 0) {
        throw "Invalid DER length: $Length"
    }
    if ($Length -lt 128) {
        return , ([byte[]]@([byte]$Length))
    }
    $lenBytes = New-Object System.Collections.Generic.List[byte]
    $n = $Length
    while ($n -gt 0) {
        $lenBytes.Insert(0, [byte]($n -band 0xFF))
        $n = [int][math]::Floor($n / 256)
    }
    $prefix = [byte](0x80 -bor $lenBytes.Count)
    $lenBytes.Insert(0, $prefix)
    return , ([byte[]]$lenBytes.ToArray())
}

function Encode-DerTlv {
    param(
        [Parameter(Mandatory = $true)][byte]$Tag,
        [AllowEmptyCollection()][byte[]]$Content
    )
    if ($null -eq $Content) {
        $Content = [byte[]]@()
    }
    $lenBytes = Encode-DerLength -Length $Content.Length
    return , (Join-ByteArrays -Parts ([object[]]@([byte[]]@($Tag), $lenBytes, $Content)))
}

function Encode-DerSequence {
    param([AllowEmptyCollection()][byte[]]$Content)
    return , (Encode-DerTlv -Tag 0x30 -Content $Content)
}

function Encode-DerSet {
    param([AllowEmptyCollection()][byte[]]$Content)
    return , (Encode-DerTlv -Tag 0x31 -Content $Content)
}

function Encode-DerOctetString {
    param([AllowEmptyCollection()][byte[]]$Content)
    return , (Encode-DerTlv -Tag 0x04 -Content $Content)
}

function Encode-DerBitString {
    param([Parameter(Mandatory = $true)][byte[]]$Content)
    $body = Join-ByteArrays -Parts ([object[]]@([byte[]]@(0x00), $Content))
    return , (Encode-DerTlv -Tag 0x03 -Content $body)
}

function Encode-DerIntegerUnsigned {
    param([Parameter(Mandatory = $true)][byte[]]$BigEndianBytes)
    $start = 0
    while ($start -lt ($BigEndianBytes.Length - 1) -and $BigEndianBytes[$start] -eq 0x00) {
        $start++
    }
    $sliceLen = $BigEndianBytes.Length - $start
    $trimmed = New-Object byte[] $sliceLen
    [Array]::Copy($BigEndianBytes, $start, $trimmed, 0, $sliceLen)
    if (($trimmed[0] -band 0x80) -ne 0) {
        $trimmed = Join-ByteArrays -Parts ([object[]]@([byte[]]@(0x00), $trimmed))
    }
    return , (Encode-DerTlv -Tag 0x02 -Content $trimmed)
}

function Encode-DerUtf8String {
    param([Parameter(Mandatory = $true)][string]$Text)
    $bytes = [System.Text.Encoding]::UTF8.GetBytes($Text)
    return , (Encode-DerTlv -Tag 0x0C -Content $bytes)
}

function Pad-FixedBigEndian {
    param(
        [Parameter(Mandatory = $true)][byte[]]$Bytes,
        [int]$Size = 32
    )
    if ($Bytes.Length -eq $Size) {
        return , $Bytes
    }
    if ($Bytes.Length -gt $Size) {
        throw "EC coordinate exceeds expected $Size bytes (got $($Bytes.Length))"
    }
    $padded = New-Object byte[] $Size
    [Array]::Copy($Bytes, 0, $padded, $Size - $Bytes.Length, $Bytes.Length)
    return , $padded
}

function Convert-DerToCanonicalPem {
    param(
        [Parameter(Mandatory = $true)][string]$Label,
        [Parameter(Mandatory = $true)][byte[]]$DerBytes
    )
    $b64 = [System.Convert]::ToBase64String($DerBytes)
    $lines = New-Object System.Collections.Generic.List[string]
    $lines.Add("-----BEGIN $Label-----")
    for ($i = 0; $i -lt $b64.Length; $i += 64) {
        $chunkLen = [math]::Min(64, $b64.Length - $i)
        $lines.Add($b64.Substring($i, $chunkLen))
    }
    $lines.Add("-----END $Label-----")
    return (($lines -join "`n") + "`n")
}

function New-EcdsaP256KeyAndCsr {
    param(
        [string]$DomainId = '',
        [string]$AgentId = ''
    )
    $oidEcPublicKey     = [byte[]]@(0x06, 0x07, 0x2A, 0x86, 0x48, 0xCE, 0x3D, 0x02, 0x01)
    $oidPrime256v1      = [byte[]]@(0x06, 0x08, 0x2A, 0x86, 0x48, 0xCE, 0x3D, 0x03, 0x01, 0x07)
    $oidEcdsaWithSha256 = [byte[]]@(0x06, 0x08, 0x2A, 0x86, 0x48, 0xCE, 0x3D, 0x04, 0x03, 0x02)
    $oidCommonName      = [byte[]]@(0x06, 0x03, 0x55, 0x04, 0x03)
    $oidExtReq          = [byte[]]@(0x06, 0x09, 0x2A, 0x86, 0x48, 0x86, 0xF7, 0x0D, 0x01, 0x09, 0x0E)
    $oidSan             = [byte[]]@(0x06, 0x03, 0x55, 0x1D, 0x11)

    $ecdsa = $null
    $params = $null
    try {
        try {
            $ecdsa = [System.Security.Cryptography.ECDsa]::Create([System.Security.Cryptography.ECCurve]::NamedCurves.nistP256)
            $params = $ecdsa.ExportParameters($true)
        } catch {
            if ($null -ne $ecdsa) {
                $ecdsa.Dispose()
                $ecdsa = $null
            }
            $cngParams = New-Object System.Security.Cryptography.CngKeyCreationParameters
            $cngParams.ExportPolicy = [System.Security.Cryptography.CngExportPolicies]::AllowPlaintextExport
            $cngKey = [System.Security.Cryptography.CngKey]::Create([System.Security.Cryptography.CngAlgorithm]::ECDsaP256, $null, $cngParams)
            $ecdsa = New-Object System.Security.Cryptography.ECDsaCng($cngKey)
            $params = $ecdsa.ExportParameters($true)
        }

        $d  = Pad-FixedBigEndian -Bytes ([byte[]]$params.D) -Size 32
        $qx = Pad-FixedBigEndian -Bytes ([byte[]]$params.Q.X) -Size 32
        $qy = Pad-FixedBigEndian -Bytes ([byte[]]$params.Q.Y) -Size 32

        $algId = Encode-DerSequence -Content (Join-ByteArrays -Parts ([object[]]@($oidEcPublicKey, $oidPrime256v1)))
        $pubPoint = Join-ByteArrays -Parts ([object[]]@([byte[]]@(0x04), $qx, $qy))
        $pubBitString = Encode-DerBitString -Content $pubPoint
        $spkiDer = Encode-DerSequence -Content (Join-ByteArrays -Parts ([object[]]@($algId, $pubBitString)))

        $ecPrivKeyDer = Encode-DerSequence -Content (Join-ByteArrays -Parts ([object[]]@(
            [byte[]]@(0x02, 0x01, 0x01),
            (Encode-DerOctetString -Content $d),
            (Encode-DerTlv -Tag 0xA1 -Content $pubBitString)
        )))
        $pkcs8Der = Encode-DerSequence -Content (Join-ByteArrays -Parts ([object[]]@(
            [byte[]]@(0x02, 0x01, 0x00),
            $algId,
            (Encode-DerOctetString -Content $ecPrivKeyDer)
        )))

        $versionDer = [byte[]]@(0x02, 0x01, 0x00)
        if (-not [string]::IsNullOrWhiteSpace($DomainId) -and -not [string]::IsNullOrWhiteSpace($AgentId)) {
            $identityUri = "spiffe://$DomainId/agent/$AgentId"
            $cnRdn = Encode-DerSet -Content (Encode-DerSequence -Content (Join-ByteArrays -Parts ([object[]]@(
                $oidCommonName,
                (Encode-DerUtf8String -Text $identityUri)
            ))))
            $subjectDer = Encode-DerSequence -Content $cnRdn

            $sanUriDer = Encode-DerTlv -Tag 0x86 -Content ([System.Text.Encoding]::ASCII.GetBytes($identityUri))
            $sanValueDer = Encode-DerSequence -Content $sanUriDer
            $sanExtDer = Encode-DerSequence -Content (Join-ByteArrays -Parts ([object[]]@(
                $oidSan,
                (Encode-DerOctetString -Content $sanValueDer)
            )))
            $extReqAttrDer = Encode-DerSequence -Content (Join-ByteArrays -Parts ([object[]]@(
                $oidExtReq,
                (Encode-DerSet -Content (Encode-DerSequence -Content $sanExtDer))
            )))
            $attributesDer = Encode-DerTlv -Tag 0xA0 -Content $extReqAttrDer
        } else {
            $subjectDer = [byte[]]@(0x30, 0x00)
            $attributesDer = [byte[]]@(0xA0, 0x00)
        }

        $criDer = Encode-DerSequence -Content (Join-ByteArrays -Parts ([object[]]@(
            $versionDer,
            $subjectDer,
            $spkiDer,
            $attributesDer
        )))

        $rawSig = [byte[]]$ecdsa.SignData($criDer, [System.Security.Cryptography.HashAlgorithmName]::SHA256)
        if ($rawSig.Length -eq 64) {
            $rBytes = New-Object byte[] 32
            $sBytes = New-Object byte[] 32
            [Array]::Copy($rawSig, 0, $rBytes, 0, 32)
            [Array]::Copy($rawSig, 32, $sBytes, 0, 32)
            $sigDer = Encode-DerSequence -Content (Join-ByteArrays -Parts ([object[]]@(
                (Encode-DerIntegerUnsigned -BigEndianBytes $rBytes),
                (Encode-DerIntegerUnsigned -BigEndianBytes $sBytes)
            )))
        } elseif ($rawSig.Length -gt 8 -and $rawSig[0] -eq 0x30) {
            $sigDer = $rawSig
        } else {
            throw "Unexpected ECDSA P-256 signature length: $($rawSig.Length)"
        }

        $sigAlgDer = Encode-DerSequence -Content $oidEcdsaWithSha256
        $csrDer = Encode-DerSequence -Content (Join-ByteArrays -Parts ([object[]]@(
            $criDer,
            $sigAlgDer,
            (Encode-DerBitString -Content $sigDer)
        )))

        return [pscustomobject]@{
            PrivateKeyPem       = (Convert-DerToCanonicalPem -Label 'PRIVATE KEY' -DerBytes $pkcs8Der)
            CsrPem              = (Convert-DerToCanonicalPem -Label 'CERTIFICATE REQUEST' -DerBytes $csrDer)
            PublicKeySha256     = (Get-Sha256HexBytes -Bytes $spkiDer)
        }
    } finally {
        if ($null -ne $ecdsa) {
            $ecdsa.Dispose()
        }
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

function Test-HasAdoptedControl {
    param([string]$Dir)
    if ([string]::IsNullOrWhiteSpace($Dir)) { return $false }
    return (Test-Path -LiteralPath (Join-Path $Dir '.agent-control-migration.json'))
}

function Test-HasStrictControlMarker {
    param([string]$Dir)
    if ([string]::IsNullOrWhiteSpace($Dir)) { return $false }
    return (Test-Path -LiteralPath (Join-Path $Dir '.strict-control-transport'))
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
    return ((Test-HasAdoptedControl -Dir $Dir) -or (Test-HasStrictControlMarker -Dir $Dir))
}

function Invoke-AssetDownload {
    param(
        [Parameter(Mandatory = $true)][string]$Url,
        [Parameter(Mandatory = $true)][string]$Destination,
        [bool]$RequireHttps
    )
    if ($RequireHttps -and -not $Url.StartsWith('https://', [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "Refusing to download Agent asset over non-HTTPS URL during authenticated enrollment"
    }
    $params = @{
        Uri             = $Url
        OutFile         = $Destination
        UseBasicParsing = $true
        TimeoutSec      = 600
    }
    # Windows PowerShell 5.1 progress rendering can dominate binary downloads.
    $ProgressPreference = 'SilentlyContinue'
    for ($attempt = 1; $attempt -le 3; $attempt++) {
        try {
            Invoke-WebRequest @params | Out-Null
            return
        } catch {
            Remove-FileBestEffort -Path $Destination
            $response = $_.Exception.PSObject.Properties['Response']
            $status = if ($response -and $response.Value) { [int]$response.Value.StatusCode } else { 0 }
            if ($attempt -ge 3 -or ($status -ge 400 -and $status -lt 500 -and $status -notin 408, 429)) {
                throw
            }
            Start-Sleep -Seconds $attempt
        }
    }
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
    $schemaVersion = Get-JsonPropertyValue -Object $manifest -Name 'schema_version'
    $manifestFilename = [string](Get-JsonPropertyValue -Object $manifest -Name 'filename')
    $manifestPlatform = [string](Get-JsonPropertyValue -Object $manifest -Name 'platform')
    $manifestSize = Get-JsonPropertyValue -Object $manifest -Name 'size'
    $manifestSha = [string](Get-JsonPropertyValue -Object $manifest -Name 'sha256')

    if ([int]$schemaVersion -ne 1) {
        throw "Unsupported package manifest schema: $schemaVersion"
    }
    if ($manifestFilename -ne $ExpectedFilename) {
        throw "Package manifest filename mismatch: got '$manifestFilename', expected '$ExpectedFilename'"
    }
    if ($manifestPlatform -ne $ExpectedPlatform) {
        throw "Package manifest platform mismatch: got '$manifestPlatform', expected '$ExpectedPlatform'"
    }
    $expectedSize = [int64]$manifestSize
    if ($expectedSize -le 0) {
        throw "Package manifest size must be positive"
    }
    $expectedSha = $manifestSha.Trim().ToLowerInvariant()
    if ($expectedSha -notmatch '^[0-9a-f]{64}$') {
        throw "Package manifest SHA-256 is invalid"
    }

    $actualSize = (Get-Item -LiteralPath $BinaryPath).Length
    if ($actualSize -ne $expectedSize) {
        throw "Package size mismatch: got $actualSize bytes, expected $expectedSize bytes"
    }
    $stream = [System.IO.File]::OpenRead($BinaryPath)
    try {
        $sha = [System.Security.Cryptography.SHA256]::Create()
        try {
            $actualSha = [BitConverter]::ToString($sha.ComputeHash($stream)).Replace('-', '').ToLowerInvariant()
        } finally {
            $sha.Dispose()
        }
    } finally {
        $stream.Dispose()
    }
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
    if ($LocalScriptDir -and -not $CustomBinaryUrl) {
        foreach ($relative in @($AssetName, "..\panel\public\agent-assets\$AssetName")) {
            $candidate = Join-Path $LocalScriptDir $relative
            if (Test-Path -LiteralPath $candidate -PathType Leaf) {
                $localPath = $candidate
                break
            }
        }
    }
    $destManifestPath = "$DestPath.manifest.json"
    try {
        if ($localPath) {
            Write-Host "[JOIN] Using local Agent binary: $localPath"
            Copy-Item -LiteralPath "$localPath.manifest.json" -Destination $destManifestPath -Force
            Copy-Item -LiteralPath $localPath -Destination $DestPath -Force
        } else {
            if (-not $CustomBinaryUrl) {
                if ($AuthenticatedControl -and $NormalizedMasterUrl -like 'http://*' -and $AssetsRootUrl -notlike 'https://*') {
                    throw "Place the trusted Agent binary ($AssetName) and manifest ($AssetName.manifest.json) beside join-agent.ps1 for HTTP panel enrollment"
                }
                if (-not $AssetsRootUrl) {
                    throw "Missing nre-agent binary source. Re-run with -AssetBaseUrl URL or -BinaryUrl URL."
                }
                $CustomBinaryUrl = "$AssetsRootUrl/$AssetName"
            }
            if (-not $CustomManifestUrl) {
                $CustomManifestUrl = Get-CompanionManifestUrl $CustomBinaryUrl
            }
            Write-Host "[JOIN] Downloading $AssetName ..."
            Invoke-AssetDownload -Url $CustomBinaryUrl -Destination $DestPath -RequireHttps:$AuthenticatedControl
            Invoke-AssetDownload -Url $CustomManifestUrl -Destination $destManifestPath -RequireHttps:$AuthenticatedControl
        }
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

function Read-HttpResponseUtf8Text {
    param([Parameter(Mandatory = $true)][object]$Response)
    $rawStream = Get-JsonPropertyValue -Object $Response -Name 'RawContentStream'
    if ($null -ne $rawStream) {
        if ($rawStream.CanSeek) {
            $rawStream.Position = 0
        }
        $ms = New-Object System.IO.MemoryStream
        try {
            $rawStream.CopyTo($ms)
            return [System.Text.Encoding]::UTF8.GetString($ms.ToArray())
        } finally {
            $ms.Dispose()
        }
    }
    return [string](Get-JsonPropertyValue -Object $Response -Name 'Content')
}

function Load-SecurityAckIfPresent {
    param([Parameter(Mandatory = $true)][string]$RootDataDir)
    $ackFile = Join-Path $RootDataDir 'pki\security\ack.json'
    if (-not (Test-Path -LiteralPath $ackFile -PathType Leaf)) {
        return ''
    }
    Assert-SafeNonSymlinkPath -Path $ackFile -ExpectedKind 'file' -Label 'Stored PKI acknowledgement'
    $raw = ([System.IO.File]::ReadAllText($ackFile, [System.Text.Encoding]::UTF8) -replace '[\r\n]', '').Trim()
    if ($raw -match '(?i)token|secret|private[_-]?key|password') {
        Write-Warning 'Ignoring unsafe local PKI security acknowledgement'
        return ''
    }
    if ($raw.StartsWith('{') -and $raw.EndsWith('}')) {
        return $raw
    }
    return ''
}

function Load-StagedRegistrationIfPresent {
    param(
        [Parameter(Mandatory = $true)][string]$RootDataDir,
        [Parameter(Mandatory = $true)][bool]$ControlTokenPersisted
    )
    $stagedFile = Join-Path $RootDataDir 'pki\identities\agent\pending\response.json'
    if (-not (Test-Path -LiteralPath $stagedFile -PathType Leaf)) {
        return $null
    }
    Assert-SafeNonSymlinkPath -Path $stagedFile -ExpectedKind 'file' -Label 'Stored tunnel registration response'
    Set-RestrictedAcl -Path $stagedFile -Kind 'file'
    $raw = [System.IO.File]::ReadAllText($stagedFile, [System.Text.Encoding]::UTF8)
    if ([string]::IsNullOrWhiteSpace($raw)) {
        return $null
    }
    $parsed = $raw | ConvertFrom-Json
    $stagedAgentId = [string](Get-JsonPropertyValue -Object $parsed -Name 'agent_id')
    $cred = Get-JsonPropertyValue -Object $parsed -Name 'tunnel_credential'
    $sec = Get-JsonPropertyValue -Object $parsed -Name 'security_snapshot'
    $stagedCertId = [string](Get-JsonPropertyValue -Object $cred -Name 'certificate_id')
    $stagedDomainId = [string](Get-JsonPropertyValue -Object $sec -Name 'pki_domain_id')
    if ([string]::IsNullOrWhiteSpace($stagedAgentId) -or [string]::IsNullOrWhiteSpace($stagedCertId) -or [string]::IsNullOrWhiteSpace($stagedDomainId)) {
        throw 'Stored tunnel registration response is incomplete'
    }
    if (-not $ControlTokenPersisted) {
        return $null
    }
    return [pscustomobject]@{
        AgentId  = $stagedAgentId
        DomainId = $stagedDomainId
    }
}

function Load-ActiveRegistrationIfPresent {
    param(
        [Parameter(Mandatory = $true)][string]$RootDataDir,
        [string]$CurrentAgentId,
        [string]$CurrentDomainId,
        [string]$CurrentAgentToken,
        [bool]$ControlTokenPersisted,
        [bool]$ForceReenroll
    )
    $identityRoot = Join-Path $RootDataDir 'pki\identities\agent'
    $activeFile = Join-Path $identityRoot 'active.json'
    if (-not (Test-Path -LiteralPath $activeFile)) {
        return [pscustomobject]@{ Present = $false; ReenrollRequired = $false; AgentId = $CurrentAgentId; DomainId = $CurrentDomainId }
    }
    Assert-SafeNonSymlinkPath -Path $activeFile -ExpectedKind 'file' -Label 'Stored active tunnel credential pointer'
    $active = ([System.IO.File]::ReadAllText($activeFile, [System.Text.Encoding]::UTF8)) | ConvertFrom-Json
    $generation = [string](Get-JsonPropertyValue -Object $active -Name 'generation')
    if ([string]::IsNullOrWhiteSpace($generation) -or $generation -eq '.' -or $generation -eq '..' -or $generation -notmatch '^[A-Za-z0-9._-]+$') {
        throw 'Stored active tunnel credential generation is invalid'
    }
    $manifestPath = Join-Path $identityRoot "generations\$generation\manifest.json"
    if (-not (Test-Path -LiteralPath $manifestPath -PathType Leaf)) {
        throw 'Stored active tunnel credential manifest is unavailable'
    }
    Assert-SafeNonSymlinkPath -Path $manifestPath -ExpectedKind 'file' -Label 'Stored active tunnel credential manifest'
    $manifest = ([System.IO.File]::ReadAllText($manifestPath, [System.Text.Encoding]::UTF8)) | ConvertFrom-Json
    $expectation = Get-JsonPropertyValue -Object $manifest -Name 'expectation'
    $credential = Get-JsonPropertyValue -Object $manifest -Name 'credential'
    $activeAgentId = [string](Get-JsonPropertyValue -Object $expectation -Name 'agent_id')
    $activeDomainId = [string](Get-JsonPropertyValue -Object $manifest -Name 'pki_domain_id')
    $activeCertId = [string](Get-JsonPropertyValue -Object $credential -Name 'certificate_id')
    if ([string]::IsNullOrWhiteSpace($activeAgentId) -or [string]::IsNullOrWhiteSpace($activeDomainId) -or [string]::IsNullOrWhiteSpace($activeCertId)) {
        throw 'Stored active tunnel credential metadata is incomplete'
    }
    if (-not [string]::IsNullOrWhiteSpace($CurrentAgentId) -and $CurrentAgentId -ne $activeAgentId) {
        throw 'Stored active tunnel credential belongs to a different agent'
    }
    if (-not [string]::IsNullOrWhiteSpace($CurrentDomainId) -and $CurrentDomainId -ne $activeDomainId) {
        throw 'Stored active tunnel credential belongs to a different PKI domain'
    }
    if (-not $ControlTokenPersisted -or [string]::IsNullOrWhiteSpace($CurrentAgentToken)) {
        throw 'Stored active tunnel credential requires its durable control token'
    }

    $renewalFile = Join-Path $identityRoot 'renewal.json'
    if (Test-Path -LiteralPath $renewalFile) {
        Assert-SafeNonSymlinkPath -Path $renewalFile -ExpectedKind 'file' -Label 'Stored tunnel credential renewal state'
        Set-RestrictedAcl -Path $renewalFile -Kind 'file'
        $renewal = ([System.IO.File]::ReadAllText($renewalFile, [System.Text.Encoding]::UTF8)) | ConvertFrom-Json
        $reenroll = Get-JsonPropertyValue -Object $renewal -Name 'reenrollment_required'
        if ($reenroll -eq $true) {
            Write-Host '[JOIN] Active tunnel credential requires one-time-token re-enrollment'
            return [pscustomobject]@{ Present = $false; ReenrollRequired = $true; AgentId = $activeAgentId; DomainId = $activeDomainId }
        }
    }
    if ($ForceReenroll) {
        Write-Host '[JOIN] Explicit one-time-token tunnel re-enrollment requested'
        return [pscustomobject]@{ Present = $false; ReenrollRequired = $true; AgentId = $activeAgentId; DomainId = $activeDomainId }
    }
    return [pscustomobject]@{ Present = $true; ReenrollRequired = $false; AgentId = $activeAgentId; DomainId = $activeDomainId }
}

function Prepare-LocalTunnelEnrollment {
    param(
        [Parameter(Mandatory = $true)][string]$RootDataDir,
        [string]$CurrentAgentId,
        [string]$CurrentDomainId,
        [string]$CurrentAgentToken,
        [bool]$ControlTokenPersisted,
        [bool]$ForceReenroll
    )
    Ensure-TunnelPkiDirectoryChain -RootDataDir $RootDataDir
    $identityRoot = Join-Path $RootDataDir 'pki\identities\agent'
    $pendingRoot = Join-Path $identityRoot 'pending'
    Assert-SafeNonSymlinkPath -Path $pendingRoot -ExpectedKind 'directory' -Label 'Stored tunnel enrollment directory'

    $activeState = Load-ActiveRegistrationIfPresent `
        -RootDataDir $RootDataDir `
        -CurrentAgentId $CurrentAgentId `
        -CurrentDomainId $CurrentDomainId `
        -CurrentAgentToken $CurrentAgentToken `
        -ControlTokenPersisted:$ControlTokenPersisted `
        -ForceReenroll:$ForceReenroll

    $resolvedAgentId = $activeState.AgentId
    $resolvedDomainId = $activeState.DomainId

    if ($activeState.Present) {
        return [pscustomobject]@{
            ActivePresent    = $true
            StagedPresent    = $false
            RequestId        = ''
            CsrPem           = ''
            AgentId          = $resolvedAgentId
            DomainId         = $resolvedDomainId
            SecurityAckRaw   = (Load-SecurityAckIfPresent -RootDataDir $RootDataDir)
        }
    }

    $pendingKey = Join-Path $pendingRoot 'private-key.pem'
    $pendingCsr = Join-Path $pendingRoot 'request.csr.pem'
    $pendingJournal = Join-Path $pendingRoot 'request.json'

    if ((Test-Path -LiteralPath $pendingKey -PathType Leaf) -and
        (Test-Path -LiteralPath $pendingCsr -PathType Leaf) -and
        (Test-Path -LiteralPath $pendingJournal -PathType Leaf) -and
        ((Get-Item -LiteralPath $pendingKey).Length -gt 0) -and
        ((Get-Item -LiteralPath $pendingCsr).Length -gt 0) -and
        ((Get-Item -LiteralPath $pendingJournal).Length -gt 0)) {

        foreach ($privDir in @((Join-Path $RootDataDir 'pki'), (Join-Path $RootDataDir 'pki\identities'), $identityRoot, $pendingRoot)) {
            Assert-SafeNonSymlinkPath -Path $privDir -ExpectedKind 'directory' -Label 'Stored tunnel enrollment directory'
            Set-RestrictedAcl -Path $privDir -Kind 'directory'
        }
        foreach ($privFile in @($pendingKey, $pendingCsr, $pendingJournal)) {
            Assert-SafeNonSymlinkPath -Path $privFile -ExpectedKind 'file' -Label 'Stored tunnel enrollment file'
            Set-RestrictedAcl -Path $privFile -Kind 'file'
        }

        $journal = ([System.IO.File]::ReadAllText($pendingJournal, [System.Text.Encoding]::UTF8)) | ConvertFrom-Json
        $reqObj = Get-JsonPropertyValue -Object $journal -Name 'request'
        $reqId = [string](Get-JsonPropertyValue -Object $reqObj -Name 'request_id')
        $journalCsr = [string](Get-JsonPropertyValue -Object $reqObj -Name 'csr_pem')
        $journalAgentId = [string](Get-JsonPropertyValue -Object $journal -Name 'agent_id')
        $journalDomainId = [string](Get-JsonPropertyValue -Object $journal -Name 'pki_domain_id')
        $csrText = [System.IO.File]::ReadAllText($pendingCsr, [System.Text.Encoding]::UTF8)

        if ([string]::IsNullOrWhiteSpace($reqId) -or $reqId -notmatch '^[0-9a-f]{32}$' -or
            [string]::IsNullOrWhiteSpace($csrText) -or
            $csrText.TrimEnd("`r", "`n") -cne $journalCsr.TrimEnd("`r", "`n")) {
            throw 'Stored tunnel enrollment request is incomplete or invalid'
        }

        $staged = Load-StagedRegistrationIfPresent -RootDataDir $RootDataDir -ControlTokenPersisted:$ControlTokenPersisted
        if ($null -ne $staged) {
            return [pscustomobject]@{
                ActivePresent  = $false
                StagedPresent  = $true
                RequestId      = $reqId
                CsrPem         = $csrText
                AgentId        = $staged.AgentId
                DomainId       = $staged.DomainId
                SecurityAckRaw = (Load-SecurityAckIfPresent -RootDataDir $RootDataDir)
            }
        }

        return [pscustomobject]@{
            ActivePresent  = $false
            StagedPresent  = $false
            RequestId      = $reqId
            CsrPem         = $csrText
            AgentId        = $journalAgentId
            DomainId       = $journalDomainId
            SecurityAckRaw = (Load-SecurityAckIfPresent -RootDataDir $RootDataDir)
        }
    }

    if (Test-Path -LiteralPath $pendingRoot) {
        throw 'Stored tunnel enrollment is incomplete; refusing to replace its private key'
    }

    if ((-not [string]::IsNullOrWhiteSpace($resolvedAgentId) -and [string]::IsNullOrWhiteSpace($resolvedDomainId)) -or
        ([string]::IsNullOrWhiteSpace($resolvedAgentId) -and -not [string]::IsNullOrWhiteSpace($resolvedDomainId))) {
        Write-Warning '[JOIN] Ignoring incomplete stable PKI identity; starting fresh enrollment'
        $resolvedAgentId = ''
        $resolvedDomainId = ''
    }

    $pendingSuffix = New-RandomHexToken -ByteCount 8
    $pendingTmp = Join-Path $identityRoot ".pending-$pendingSuffix"
    if (Test-Path -LiteralPath $pendingTmp) {
        throw "Tunnel enrollment staging path already exists: $pendingTmp"
    }

    $published = $false
    try {
        Ensure-RealDirectory -Path $pendingTmp -Private

        $keyMaterial = New-EcdsaP256KeyAndCsr -DomainId $resolvedDomainId -AgentId $resolvedAgentId
        $requestId = New-RandomHexToken -ByteCount 16
        $createdAt = [DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ')

        $requestJson = '{"request_id":' + (ConvertTo-JsonStringLiteral $requestId) +
            ',"kind":"agent","purpose":"client_auth","csr_pem":' + (ConvertTo-JsonStringLiteral $keyMaterial.CsrPem) + '}'
        $fingerprintPayload = '{"storage_identity":"agent","pki_domain_id":' + (ConvertTo-JsonStringLiteral $resolvedDomainId) +
            ',"agent_id":' + (ConvertTo-JsonStringLiteral $resolvedAgentId) +
            ',"request":' + $requestJson + '}'
        $requestFingerprint = Get-Sha256HexBytes -Bytes ([System.Text.Encoding]::UTF8.GetBytes($fingerprintPayload))

        $journalJson = '{"version":1,"storage_identity":"agent","request":' + $requestJson +
            ',"pki_domain_id":' + (ConvertTo-JsonStringLiteral $resolvedDomainId) +
            ',"agent_id":' + (ConvertTo-JsonStringLiteral $resolvedAgentId) +
            ',"request_fingerprint_sha256":' + (ConvertTo-JsonStringLiteral $requestFingerprint) +
            ',"public_key_fingerprint_sha256":' + (ConvertTo-JsonStringLiteral $keyMaterial.PublicKeySha256) +
            ',"created_at":' + (ConvertTo-JsonStringLiteral $createdAt) + '}'

        Write-Utf8NoBomFile -Path (Join-Path $pendingTmp 'private-key.pem') -Content $keyMaterial.PrivateKeyPem -Private
        Write-Utf8NoBomFile -Path (Join-Path $pendingTmp 'request.csr.pem') -Content $keyMaterial.CsrPem -Private
        Write-Utf8NoBomFile -Path (Join-Path $pendingTmp 'request.json') -Content $journalJson -Private

        Ensure-TunnelPkiDirectoryChain -RootDataDir $RootDataDir
        Assert-SafeNonSymlinkPath -Path $pendingRoot -ExpectedKind 'directory' -Label 'Stored tunnel enrollment directory'
        if (Test-Path -LiteralPath $pendingRoot) {
            throw 'Stored tunnel enrollment appeared while preparing a new private key'
        }
        Move-Item -LiteralPath $pendingTmp -Destination $pendingRoot
        $published = $true

        Set-RestrictedAcl -Path $pendingRoot -Kind 'directory'
        Set-RestrictedAcl -Path (Join-Path $pendingRoot 'private-key.pem') -Kind 'file'
        Set-RestrictedAcl -Path (Join-Path $pendingRoot 'request.csr.pem') -Kind 'file'
        Set-RestrictedAcl -Path (Join-Path $pendingRoot 'request.json') -Kind 'file'

        return [pscustomobject]@{
            ActivePresent  = $false
            StagedPresent  = $false
            RequestId      = $requestId
            CsrPem         = $keyMaterial.CsrPem
            AgentId        = $resolvedAgentId
            DomainId       = $resolvedDomainId
            SecurityAckRaw = (Load-SecurityAckIfPresent -RootDataDir $RootDataDir)
        }
    } finally {
        if (-not $published -and (Test-Path -LiteralPath $pendingTmp)) {
            Remove-Item -LiteralPath $pendingTmp -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
}

function Stage-PkiRegistrationResponse {
    param(
        [Parameter(Mandatory = $true)][string]$RawResponseJson,
        [Parameter(Mandatory = $true)][string]$RootDataDir,
        [Parameter(Mandatory = $true)][string]$EnvPath,
        [Parameter(Mandatory = $true)][hashtable]$EnvMap,
        [switch]$RequirePendingDir
    )
    $pkiRaw = Extract-JsonObjectRaw -JsonText $RawResponseJson -Key 'pki'
    if ([string]::IsNullOrWhiteSpace($pkiRaw)) {
        throw 'Registration response is missing PKI material'
    }
    $credRaw = Extract-JsonObjectRaw -JsonText $pkiRaw -Key 'tunnel_credential'
    if ([string]::IsNullOrWhiteSpace($credRaw)) {
        throw 'Registration response is missing tunnel credential'
    }
    $secRaw = Extract-JsonObjectRaw -JsonText $pkiRaw -Key 'security_snapshot'
    if ([string]::IsNullOrWhiteSpace($secRaw)) {
        throw 'Registration response is missing signed security snapshot'
    }

    $pkiObj = $pkiRaw | ConvertFrom-Json
    $credObj = $credRaw | ConvertFrom-Json
    $secObj = $secRaw | ConvertFrom-Json

    $regAgentId = [string](Get-JsonPropertyValue -Object $pkiObj -Name 'agent_id')
    $regAgentToken = [string](Get-JsonPropertyValue -Object $pkiObj -Name 'agent_token')
    $regDomainId = [string](Get-JsonPropertyValue -Object $secObj -Name 'pki_domain_id')
    $certId = [string](Get-JsonPropertyValue -Object $credObj -Name 'certificate_id')

    if ([string]::IsNullOrWhiteSpace($regAgentId) -or [string]::IsNullOrWhiteSpace($regAgentToken) -or
        [string]::IsNullOrWhiteSpace($regDomainId) -or [string]::IsNullOrWhiteSpace($certId)) {
        throw 'Registration response contains incomplete PKI identity metadata'
    }

    $EnvMap['NRE_AGENT_ID'] = $regAgentId
    $EnvMap['NRE_AGENT_TOKEN'] = $regAgentToken
    $EnvMap['NRE_PKI_DOMAIN_ID'] = $regDomainId
    # Persist durable control token before staging public response.json.
    Write-AgentEnv -EnvPath $EnvPath -EnvMap $EnvMap

    $pendingRoot = Join-Path $RootDataDir 'pki\identities\agent\pending'
    if (Test-Path -LiteralPath $pendingRoot -PathType Container) {
        $stagedJson = '{"agent_id":' + (ConvertTo-JsonStringLiteral $regAgentId) +
            ',"tunnel_credential":' + $credRaw +
            ',"security_snapshot":' + $secRaw + '}'
        $responseFile = Join-Path $pendingRoot 'response.json'
        Write-Utf8NoBomFile -Path $responseFile -Content $stagedJson -Private
    } elseif ($RequirePendingDir) {
        throw "Pending tunnel enrollment directory missing while staging registration response: $pendingRoot"
    }

    Write-Host "[JOIN] Registered agent $regAgentId with tunnel certificate $certId"
    return [pscustomobject]@{
        AgentId    = $regAgentId
        AgentToken = $regAgentToken
        DomainId   = $regDomainId
    }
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
        [int]$TimeoutSeconds = 15,
        [switch]$AllowMissing
    )
    $deadline = [DateTime]::UtcNow.AddSeconds($TimeoutSeconds)
    while ([DateTime]::UtcNow -lt $deadline) {
        $svc = Get-Service -Name $Name -ErrorAction SilentlyContinue
        if ($null -eq $svc) {
            if ($AllowMissing) {
                return $true
            }
            return $false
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

function Test-IsNssmManagedService {
    param([Parameter(Mandatory = $true)][string]$Name)
    $regPath = "HKLM:\SYSTEM\CurrentControlSet\Services\$Name"
    try {
        if (-not (Test-Path -LiteralPath $regPath)) {
            return $false
        }
        $props = Get-ItemProperty -LiteralPath $regPath -ErrorAction SilentlyContinue
        $imagePath = [string](Get-JsonPropertyValue -Object $props -Name 'ImagePath')
        if ($imagePath -match '(?i)nssm(\.exe)?\b') {
            return $true
        }
        $paramsPath = Join-Path $regPath 'Parameters'
        if (Test-Path -LiteralPath $paramsPath) {
            $paramProps = Get-ItemProperty -LiteralPath $paramsPath -ErrorAction SilentlyContinue
            $nssmApp = [string](Get-JsonPropertyValue -Object $paramProps -Name 'Application')
            if (-not [string]::IsNullOrWhiteSpace($nssmApp)) {
                return $true
            }
        }
    } catch {
    }
    return $false
}

function Get-InstalledServiceDataDir {
    param([Parameter(Mandatory = $true)][string]$Name)
    $regPath = "HKLM:\SYSTEM\CurrentControlSet\Services\$Name"
    try {
        if (-not (Test-Path -LiteralPath $regPath)) {
            return ''
        }
        $props = Get-ItemProperty -LiteralPath $regPath -ErrorAction SilentlyContinue
        $imagePath = [string](Get-JsonPropertyValue -Object $props -Name 'ImagePath')
        if ([string]::IsNullOrWhiteSpace($imagePath)) {
            return ''
        }
        if ($imagePath -match '--env-file\s+"([^"]+)"') {
            return (Split-Path -Parent $Matches[1])
        }
        if ($imagePath -match '--env-file\s+([^\s]+)') {
            return (Split-Path -Parent $Matches[1])
        }
        if ($imagePath -match '"([^"]+\\bin\\nre-agent\.exe)"') {
            return (Split-Path -Parent (Split-Path -Parent $Matches[1]))
        }
    } catch {
    }
    return ''
}

function Remove-LegacyScheduledTask {
    if (Get-Command Get-ScheduledTask -ErrorAction SilentlyContinue) {
        $task = Get-ScheduledTask -TaskName $ScheduledTaskName -ErrorAction SilentlyContinue
        if ($null -ne $task) {
            try {
                Stop-ScheduledTask -TaskName $ScheduledTaskName -ErrorAction SilentlyContinue
            } catch {
            }
            if (Get-Command Unregister-ScheduledTask -ErrorAction SilentlyContinue) {
                Unregister-ScheduledTask -TaskName $ScheduledTaskName -Confirm:$false -ErrorAction SilentlyContinue
            }
            Write-Host "[SERVICE] Removed legacy Windows Scheduled Task: $ScheduledTaskName"
        }
    } else {
        $prevEap = $ErrorActionPreference
        $ErrorActionPreference = 'Continue'
        try {
            $null = & schtasks.exe /Query /TN $ScheduledTaskName 2>$null
            if ($LASTEXITCODE -eq 0) {
                $null = & schtasks.exe /End /TN $ScheduledTaskName 2>$null
                $null = & schtasks.exe /Delete /TN $ScheduledTaskName /F 2>$null
                Write-Host "[SERVICE] Removed legacy Windows Scheduled Task: $ScheduledTaskName"
            }
        } finally {
            $ErrorActionPreference = $prevEap
        }
    }
}

function Stop-AgentServiceAndWait {
    # The native service allows up to 25 seconds for shutdown. Do not force
    # kill an SCM-managed process that could restart during replacement.
    [void](Invoke-ScCommand -Arguments "stop $ServiceName" -IgnoreError)
    if (-not (Wait-ServiceStatus -Name $ServiceName -DesiredStatus 'Stopped' -TimeoutSeconds 30 -AllowMissing)) {
        throw "Windows Service '$ServiceName' did not stop. Check Administrator permissions and service logs."
    }
}

function Remove-ExistingWindowsService {
    $svc = Get-Service -Name $ServiceName -ErrorAction SilentlyContinue
    if ($null -eq $svc) {
        return
    }
    if ($svc.Status -ne 'Stopped') {
        Stop-AgentServiceAndWait
    }

    $wasNssm = Test-IsNssmManagedService -Name $ServiceName
    $nssmCmd = Get-Command nssm.exe -ErrorAction SilentlyContinue
    if ($wasNssm -and $null -ne $nssmCmd) {
        $prevEap = $ErrorActionPreference
        $ErrorActionPreference = 'Continue'
        try {
            $null = & $nssmCmd.Source remove $ServiceName confirm 2>$null
        } finally {
            $ErrorActionPreference = $prevEap
        }
    } else {
        [void](Invoke-ScCommand -Arguments "delete $ServiceName" -IgnoreError)
    }

    $deadline = [DateTime]::UtcNow.AddSeconds(15)
    while ([DateTime]::UtcNow -lt $deadline) {
        if ($null -eq (Get-Service -Name $ServiceName -ErrorAction SilentlyContinue)) {
            break
        }
        Start-Sleep -Milliseconds 250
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
        Stop-AgentServiceAndWait
    }
    if (-not [string]::IsNullOrWhiteSpace($TargetBinPath)) {
        $normalizedTarget = [System.IO.Path]::GetFullPath($TargetBinPath)
        $stoppedAny = $false
        Get-Process -Name 'nre-agent' -ErrorAction SilentlyContinue | ForEach-Object {
            try {
                if ($_.Path -and ([System.IO.Path]::GetFullPath($_.Path) -ieq $normalizedTarget)) {
                    Stop-Process -Id $_.Id -Force -ErrorAction SilentlyContinue
                    $stoppedAny = $true
                }
            } catch {
            }
        }
        if ($stoppedAny) {
            $deadline = [DateTime]::UtcNow.AddSeconds(5)
            while ([DateTime]::UtcNow -lt $deadline) {
                $stillRunning = @(Get-Process -Name 'nre-agent' -ErrorAction SilentlyContinue | Where-Object {
                    try {
                        $_.Path -and ([System.IO.Path]::GetFullPath($_.Path) -ieq $normalizedTarget)
                    } catch {
                        $false
                    }
                })
                if ($stillRunning.Count -eq 0) {
                    break
                }
                Start-Sleep -Milliseconds 200
            }
        } else {
            Start-Sleep -Milliseconds 300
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
    if (-not (Test-Path -LiteralPath $sourceManifest -PathType Leaf)) {
        throw "Package manifest missing: $sourceManifest"
    }
    $backup = "$DestPath.rollback.$PID"
    $hadBinary = Test-Path -LiteralPath $DestPath -PathType Leaf
    if ($hadBinary) {
        Clear-ReadOnlyAttribute -Path $DestPath
        [IO.File]::Replace($SourcePath, $DestPath, $backup)
    } else {
        [IO.File]::Move($SourcePath, $DestPath)
    }
    try {
        if (Test-Path -LiteralPath $destManifest -PathType Leaf) {
            Clear-ReadOnlyAttribute -Path $destManifest
            [IO.File]::Replace($sourceManifest, $destManifest, "$backup.manifest.json")
        } else {
            [IO.File]::Move($sourceManifest, $destManifest)
        }
    } catch {
        # Never leave the previous manifest paired with the new executable.
        if ($hadBinary) {
            [IO.File]::Replace($backup, $DestPath, $SourcePath)
        } else {
            [IO.File]::Move($DestPath, $SourcePath)
        }
        throw
    }
    Remove-FileBestEffort -Path $backup
    Remove-FileBestEffort -Path "$backup.manifest.json"
}

function Write-AgentLauncher {
    param([Parameter(Mandatory = $true)][string]$LauncherPath)
    # ASCII-only so Windows PowerShell 5.1 can launch from international paths.
    # The executable handles env parsing for both task and service modes.
    $launcherContent = @'
$ErrorActionPreference = 'Stop'
$dataDir = Split-Path -Parent $PSScriptRoot
Set-Location -LiteralPath $dataDir
& (Join-Path $PSScriptRoot 'nre-agent.exe') --env-file (Join-Path $dataDir 'agent.env')
exit $LASTEXITCODE
'@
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

function Install-NativeWindowsService {
    param(
        [Parameter(Mandatory = $true)][string]$BinPath,
        [Parameter(Mandatory = $true)][string]$EnvPath,
        [Parameter(Mandatory = $true)][string]$RootDataDir
    )
    Ensure-RealDirectory -Path (Join-Path $RootDataDir 'logs')

    # Clean up any legacy Scheduled Task so only the native Windows Service runs.
    Remove-LegacyScheduledTask

    $scBinPath = '\"' + $BinPath + '\" --env-file \"' + $EnvPath + '\"'
    $existingSvc = Get-Service -Name $ServiceName -ErrorAction SilentlyContinue
    $configuredInPlace = $false

    if ($null -ne $existingSvc) {
        if ($existingSvc.Status -ne 'Stopped') {
            Stop-AgentServiceAndWait
        }

        if (Test-IsNssmManagedService -Name $ServiceName) {
            Write-Host "[SERVICE] Migrating legacy NSSM service '$ServiceName' to native Windows Service..."
            Remove-ExistingWindowsService
        } else {
            $configRes = Invoke-ScCommand -Arguments "config $ServiceName binPath= `"$scBinPath`" start= auto obj= LocalSystem DisplayName= `"$ServiceDisplayName`"" -IgnoreError
            if ($configRes.ExitCode -eq 0) {
                $configuredInPlace = $true
            } else {
                Remove-ExistingWindowsService
            }
        }
    }

    if (-not $configuredInPlace) {
        [void](Invoke-ScCommand -Arguments "create $ServiceName binPath= `"$scBinPath`" start= auto DisplayName= `"$ServiceDisplayName`"")
    }

    [void](Invoke-ScCommand -Arguments "description $ServiceName `"$ServiceDescription`"" -IgnoreError)
    # Configure SCM automatic recovery for both unexpected crashes and planned self-update restarts.
    [void](Invoke-ScCommand -Arguments "failure $ServiceName reset= 86400 actions= restart/5000/restart/15000/restart/30000")
    [void](Invoke-ScCommand -Arguments "failureflag $ServiceName 1")

    Start-Service -Name $ServiceName
    if (-not (Wait-ServiceStatus -Name $ServiceName -DesiredStatus 'Running' -TimeoutSeconds 15)) {
        $logPath = Join-Path (Join-Path $RootDataDir 'logs') 'agent.log'
        throw "Windows Service '$ServiceName' failed to reach Running state. Inspect logs at: $logPath"
    }

    $logFile = Join-Path (Join-Path $RootDataDir 'logs') 'agent.log'
    Write-Host "[SERVICE] Installed and started native Windows Service: $ServiceName ($ServiceDisplayName)"
    Write-Host "[SERVICE] Logs:    $logFile"
    Write-Host "[SERVICE] Manage:  Get-Service $ServiceName | Restart-Service $ServiceName"
}

function Get-AgentFirewallCopyCommand {
    param([Parameter(Mandatory = $true)][string]$BinPath)
    return "New-NetFirewallRule -DisplayName '${FirewallRulePrefix}Binary' -Direction Inbound -Program `"$BinPath`" -Action Allow -Profile Any"
}

function Remove-AgentFirewallRules {
    param(
        [bool]$IsAdmin,
        [switch]$Quiet
    )
    if (-not $IsAdmin) {
        if (-not $Quiet) {
            Write-Warning "[FIREWALL] Non-administrator mode cannot remove Windows Defender Firewall rules; if '${FirewallRulePrefix}*' rules exist, remove them from an elevated PowerShell: Get-NetFirewallRule | Where-Object { `$_.DisplayName -like '${FirewallRulePrefix}*' } | Remove-NetFirewallRule"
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
        Write-Host "[FIREWALL] Removed NRE-Agent managed firewall rules: $($removed -join ', ')"
    }
    return $removed.ToArray()
}

function Set-AgentFirewallRules {
    param(
        [Parameter(Mandatory = $true)][string]$BinPath,
        [bool]$IsAdmin
    )
    if (-not $IsAdmin) {
        Write-Warning "[FIREWALL] Skipping automatic Windows Defender Firewall configuration (Administrator privileges required)."
        Write-Host "[FIREWALL] Run in an elevated PowerShell to allow inbound traffic to nre-agent:"
        Write-Host "           $(Get-AgentFirewallCopyCommand -BinPath $BinPath)"
        return $false
    }
    if (-not (Get-Command New-NetFirewallRule -ErrorAction SilentlyContinue)) {
        Write-Warning "[FIREWALL] NetSecurity module (New-NetFirewallRule) is unavailable on this host."
        return $false
    }

    # Replace only NRE-Agent-* rules; never touch user-managed or other NRE rules.
    [void](Remove-AgentFirewallRules -IsAdmin:$true -Quiet)

    $binRuleName = "${FirewallRulePrefix}Binary"
    New-NetFirewallRule `
        -DisplayName $binRuleName `
        -Direction Inbound `
        -Program $BinPath `
        -Action Allow `
        -Profile Any `
        -Description 'Allow NRE Go Agent inbound traffic (managed by join-agent.ps1)' | Out-Null

    Write-Host "[FIREWALL] Configured Windows Defender Firewall rule: $binRuleName (program: $BinPath)"
    return $true
}

function Invoke-AgentFirewallStep {
    param(
        [Parameter(Mandatory = $true)][string]$BinPath,
        [bool]$IsAdmin,
        [bool]$Configure,
        [bool]$Skip
    )
    if ($Configure -and $Skip) {
        throw 'Choose only one of -ConfigureFirewall and -SkipFirewall'
    }
    if ($Configure) {
        return (Set-AgentFirewallRules -BinPath $BinPath -IsAdmin:$IsAdmin)
    }
    if ($Skip) {
        Write-Host "[FIREWALL] Skipped Windows Defender Firewall configuration (-SkipFirewall)."
        return $false
    }
    Write-Host "[FIREWALL] No firewall rule was added automatically. Pass -ConfigureFirewall in an Administrator PowerShell or run:"
    Write-Host "           $(Get-AgentFirewallCopyCommand -BinPath $BinPath)"
    return $false
}

function Get-RuntimeModeGuidanceLines {
    param(
        [Parameter(Mandatory = $true)][ValidateSet('service', 'task-admin', 'task-user-fallback', 'task-user', 'foreground')][string]$Mode,
        [Parameter(Mandatory = $true)][string]$BinPath,
        [Parameter(Mandatory = $true)][string]$EnvPath,
        [bool]$FirewallConfigured,
        [bool]$FirewallSkipped
    )
    $lines = New-Object System.Collections.Generic.List[string]
    switch ($Mode) {
        'service' {
            $lines.Add("[MODE] Running as native Windows Service ($ServiceName, LocalSystem): starts automatically at system boot before user sign-in.")
        }
        'task-admin' {
            $lines.Add("[MODE] Running as elevated Scheduled Task ($ScheduledTaskName, SYSTEM AtStartup): starts at boot with Administrator privileges.")
        }
        'task-user-fallback' {
            $lines.Add("[MODE] Fell back from native Windows Service to user-scope Scheduled Task ($ScheduledTaskName) because PowerShell is not running as Administrator.")
            $lines.Add("[MODE] Differences vs Administrator Windows Service:")
            $lines.Add("       - Startup / persistence: starts only after the current user logs on (AtLogOn), not at system boot before sign-in.")
            $lines.Add("       - Privileges: runs with standard (Limited) privileges; binding ports 80/443 or managing SCM services requires Administrator PowerShell.")
            $lines.Add("       - Firewall: standard user sessions cannot add Windows Defender Firewall rules automatically; re-run as Administrator with -InstallService -ConfigureFirewall or run: $(Get-AgentFirewallCopyCommand -BinPath $BinPath)")
        }
        'task-user' {
            $lines.Add("[MODE] Running as user-scope Scheduled Task ($ScheduledTaskName, AtLogOn, Limited privileges).")
            $lines.Add("[MODE] Note: starts only after user sign-in, cannot bind privileged ports or modify Windows Defender Firewall automatically. For boot-time background service and firewall management, re-run as Administrator with -InstallService -ConfigureFirewall.")
        }
        'foreground' {
            $lines.Add("[MODE] Installed without background service registration (manual foreground launch).")
        }
    }
    if ($FirewallConfigured) {
        $lines.Add("[FIREWALL] Inbound traffic allowed via NRE-Agent-* rule (cleaned up automatically on -Uninstall).")
    } elseif ($FirewallSkipped) {
        $lines.Add("[FIREWALL] Firewall configuration was skipped (-SkipFirewall); ensure required service ports are allowed if clients connect remotely.")
    }
    $lines.Add("[OPS] Local diagnostics:")
    $lines.Add("      & `"$BinPath`" --env-file `"$EnvPath`" status")
    $lines.Add("      & `"$BinPath`" --env-file `"$EnvPath`" logs --lines 100")
    $lines.Add("      & `"$BinPath`" --env-file `"$EnvPath`" diagnose")
    return $lines.ToArray()
}

function Write-RuntimeModeGuidance {
    param(
        [Parameter(Mandatory = $true)][ValidateSet('service', 'task-admin', 'task-user-fallback', 'task-user', 'foreground')][string]$Mode,
        [Parameter(Mandatory = $true)][string]$BinPath,
        [Parameter(Mandatory = $true)][string]$EnvPath,
        [bool]$FirewallConfigured,
        [bool]$FirewallSkipped
    )
    foreach ($line in (Get-RuntimeModeGuidanceLines -Mode $Mode -BinPath $BinPath -EnvPath $EnvPath -FirewallConfigured:$FirewallConfigured -FirewallSkipped:$FirewallSkipped)) {
        Write-Host $line
    }
}

function Resolve-ExistingInstallDir {
    param(
        [string]$ExplicitDataDir,
        [bool]$IsAdmin
    )
    if (-not [string]::IsNullOrWhiteSpace($ExplicitDataDir)) {
        return [System.IO.Path]::GetFullPath($ExplicitDataDir)
    }
    $sysDir = Get-DefaultDataDir -PreferSystemScope:$true
    $usrDir = Get-DefaultDataDir -PreferSystemScope:$false
    $candidates = if ($IsAdmin) { @($sysDir, $usrDir) } else { @($usrDir, $sysDir) }
    foreach ($candidate in $candidates) {
        if (-not [string]::IsNullOrWhiteSpace($candidate) -and (Test-Path -LiteralPath (Join-Path $candidate 'agent.env') -PathType Leaf)) {
            return [System.IO.Path]::GetFullPath($candidate)
        }
    }
    $svcDir = Get-InstalledServiceDataDir -Name $ServiceName
    if (-not [string]::IsNullOrWhiteSpace($svcDir) -and (Test-Path -LiteralPath (Join-Path $svcDir 'agent.env') -PathType Leaf)) {
        return [System.IO.Path]::GetFullPath($svcDir)
    }
    return [System.IO.Path]::GetFullPath((Get-DefaultDataDir -PreferSystemScope:$IsAdmin))
}

function Invoke-UpgradeAgent {
    param(
        [bool]$IsAdmin,
        [string]$Arch,
        [string]$Platform,
        [string]$AssetName,
        [string]$ExplicitDataDir,
        [string]$ExplicitMasterUrl,
        [string]$ExplicitAssetBaseUrl,
        [string]$CustomBinaryUrl,
        [string]$CustomManifestUrl,
        [string]$LocalScriptDir,
        [bool]$PreferInstallService,
        [bool]$PreferInstallTask,
        [bool]$EnableFirewall,
        [bool]$DisableFirewall
    )
    $resolvedDataDir = Resolve-ExistingInstallDir -ExplicitDataDir $ExplicitDataDir -IsAdmin:$IsAdmin
    $envPath = Join-Path $resolvedDataDir 'agent.env'
    if (-not (Test-Path -LiteralPath $envPath -PathType Leaf)) {
        throw "Existing NRE Agent configuration not found at $envPath. Run join-agent.ps1 with -RegisterToken to join first, or pass -DataDir."
    }

    $savedEnv = Read-AgentEnv -EnvPath $envPath
    $resolvedMasterUrl = $ExplicitMasterUrl
    if ([string]::IsNullOrWhiteSpace($resolvedMasterUrl) -and $savedEnv.ContainsKey('NRE_MASTER_URL')) {
        $resolvedMasterUrl = $savedEnv['NRE_MASTER_URL']
    }
    if ([string]::IsNullOrWhiteSpace($resolvedMasterUrl)) {
        $resolvedMasterUrl = $DefaultMasterUrl
    }
    if (-not [string]::IsNullOrWhiteSpace($resolvedMasterUrl)) {
        $resolvedMasterUrl = Normalize-MasterUrl $resolvedMasterUrl
        if (-not (Test-ValidMasterUrl $resolvedMasterUrl)) {
            throw "Invalid MasterUrl: $resolvedMasterUrl (expected http://host:port or https://host with optional proxy path)"
        }
    }

    $resolvedAssetBaseUrl = Trim-TrailingSlash $ExplicitAssetBaseUrl
    if ([string]::IsNullOrWhiteSpace($resolvedAssetBaseUrl)) {
        if (-not [string]::IsNullOrWhiteSpace($resolvedMasterUrl)) {
            if (-not [string]::IsNullOrWhiteSpace($DefaultAssetBaseUrl) -and [string]::IsNullOrWhiteSpace($ExplicitMasterUrl) -and $resolvedMasterUrl -eq $DefaultMasterUrl) {
                $resolvedAssetBaseUrl = Trim-TrailingSlash $DefaultAssetBaseUrl
            } else {
                $resolvedAssetBaseUrl = "$resolvedMasterUrl/panel-api/public/agent-assets"
            }
        } elseif (-not [string]::IsNullOrWhiteSpace($DefaultAssetBaseUrl)) {
            $resolvedAssetBaseUrl = Trim-TrailingSlash $DefaultAssetBaseUrl
        }
    }

    $savedCtrlUrl = if ($savedEnv.ContainsKey('NRE_AGENT_CONTROL_URL')) { $savedEnv['NRE_AGENT_CONTROL_URL'] } else { '' }
    $savedCtrlCa = if ($savedEnv.ContainsKey('NRE_AGENT_CONTROL_CA_SHA256')) { $savedEnv['NRE_AGENT_CONTROL_CA_SHA256'] } else { '' }
    $savedCtrlMode = if ($savedEnv.ContainsKey('NRE_CONTROL_TRANSPORT_MODE')) { $savedEnv['NRE_CONTROL_TRANSPORT_MODE'] } else { '' }
    $authControl = Test-UsesAuthenticatedControl -CtrlUrl $savedCtrlUrl -CtrlCaSha256 $savedCtrlCa -CtrlMode $savedCtrlMode -Dir $resolvedDataDir

    $binDir = Join-Path $resolvedDataDir 'bin'
    $binPath = Join-Path $binDir 'nre-agent.exe'
    $binTmpPath = Join-Path $binDir "nre-agent.tmp.$PID.exe"
    $launcherPath = Join-Path $binDir 'run-agent.ps1'

    Ensure-RealDirectory -Path $resolvedDataDir
    Ensure-RealDirectory -Path $binDir
    Remove-FileBestEffort -Path $binTmpPath
    Remove-FileBestEffort -Path "$binTmpPath.manifest.json"

    Write-Host "[UPGRADE] Upgrading NRE Go Agent ($Platform) in $resolvedDataDir"
    Copy-OrDownloadBinary `
        -AssetName $AssetName `
        -ExpectedPlatform $Platform `
        -DestPath $binTmpPath `
        -LocalScriptDir $LocalScriptDir `
        -CustomBinaryUrl $CustomBinaryUrl `
        -CustomManifestUrl $CustomManifestUrl `
        -AssetsRootUrl $resolvedAssetBaseUrl `
        -NormalizedMasterUrl $resolvedMasterUrl `
        -AuthenticatedControl:$authControl

    Stop-ExistingWindowsAgent -TargetBinPath $binPath
    Repair-PrivateTreeAcl -RootDataDir $resolvedDataDir -EnvPath $envPath
    Install-VerifiedBinary -SourcePath $binTmpPath -DestPath $binPath
    Write-AgentLauncher -LauncherPath $launcherPath

    Write-Host "[UPGRADE] Agent binary: $binPath"
    Write-Host "[UPGRADE] Agent env:    $envPath"

    $fwConfigured = $false
    if ($EnableFirewall -or $DisableFirewall) {
        $fwConfigured = Invoke-AgentFirewallStep -BinPath $binPath -IsAdmin:$IsAdmin -Configure:$EnableFirewall -Skip:$DisableFirewall
    }

    $runtimeMode = 'service'
    if ($PreferInstallTask) {
        if ($IsAdmin) {
            Remove-ExistingWindowsService
        }
        Install-ScheduledTaskRuntime -LauncherPath $launcherPath -WorkingDir $resolvedDataDir -IsAdmin:$IsAdmin
        $runtimeMode = if ($IsAdmin) { 'task-admin' } else { 'task-user' }
    } elseif ($IsAdmin) {
        Install-NativeWindowsService -BinPath $binPath -EnvPath $envPath -RootDataDir $resolvedDataDir
        $runtimeMode = 'service'
    } else {
        if ($PreferInstallService) {
            Write-Warning '[UPGRADE] Native Windows Service requires Administrator PowerShell; falling back to user-scope Scheduled Task.'
            $runtimeMode = 'task-user-fallback'
        } else {
            $runtimeMode = 'task-user'
        }
        Install-ScheduledTaskRuntime -LauncherPath $launcherPath -WorkingDir $resolvedDataDir -IsAdmin:$false
    }

    Write-RuntimeModeGuidance -Mode $runtimeMode -BinPath $binPath -EnvPath $envPath -FirewallConfigured:$fwConfigured -FirewallSkipped:$DisableFirewall
    Write-Host "[UPGRADE] Completed verified Windows Agent upgrade ($Platform)."
}

function Invoke-UninstallAgent {
    param(
        [string]$TargetDataDir,
        [Nullable[bool]]$IsAdmin = $null
    )
    $effectiveAdmin = if ($null -ne $IsAdmin) { [bool]$IsAdmin } else { Test-IsAdministrator }
    $resolvedDir = if (-not [string]::IsNullOrWhiteSpace($TargetDataDir)) {
        [System.IO.Path]::GetFullPath($TargetDataDir)
    } else {
        $sysDir = Get-DefaultDataDir -PreferSystemScope:$true
        $usrDir = Get-DefaultDataDir -PreferSystemScope:$false
        if (Test-Path -LiteralPath $sysDir) {
            $sysDir
        } elseif (Test-Path -LiteralPath $usrDir) {
            $usrDir
        } else {
            $svcDir = Get-InstalledServiceDataDir -Name $ServiceName
            if (-not [string]::IsNullOrWhiteSpace($svcDir)) { $svcDir } else { $usrDir }
        }
    }
    $binPath = Join-Path (Join-Path $resolvedDir 'bin') 'nre-agent.exe'
    Stop-ExistingWindowsAgent -TargetBinPath $binPath
    Remove-LegacyScheduledTask
    Remove-ExistingWindowsService
    [void](Remove-AgentFirewallRules -IsAdmin:$effectiveAdmin)

    if (Test-Path -LiteralPath $resolvedDir) {
        Get-ChildItem -LiteralPath $resolvedDir -Recurse -Force -ErrorAction SilentlyContinue | ForEach-Object {
            Clear-ReadOnlyAttribute -Path $_.FullName
        }
        Remove-Item -LiteralPath $resolvedDir -Recurse -Force
    }
    Write-Host "[UNINSTALL] Local Windows agent runtime removed ($resolvedDir). Delete the agent record from the control panel if it is no longer needed."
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
if ($Uninstall -and ($Upgrade -or $Repair -or $InstallService -or $InstallTask -or $ConfigureFirewall -or $SkipFirewall)) {
    throw '-Uninstall cannot be combined with installation or upgrade options'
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
$script:UseSystemScopeAcl = $isAdmin
$arch = Get-WindowsArch
$platform = "windows-$arch"
$assetName = "nre-agent-$platform.exe"
$scriptDir = if (-not [string]::IsNullOrWhiteSpace($PSScriptRoot)) { $PSScriptRoot } else { '' }

if ($Upgrade -or $Repair) {
    Invoke-UpgradeAgent `
        -IsAdmin:$isAdmin `
        -Arch $arch `
        -Platform $platform `
        -AssetName $assetName `
        -ExplicitDataDir $DataDir `
        -ExplicitMasterUrl $MasterUrl `
        -ExplicitAssetBaseUrl $AssetBaseUrl `
        -CustomBinaryUrl $BinaryUrl `
        -CustomManifestUrl $ManifestUrl `
        -LocalScriptDir $scriptDir `
        -PreferInstallService:$InstallService `
        -PreferInstallTask:$InstallTask `
        -EnableFirewall:$ConfigureFirewall `
        -DisableFirewall:$SkipFirewall
    return
}

if ([string]::IsNullOrWhiteSpace($DataDir)) {
    $DataDir = Get-DefaultDataDir -PreferSystemScope:$isAdmin
}
$DataDir = [System.IO.Path]::GetFullPath($DataDir)

$BinDir = Join-Path $DataDir 'bin'
$EnvFile = Join-Path $DataDir 'agent.env'
$BinPath = Join-Path $BinDir 'nre-agent.exe'
$BinTmpPath = Join-Path $BinDir "nre-agent.tmp.$PID.exe"
$LauncherPath = Join-Path $BinDir 'run-agent.ps1'

$agentControlTokenPersisted = -not [string]::IsNullOrWhiteSpace($AgentToken)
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
    $agentControlTokenPersisted = $true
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

$hasAdoptedControl = Test-HasAdoptedControl -Dir $DataDir
$hasStrictMarker = Test-HasStrictControlMarker -Dir $DataDir
if ($hasStrictMarker -and $ControlTransportMode -ne 'strict' -and -not $hasAdoptedControl) {
    throw 'Persisted Agent transport policy requires strict mode'
}

$authenticatedControl = Test-UsesAuthenticatedControl -CtrlUrl $ControlUrl -CtrlCaSha256 $ControlCaSha256 -CtrlMode $ControlTransportMode -Dir $DataDir
if ($authenticatedControl) {
    if ([string]::IsNullOrWhiteSpace($ControlCaSha256) -and -not $hasAdoptedControl) {
        throw 'Trusted Agent enrollment requires -ControlCaSha256'
    }
    if ($FixedRegisterToken) {
        throw 'Trusted Agent enrollment requires a one-time enrollment token (do not combine with -FixedRegisterToken)'
    }
}
if ($FixedRegisterToken -and $ForcePkiReenroll) {
    throw '-FixedRegisterToken cannot be combined with -ForcePkiReenroll'
}

Ensure-RealDirectory -Path $DataDir
Ensure-RealDirectory -Path $BinDir

Remove-FileBestEffort -Path $BinTmpPath
Remove-FileBestEffort -Path "$BinTmpPath.manifest.json"

$pkiActiveRegistrationPresent = $false
$pkiStagedRegistrationPresent = $false
$pkiEnrollmentRequestId = ''
$pkiTunnelCsrPem = ''
$pkiSecurityAckRaw = ''
$binaryReady = $false

if ($authenticatedControl) {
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
    $binaryReady = $true

    # Stop any running SYSTEM service/task before running check-control/enroll-control
    # or modifying PKI files and ACLs under DataDir.
    Stop-ExistingWindowsAgent -TargetBinPath $BinPath

    Ensure-TunnelPkiDirectoryChain -RootDataDir $DataDir
    Assert-SafeNonSymlinkPath -Path (Join-Path $DataDir 'pki\identities\agent\pending') -ExpectedKind 'directory' -Label 'Stored tunnel enrollment directory'
    if (-not $ForcePkiReenroll) {
        $staged = Load-StagedRegistrationIfPresent -RootDataDir $DataDir -ControlTokenPersisted:$agentControlTokenPersisted
        if ($null -ne $staged) {
            $agentId = $staged.AgentId
            $pkiDomainId = $staged.DomainId
            $pkiStagedRegistrationPresent = $true
        }
    }

    if (-not $ForcePkiReenroll -and -not $pkiStagedRegistrationPresent -and -not [string]::IsNullOrWhiteSpace($agentId)) {
        $checkEnv = @{
            NRE_MASTER_URL              = $MasterUrl
            NRE_AGENT_CONTROL_URL       = $ControlUrl
            NRE_AGENT_CONTROL_CA_SHA256 = $ControlCaSha256
            NRE_CONTROL_TRANSPORT_MODE  = $ControlTransportMode
            NRE_DATA_DIR                = $DataDir
            NRE_AGENT_ID                = $agentId
            NRE_AGENT_TOKEN             = $AgentToken
        }
        $checkRes = Invoke-NativeAgentProcess -FilePath $BinTmpPath -Arguments @('check-control') -Environment $checkEnv
        if ($checkRes.ExitCode -eq 0) {
            $pkiActiveRegistrationPresent = $true
        }
    }
    if (-not $pkiActiveRegistrationPresent -and -not $pkiStagedRegistrationPresent -and [string]::IsNullOrWhiteSpace($ControlCaSha256)) {
        Remove-FileBestEffort -Path $BinTmpPath
        Remove-FileBestEffort -Path "$BinTmpPath.manifest.json"
        throw 'Provide the current trusted CA fingerprint (-ControlCaSha256) for Agent recovery'
    }
} elseif (-not $FixedRegisterToken) {
    if (Test-Path -LiteralPath $BinPath -PathType Leaf) {
        Stop-ExistingWindowsAgent -TargetBinPath $BinPath
    }
    $prep = Prepare-LocalTunnelEnrollment `
        -RootDataDir $DataDir `
        -CurrentAgentId $agentId `
        -CurrentDomainId $pkiDomainId `
        -CurrentAgentToken $AgentToken `
        -ControlTokenPersisted:$agentControlTokenPersisted `
        -ForceReenroll:$ForcePkiReenroll

    $pkiActiveRegistrationPresent = $prep.ActivePresent
    $pkiStagedRegistrationPresent = $prep.StagedPresent
    $pkiEnrollmentRequestId = $prep.RequestId
    $pkiTunnelCsrPem = $prep.CsrPem
    $pkiSecurityAckRaw = $prep.SecurityAckRaw
    $agentId = $prep.AgentId
    $pkiDomainId = $prep.DomainId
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

$tagList = @()
if (-not [string]::IsNullOrWhiteSpace($Tags)) {
    $tagList = @($Tags.Split(',') | ForEach-Object { $_.Trim() } | Where-Object { $_ -ne '' })
}
$capList = @($agentCapabilities.Split(',') | ForEach-Object { $_.Trim() } | Where-Object { $_ -ne '' })
if ($capList.Count -eq 0) {
    $capList = @('http_rules', 'l4', 'cert_install')
}

$tagsJson = '[' + (($tagList | ForEach-Object { ConvertTo-JsonStringLiteral $_ }) -join ',') + ']'
$capsJson = '[' + (($capList | ForEach-Object { ConvertTo-JsonStringLiteral $_ }) -join ',') + ']'

$payloadParts = New-Object System.Collections.Generic.List[string]
$payloadParts.Add('"agent_id":' + (ConvertTo-JsonStringLiteral $agentId))
$payloadParts.Add('"name":' + (ConvertTo-JsonStringLiteral $AgentName))
$payloadParts.Add('"agent_url":' + (ConvertTo-JsonStringLiteral $AgentUrl))
$payloadParts.Add('"agent_token":' + (ConvertTo-JsonStringLiteral $AgentToken))
$payloadParts.Add('"version":' + (ConvertTo-JsonStringLiteral $Version))
$payloadParts.Add('"platform":' + (ConvertTo-JsonStringLiteral $platform))
$payloadParts.Add('"tags":' + $tagsJson)
$payloadParts.Add('"capabilities":' + $capsJson)
$payloadParts.Add('"mode":"pull"')
$payloadParts.Add('"pki_enrollment_request_id":' + (ConvertTo-JsonStringLiteral $pkiEnrollmentRequestId))
$payloadParts.Add('"tunnel_csr_pem":' + (ConvertTo-JsonStringLiteral $pkiTunnelCsrPem))
if (-not [string]::IsNullOrWhiteSpace($pkiSecurityAckRaw)) {
    $payloadParts.Add('"pki_security_ack":' + $pkiSecurityAckRaw)
}
$payloadParts.Add('"register_token":' + (ConvertTo-JsonStringLiteral $RegisterToken))
$payloadJson = '{' + ($payloadParts -join ',') + '}'

if ($pkiActiveRegistrationPresent) {
    Write-Host "[JOIN] Reusing active tunnel registration for agent $agentId"
} elseif ($pkiStagedRegistrationPresent) {
    Write-Host "[JOIN] Reusing staged tunnel registration for agent $agentId"
} elseif (-not [string]::IsNullOrWhiteSpace($ControlCaSha256)) {
    $targetDisplay = if ($ControlUrl) { $ControlUrl } else { $MasterUrl }
    Write-Host "[JOIN] Enrolling Go agent with pinned CA at $targetDisplay ..."
    $enrollArgs = @('enroll-control')
    if ($ForcePkiReenroll) {
        $enrollArgs += '--reenroll'
    }
    $enrollEnv = @{
        NRE_MASTER_URL              = $MasterUrl
        NRE_AGENT_CONTROL_URL       = $ControlUrl
        NRE_AGENT_CONTROL_CA_SHA256 = $ControlCaSha256
        NRE_CONTROL_TRANSPORT_MODE  = $ControlTransportMode
        NRE_DATA_DIR                = $DataDir
        NRE_AGENT_ID                = $agentId
        NRE_AGENT_TOKEN             = $AgentToken
    }
    $result = Invoke-NativeAgentProcess -FilePath $BinTmpPath -Arguments $enrollArgs -Environment $enrollEnv -StdinText $payloadJson
    if ($result.ExitCode -ne 0) {
        Remove-FileBestEffort -Path $BinTmpPath
        Remove-FileBestEffort -Path "$BinTmpPath.manifest.json"
        throw "Agent PKI enrollment failed (exit code $($result.ExitCode)): $($result.Stderr.Trim())"
    }
    $stagedResult = Stage-PkiRegistrationResponse -RawResponseJson $result.Stdout -RootDataDir $DataDir -EnvPath $EnvFile -EnvMap $envMap
    $agentId = $stagedResult.AgentId
    $AgentToken = $stagedResult.AgentToken
    $pkiDomainId = $stagedResult.DomainId
} else {
    $registerEndpoint = "$MasterUrl/panel-api/agents/register"
    Write-Host "[JOIN] Registering Go agent to: $registerEndpoint"
    $headers = @{
        'X-Register-Token' = $RegisterToken
        'X-Agent-Token'    = $AgentToken
    }
    $payloadBytes = [System.Text.Encoding]::UTF8.GetBytes($payloadJson)
    $httpResp = Invoke-WebRequest -Method Post -Uri $registerEndpoint -Headers $headers -ContentType 'application/json; charset=utf-8' -Body $payloadBytes -UseBasicParsing
    $rawRespText = Read-HttpResponseUtf8Text -Response $httpResp
    $replyObj = $rawRespText | ConvertFrom-Json
    $agentObj = Get-JsonPropertyValue -Object $replyObj -Name 'agent'
    $registeredAgentId = [string](Get-JsonPropertyValue -Object $agentObj -Name 'id')
    if ([string]::IsNullOrWhiteSpace($registeredAgentId)) {
        $pkiObj = Get-JsonPropertyValue -Object $replyObj -Name 'pki'
        $registeredAgentId = [string](Get-JsonPropertyValue -Object $pkiObj -Name 'agent_id')
    }
    if ([string]::IsNullOrWhiteSpace($registeredAgentId)) {
        throw 'Registered agent id missing from register response'
    }
    if ($FixedRegisterToken) {
        $agentId = $registeredAgentId
        Write-Host "[JOIN] Registered agent $agentId with reusable master token (Relay mTLS not enrolled)"
    } else {
        $stagedResult = Stage-PkiRegistrationResponse -RawResponseJson $rawRespText -RootDataDir $DataDir -EnvPath $EnvFile -EnvMap $envMap -RequirePendingDir
        $agentId = $stagedResult.AgentId
        $AgentToken = $stagedResult.AgentToken
        $pkiDomainId = $stagedResult.DomainId
    }
}

$envMap['NRE_AGENT_ID'] = $agentId
$envMap['NRE_AGENT_TOKEN'] = $AgentToken
$envMap['NRE_PKI_DOMAIN_ID'] = $pkiDomainId
Write-AgentEnv -EnvPath $EnvFile -EnvMap $envMap

if (-not $binaryReady) {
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
}

Write-AgentLauncher -LauncherPath $LauncherPath

Stop-ExistingWindowsAgent -TargetBinPath $BinPath
Install-VerifiedBinary -SourcePath $BinTmpPath -DestPath $BinPath

Write-Host "[JOIN] Agent binary: $BinPath"
Write-Host "[JOIN] Agent env:    $EnvFile"

$firewallConfigured = Invoke-AgentFirewallStep -BinPath $BinPath -IsAdmin:$isAdmin -Configure:$ConfigureFirewall -Skip:$SkipFirewall

$runtimeMode = 'foreground'
if ($InstallTask) {
    if ($isAdmin) {
        Remove-ExistingWindowsService
    }
    Install-ScheduledTaskRuntime -LauncherPath $LauncherPath -WorkingDir $DataDir -IsAdmin:$isAdmin
    $runtimeMode = if ($isAdmin) { 'task-admin' } else { 'task-user' }
} elseif ($InstallService) {
    if ($isAdmin) {
        Install-NativeWindowsService -BinPath $BinPath -EnvPath $EnvFile -RootDataDir $DataDir
        $runtimeMode = 'service'
    } else {
        Write-Warning '[JOIN] Native Windows Service requires Administrator PowerShell; falling back to user-scope Scheduled Task.'
        Install-ScheduledTaskRuntime -LauncherPath $LauncherPath -WorkingDir $DataDir -IsAdmin:$false
        $runtimeMode = 'task-user-fallback'
    }
} else {
    Write-Host "[JOIN] Start command:"
    Write-Host "  & `"$BinPath`" --env-file `"$EnvFile`""
    Write-Host "  (or: powershell.exe -NoProfile -ExecutionPolicy Bypass -File `"$LauncherPath`")"
}

Write-RuntimeModeGuidance -Mode $runtimeMode -BinPath $BinPath -EnvPath $EnvFile -FirewallConfigured:$firewallConfigured -FirewallSkipped:$SkipFirewall
