$ErrorActionPreference = 'Stop'

# 1. PowerShell AST syntax validation
$scriptPath = (Resolve-Path (Join-Path $PSScriptRoot 'deploy-panel.ps1')).Path
$tokens = $null
$parseErrors = $null
[void][System.Management.Automation.Language.Parser]::ParseFile($scriptPath, [ref]$tokens, [ref]$parseErrors)
if ($parseErrors -and $parseErrors.Count -gt 0) {
    $msg = ($parseErrors | ForEach-Object { $_.ToString() }) -join '; '
    throw "deploy-panel.ps1 parse errors: $msg"
}

# Verify forbidden .NET Framework-only ACL APIs are absent (PS 5.1 + PS 7 cross-version contract)
$rawScript = [System.IO.File]::ReadAllText($scriptPath)
foreach ($forbidden in @(
    '[System.IO.Directory]::GetAccessControl',
    '[System.IO.File]::GetAccessControl',
    '[System.IO.Directory]::SetAccessControl',
    '[System.IO.File]::SetAccessControl'
)) {
    if ($rawScript.Contains($forbidden)) {
        throw "deploy-panel.ps1 must not use .NET Framework-only ACL API: $forbidden"
    }
}

# Dot-source functions using -Help
. $scriptPath -Help | Out-Null

function Assert-Throws([scriptblock]$Action, [string]$Pattern) {
    try { & $Action } catch {
        if ($_.Exception.Message -notmatch $Pattern) {
            throw "Expected error matching '$Pattern', got '$($_.Exception.Message)'"
        }
        return
    }
    throw "Expected error matching '$Pattern' but no error was thrown"
}

function Assert-Equal($Actual, $Expected, [string]$Label) {
    if ($Actual -ne $Expected) {
        throw "$Label mismatch: got '$Actual', expected '$Expected'"
    }
}

$testDir = Join-Path ([System.IO.Path]::GetTempPath()) ("nre panel test " + [guid]::NewGuid().ToString('N'))
$originalArch = $env:PROCESSOR_ARCHITEW6432
$originalProgramData = $env:ProgramData
$originalLocalAppData = $env:LOCALAPPDATA

try {
    [void][System.IO.Directory]::CreateDirectory($testDir)

    # 2. Architecture detection
    $env:PROCESSOR_ARCHITEW6432 = 'ARM64'
    Assert-Equal (Get-WindowsArch) 'arm64' 'ARM64 arch'
    $env:PROCESSOR_ARCHITEW6432 = 'AMD64'
    Assert-Equal (Get-WindowsArch) 'amd64' 'AMD64 arch'

    # 3. Default data dir (Admin -> %ProgramData%\nre-panel, User -> %LOCALAPPDATA%\nre-panel)
    $env:ProgramData = 'C:\ProgramData'
    $env:LOCALAPPDATA = 'C:\Users\demo\AppData\Local'
    Assert-Equal (Get-DefaultPanelDataDir -PreferSystemScope:$true) 'C:\ProgramData\nre-panel' 'Admin DataDir'
    Assert-Equal (Get-DefaultPanelDataDir -PreferSystemScope:$false) 'C:\Users\demo\AppData\Local\nre-panel' 'User DataDir'

    # 4. Listen address / URL helpers
    Assert-Equal (Get-ListenPortFromAddr -Address '0.0.0.0:18080') 18080 'Listen port'
    Assert-Equal (Get-LocalWebUrl -Address '0.0.0.0:18080') 'http://127.0.0.1:18080' 'Local Web URL'
    Assert-Throws { Get-ListenPortFromAddr -Address 'not-valid' } 'Invalid -ListenAddr'

    # 5. Restricted NTFS ACL & panel.env round-trip
    $script:UseSystemScopeAcl = $false
    $dataDir = Join-Path $testDir 'data'
    Ensure-RealDirectory -Path $dataDir -Private
    if (-not (Get-Acl -LiteralPath $dataDir).AreAccessRulesProtected) {
        throw 'DataDir ACL inheritance was not disabled'
    }
    $envPath = Join-Path $dataDir 'panel.env'
    $logPath = Join-Path (Join-Path $dataDir 'logs') 'control-plane.log'
    Write-PanelEnv -EnvPath $envPath -ListenAddrValue '0.0.0.0:8080' -DataDirValue $dataDir -LogPathValue $logPath -PublicUrlValue 'https://panel.example.com'
    if (-not (Get-Acl -LiteralPath $envPath).AreAccessRulesProtected) {
        throw 'panel.env ACL inheritance was not disabled'
    }
    $parsedEnv = Read-PanelEnv -Path $envPath
    Assert-Equal $parsedEnv['NRE_CONTROL_PLANE_ADDR'] '0.0.0.0:8080' 'panel.env addr'
    Assert-Equal $parsedEnv['NRE_CONTROL_PLANE_DATA_DIR'] $dataDir 'panel.env data dir'
    Assert-Equal $parsedEnv['NRE_LOG_FILE'] $logPath 'panel.env log file'
    Assert-Equal $parsedEnv['NRE_PUBLIC_URL'] 'https://panel.example.com' 'panel.env public url'

    # 6. Binary & manifest SHA-256 verification (exe + zip + mismatch rejection + rollback)
    $binDir = Join-Path $dataDir 'bin'
    [void][System.IO.Directory]::CreateDirectory($binDir)
    $asset = 'nre-control-plane-windows-amd64.exe'
    $srcDir = Join-Path $testDir 'src'
    [void][System.IO.Directory]::CreateDirectory($srcDir)
    $srcBin = Join-Path $srcDir $asset
    [System.IO.File]::WriteAllText($srcBin, 'MZ-panel-v1')
    $manifestV1 = @{
        schema_version = 1
        platform       = 'windows-amd64'
        filename       = $asset
        size           = (Get-Item -LiteralPath $srcBin).Length
        sha256         = Get-Sha256HexBytes -Bytes ([System.IO.File]::ReadAllBytes($srcBin))
    }
    [System.IO.File]::WriteAllText("$srcBin.manifest.json", ($manifestV1 | ConvertTo-Json))

    $staged = Join-Path $binDir 'stage-v1.exe'
    Copy-OrDownloadPanelBinary -AssetName $asset -ExpectedPlatform 'windows-amd64' -DestPath $staged -LocalSourcePath $srcBin
    if (-not (Test-Path -LiteralPath $staged -PathType Leaf)) {
        throw 'Staged binary missing after local copy'
    }

    # Test atomic install & rollback on failure
    $installed = Join-Path $binDir 'nre-control-plane.exe'
    [System.IO.File]::WriteAllText($installed, 'previous-panel')
    [void][System.IO.Directory]::CreateDirectory("$installed.manifest.json")
    Assert-Throws { Install-VerifiedBinary -SourcePath $staged -DestPath $installed } '.'
    Assert-Equal ([System.IO.File]::ReadAllText($installed)) 'previous-panel' 'Binary rollback on install failure'
    [System.IO.Directory]::Delete("$installed.manifest.json")
    [System.IO.File]::WriteAllText("$installed.manifest.json", 'old-manifest')
    Install-VerifiedBinary -SourcePath $staged -DestPath $installed
    Verify-BinaryManifest -BinaryPath $installed -ManifestPath "$installed.manifest.json" -ExpectedFilename $asset -ExpectedPlatform 'windows-amd64'

    # Test zip bundle extraction & verification
    $zipPath = Join-Path $srcDir 'nre-control-plane-windows-amd64.zip'
    Compress-Archive -Path @($srcBin, "$srcBin.manifest.json") -DestinationPath $zipPath -Force
    $stagedZip = Join-Path $binDir 'stage-zip.exe'
    Copy-OrDownloadPanelBinary -AssetName $asset -ExpectedPlatform 'windows-amd64' -DestPath $stagedZip -LocalSourcePath $zipPath
    if (-not (Test-Path -LiteralPath $stagedZip -PathType Leaf)) {
        throw 'Zip staged binary missing'
    }
    Remove-FileBestEffort -Path $stagedZip
    Remove-FileBestEffort -Path "$stagedZip.manifest.json"

    # Test SHA-256 mismatch rejection cleans up staged files
    [System.IO.File]::WriteAllText($srcBin, 'MZ-tampered')
    $badStage = Join-Path $binDir 'stage-bad.exe'
    Assert-Throws {
        Copy-OrDownloadPanelBinary -AssetName $asset -ExpectedPlatform 'windows-amd64' -DestPath $badStage -LocalSourcePath $srcBin
    } 'SHA-256 mismatch'
    if ((Test-Path -LiteralPath $badStage) -or (Test-Path -LiteralPath "$badStage.manifest.json")) {
        throw 'Unverified files retained after SHA-256 mismatch'
    }

    # Test non-HTTPS rejection and retry cleanup
    function Start-Sleep { param($Seconds, $Milliseconds) }
    $script:webAttempts = 0
    function Invoke-WebRequest {
        param($Uri, $OutFile, [switch]$UseBasicParsing, $TimeoutSec)
        $script:webAttempts++
        if ($OutFile) { [System.IO.File]::WriteAllText($OutFile, 'partial') }
        throw 'network failed'
    }
    Assert-Throws {
        Copy-OrDownloadPanelBinary -AssetName $asset -ExpectedPlatform 'windows-amd64' -DestPath $badStage -CustomBinaryUrl 'http://insecure.invalid/panel.exe'
    } 'non-HTTPS'
    Assert-Throws {
        Copy-OrDownloadPanelBinary -AssetName $asset -ExpectedPlatform 'windows-amd64' -DestPath $badStage -CustomBinaryUrl 'https://example.invalid/panel.exe'
    } 'Failed to download'
    Assert-Equal $script:webAttempts 3 'Download retry count'
    if (Test-Path -LiteralPath $badStage) { throw 'Partial download retained' }

    # 7. Setup code extraction from log file
    [void][System.IO.Directory]::CreateDirectory((Split-Path -Parent $logPath))
    [System.IO.File]::WriteAllText($logPath, @(
        '2026/12/21 10:00:00 [setup] First-run Setup Mode is active'
        '2026/12/21 10:00:00 [setup] One-time Setup Code: a1b2c3d4e5f60718293a4b5c6d7e8f90'
        '2026/12/21 10:05:00 [setup] One-time Setup Code: f0e1d2c3b4a5968778695a4b3c2d1e0f'
    ) -join "`r`n")
    Assert-Equal (Extract-SetupCodeFromLog -LogPath $logPath) 'f0e1d2c3b4a5968778695a4b3c2d1e0f' 'Latest Setup Code extraction'

    # 8. Launcher script syntax check
    $launcher = Join-Path $binDir 'run-panel.ps1'
    Write-PanelLauncher -LauncherPath $launcher
    $launcherBody = [System.IO.File]::ReadAllText($launcher)
    [void][scriptblock]::Create($launcherBody)
    if ($launcherBody -notmatch '--env-file' -or $launcherBody.Contains($testDir)) {
        throw 'Launcher content invalid'
    }

    # 9. Firewall rule management: only NRE-Panel-* rules created & removed; unrelated rules untouched!
    $script:fakeFirewallRules = New-Object System.Collections.Generic.List[object]
    $script:fakeFirewallRules.Add([pscustomobject]@{ Name = 'user-custom-1'; DisplayName = 'OtherApp-Allow-8080' })

    function Get-Command {
        param([string]$Name, $ErrorAction)
        if ($Name -in @('New-NetFirewallRule', 'Get-NetFirewallRule', 'Remove-NetFirewallRule')) {
            return [pscustomobject]@{ Name = $Name }
        }
        return Microsoft.PowerShell.Core\Get-Command @PSBoundParameters
    }
    function Get-NetFirewallRule {
        param($ErrorAction)
        return $script:fakeFirewallRules.ToArray()
    }
    function New-NetFirewallRule {
        param($DisplayName, $Direction, $Program, $Protocol, $LocalPort, $Action, [Alias('Profile')]$RuleProfile, $Description)
        $script:fakeFirewallRules.Add([pscustomobject]@{
            Name        = 'rule-' + $DisplayName
            DisplayName = $DisplayName
            Direction   = $Direction
            Program     = $Program
            Protocol    = $Protocol
            LocalPort   = $LocalPort
            Action      = $Action
        })
    }
    function Remove-NetFirewallRule {
        param($Name, $ErrorAction)
        for ($i = $script:fakeFirewallRules.Count - 1; $i -ge 0; $i--) {
            if ($script:fakeFirewallRules[$i].Name -eq $Name) {
                $script:fakeFirewallRules.RemoveAt($i)
            }
        }
    }

    # Non-admin firewall call returns false and touches nothing
    $fwNonAdmin = Set-PanelFirewallRules -BinPath $installed -Port 8080 -IsAdmin:$false 3>$null
    Assert-Equal $fwNonAdmin $false 'Non-admin firewall creation should skip'
    Assert-Equal $script:fakeFirewallRules.Count 1 'Non-admin must not alter firewall rules'

    # Admin firewall call creates NRE-Panel-Binary and NRE-Panel-Web-8080
    $fwAdmin = Set-PanelFirewallRules -BinPath $installed -Port 8080 -IsAdmin:$true
    Assert-Equal $fwAdmin $true 'Admin firewall creation'
    $names = @($script:fakeFirewallRules | ForEach-Object { $_.DisplayName })
    if (($names -notcontains 'NRE-Panel-Binary') -or ($names -notcontains 'NRE-Panel-Web-8080') -or ($names -notcontains 'OtherApp-Allow-8080')) {
        throw "Unexpected firewall rules after create: $($names -join ', ')"
    }

    # Uninstall cleanup removes ONLY NRE-Panel-* rules and preserves OtherApp-Allow-8080
    $removed = @(Remove-PanelFirewallRules -IsAdmin:$true)
    Assert-Equal $removed.Count 2 'Removed NRE-Panel firewall rule count'
    $remaining = @($script:fakeFirewallRules | ForEach-Object { $_.DisplayName })
    Assert-Equal $remaining.Count 1 'Remaining unrelated firewall rule count'
    Assert-Equal $remaining[0] 'OtherApp-Allow-8080' 'Unrelated firewall rule preserved'

    # 10. Parameter conflict validation
    Assert-Throws { & $scriptPath -ConfigureFirewall -SkipFirewall } 'Choose only one'
    Assert-Throws { & $scriptPath -InstallService -InstallTask } 'Choose only one'
    Assert-Throws { & $scriptPath -Uninstall -Upgrade } 'cannot be combined'

    # 11. Upgrade preserves data (panel.db, bootstrap.json) & Uninstall preserves/purges data cleanly
    $dbFile = Join-Path $dataDir 'panel.db'
    $bootstrapFile = Join-Path $dataDir 'bootstrap.json'
    [System.IO.File]::WriteAllText($dbFile, 'sqlite-data')
    [System.IO.File]::WriteAllText($bootstrapFile, '{"panel_token":"tok"}')

    # Prepare v2 binary
    [System.IO.File]::WriteAllText($srcBin, 'MZ-panel-v2')
    $manifestV2 = @{
        schema_version = 1
        platform       = 'windows-amd64'
        filename       = $asset
        size           = (Get-Item -LiteralPath $srcBin).Length
        sha256         = Get-Sha256HexBytes -Bytes ([System.IO.File]::ReadAllBytes($srcBin))
    }
    [System.IO.File]::WriteAllText("$srcBin.manifest.json", ($manifestV2 | ConvertTo-Json))

    function Get-Service { param($Name, $ErrorAction) return $null }
    function Invoke-ScCommand { param($Arguments, [switch]$IgnoreError) return [pscustomobject]@{ ExitCode = 0; Stdout = ''; Stderr = '' } }
    function Remove-PanelScheduledTask { }
    function Stop-ExistingPanelProcesses { param($TargetBinPath) }

    Invoke-UpgradePanel `
        -IsAdmin:$false `
        -Arch 'amd64' `
        -Platform 'windows-amd64' `
        -AssetName $asset `
        -ExplicitDataDir $dataDir `
        -LocalSourcePath $srcBin `
        -TargetServiceName 'nre-panel' `
        -SkipStart

    Assert-Equal ([System.IO.File]::ReadAllText($installed)) 'MZ-panel-v2' 'Upgraded binary content'
    Assert-Equal ([System.IO.File]::ReadAllText($dbFile)) 'sqlite-data' 'panel.db preserved across upgrade'
    Assert-Equal ([System.IO.File]::ReadAllText($bootstrapFile)) '{"panel_token":"tok"}' 'bootstrap.json preserved across upgrade'

    # Re-add firewall rule then test Uninstall without -PurgeData (preserves panel.db/bootstrap.json, deletes bin/ and NRE-Panel-* rules)
    [void](Set-PanelFirewallRules -BinPath $installed -Port 8080 -IsAdmin:$true)
    Invoke-UninstallPanel -ExplicitDataDir $dataDir -TargetServiceName 'nre-panel' -IsAdmin:$true
    if (Test-Path -LiteralPath $binDir) { throw 'bin directory should be removed by uninstall' }
    if (-not (Test-Path -LiteralPath $dbFile)) { throw 'panel.db should be preserved when -PurgeData is omitted' }
    Assert-Equal $script:fakeFirewallRules.Count 1 'Uninstall must remove NRE-Panel-* rules while keeping user rules'

    # Uninstall with -PurgeData removes entire DataDir
    Invoke-UninstallPanel -ExplicitDataDir $dataDir -TargetServiceName 'nre-panel' -IsAdmin:$true -PurgeAllData
    if (Test-Path -LiteralPath $dataDir) { throw 'DataDir should be completely deleted with -PurgeData' }

    # 12. Health payload validation (rejects 404 and non-NRE 200 responses)
    Assert-Equal (Test-ValidNreHealthResponse -StatusCode 200 -Body '{"ok":true,"role":"master"}') $true 'Valid NRE master health'
    Assert-Equal (Test-ValidNreHealthResponse -StatusCode 200 -Body '{"ok":true,"role":"master","setup_required":true}') $true 'Valid NRE setup health'
    Assert-Equal (Test-ValidNreHealthResponse -StatusCode 404 -Body '404 Not Found') $false '404 must not be treated as healthy'
    Assert-Equal (Test-ValidNreHealthResponse -StatusCode 200 -Body '{"status":"ok"}') $false 'Unrelated 200 JSON must not be treated as healthy'
    Assert-Equal (Test-ValidNreHealthResponse -StatusCode 200 -Body '{"ok":true,"role":"agent"}') $false 'Non-master role must not be treated as healthy'
    Assert-Equal (Test-ValidNreHealthResponse -StatusCode 500 -Body '{"ok":true,"role":"master"}') $false '500 must not be treated as healthy'

    # 13. Stale sibling binary in $LocalScriptDir is NOT reused during -Upgrade or explicit remote source
    $siblingDir = Join-Path $testDir 'extracted-zip'
    [void][System.IO.Directory]::CreateDirectory($siblingDir)
    $staleBin = Join-Path $siblingDir $asset
    [System.IO.File]::WriteAllText($staleBin, 'MZ-stale-v1')
    $staleManifest = @{
        schema_version = 1
        platform       = 'windows-amd64'
        filename       = $asset
        size           = (Get-Item -LiteralPath $staleBin).Length
        sha256         = Get-Sha256HexBytes -Bytes ([System.IO.File]::ReadAllBytes($staleBin))
    }
    [System.IO.File]::WriteAllText("$staleBin.manifest.json", ($staleManifest | ConvertTo-Json))

    $remoteBinBytes = [System.Text.Encoding]::UTF8.GetBytes('MZ-fresh-remote-v2')
    $remoteManifestJson = (@{
        schema_version = 1
        platform       = 'windows-amd64'
        filename       = $asset
        size           = $remoteBinBytes.Length
        sha256         = Get-Sha256HexBytes -Bytes $remoteBinBytes
    } | ConvertTo-Json)

    $script:downloadedUris = New-Object System.Collections.Generic.List[string]
    function Invoke-WebRequest {
        param($Uri, $OutFile, [switch]$UseBasicParsing, $TimeoutSec)
        $script:downloadedUris.Add([string]$Uri)
        if ([string]$Uri -like '*.manifest.json') {
            [System.IO.File]::WriteAllText($OutFile, $remoteManifestJson)
        } else {
            [System.IO.File]::WriteAllBytes($OutFile, $remoteBinBytes)
        }
    }

    # Initial install without explicit remote source still allows sibling binary
    $stageSibling = Join-Path $testDir 'stage-sibling.exe'
    Copy-OrDownloadPanelBinary -AssetName $asset -ExpectedPlatform 'windows-amd64' -DestPath $stageSibling -ResolvedAssetBaseUrl 'https://releases.example.invalid/v2.0.0' -LocalScriptDir $siblingDir -AllowSiblingBinary:$true
    Assert-Equal ([System.IO.File]::ReadAllText($stageSibling)) 'MZ-stale-v1' 'Initial install uses sibling binary when allowed'
    Assert-Equal $script:downloadedUris.Count 0 'Sibling install should not hit network'
    Remove-FileBestEffort -Path $stageSibling
    Remove-FileBestEffort -Path "$stageSibling.manifest.json"

    # Explicit remote source (-Version / -AssetBaseUrl) or -Upgrade MUST download remotely instead of reusing stale sibling
    $stageRemote = Join-Path $testDir 'stage-remote.exe'
    Copy-OrDownloadPanelBinary -AssetName $asset -ExpectedPlatform 'windows-amd64' -DestPath $stageRemote -ResolvedAssetBaseUrl (Resolve-AssetBaseUrl -ExplicitBaseUrl '' -TagVersion 'v2.0.0') -LocalScriptDir $siblingDir -AllowSiblingBinary:$false
    Assert-Equal ([System.IO.File]::ReadAllText($stageRemote)) 'MZ-fresh-remote-v2' 'Upgrade/explicit remote downloads fresh binary'
    if ($script:downloadedUris.Count -ne 2 -or ($script:downloadedUris[0] -notmatch '/releases/download/v2\.0\.0/')) {
        throw "Expected remote download from v2.0.0 tag, got: $($script:downloadedUris -join ', ')"
    }
    Remove-FileBestEffort -Path $stageRemote
    Remove-FileBestEffort -Path "$stageRemote.manifest.json"

    # Invoke-UpgradePanel defaults AllowSiblingBinary to $false even when sibling exists in $LocalScriptDir
    $script:downloadedUris.Clear()
    $upgradeDir = Join-Path $testDir 'upgrade-remote-check'
    Invoke-UpgradePanel `
        -IsAdmin:$false `
        -Arch 'amd64' `
        -Platform 'windows-amd64' `
        -AssetName $asset `
        -ExplicitDataDir $upgradeDir `
        -ResolvedAssetBaseUrl 'https://mirror.example.invalid/releases/v2.1.0' `
        -LocalScriptDir $siblingDir `
        -TargetServiceName 'nre-panel' `
        -SkipStart
    Assert-Equal ([System.IO.File]::ReadAllText((Join-Path (Join-Path $upgradeDir 'bin') 'nre-control-plane.exe'))) 'MZ-fresh-remote-v2' 'Invoke-UpgradePanel fetched remote binary instead of stale sibling'
    if ($script:downloadedUris.Count -ne 2) { throw 'Invoke-UpgradePanel did not download remote release' }

    # 14. P3: Resolve-ExistingPanelDataDir respects IsAdmin, and non-admin uninstall gates service removal
    $dualSysRoot = Join-Path $testDir 'progdata'
    $dualUsrRoot = Join-Path $testDir 'localappdata'
    $dualSysPanel = Join-Path $dualSysRoot 'nre-panel'
    $dualUsrPanel = Join-Path $dualUsrRoot 'nre-panel'
    [void][System.IO.Directory]::CreateDirectory($dualSysPanel)
    [void][System.IO.Directory]::CreateDirectory($dualUsrPanel)
    $env:ProgramData = $dualSysRoot
    $env:LOCALAPPDATA = $dualUsrRoot
    Assert-Equal (Resolve-ExistingPanelDataDir -ExplicitDataDir '' -IsAdmin:$false) $dualUsrPanel 'Non-admin resolves LOCALAPPDATA before ProgramData'
    Assert-Equal (Resolve-ExistingPanelDataDir -ExplicitDataDir '' -IsAdmin:$true) $dualSysPanel 'Admin resolves ProgramData before LOCALAPPDATA'

    $script:scCalled = $false
    function Get-Service { param($Name, $ErrorAction) return [pscustomobject]@{ Name = $Name; Status = 'Running' } }
    function Invoke-ScCommand { param($Arguments, [switch]$IgnoreError) $script:scCalled = $true; throw 'sc.exe must not be called by non-admin uninstall' }
    [void][System.IO.Directory]::CreateDirectory((Join-Path $dualUsrPanel 'bin'))
    Invoke-UninstallPanel -ExplicitDataDir '' -TargetServiceName 'nre-panel' -IsAdmin:$false 3>$null
    Assert-Equal $script:scCalled $false 'Non-admin uninstall must not call sc.exe to remove system service'
    if (Test-Path -LiteralPath (Join-Path $dualUsrPanel 'bin')) { throw 'Non-admin uninstall should remove user bin dir' }
    if (-not (Test-Path -LiteralPath $dualSysPanel)) { throw 'Non-admin uninstall must not touch ProgramData dir' }

    Write-Host 'Windows deploy-panel.ps1 tests passed'
} finally {
    $env:PROCESSOR_ARCHITEW6432 = $originalArch
    $env:ProgramData = $originalProgramData
    $env:LOCALAPPDATA = $originalLocalAppData
    if (Test-Path -LiteralPath $testDir) {
        [System.IO.Directory]::Delete($testDir, $true)
    }
}
