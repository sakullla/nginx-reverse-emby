$ErrorActionPreference = 'Stop'
. "$PSScriptRoot\join-agent.ps1" -Help | Out-Null

function Assert-Throws([scriptblock]$Action, [string]$Pattern) {
    try { & $Action } catch {
        if ($_.Exception.Message -notmatch $Pattern) { throw }
        return
    }
    throw "Expected error matching $Pattern"
}

$testDir = Join-Path ([IO.Path]::GetTempPath()) ("nre agent " + [guid]::NewGuid())
$originalArch = $env:PROCESSOR_ARCHITEW6432
try {
    $env:PROCESSOR_ARCHITEW6432 = 'ARM64'
    if ((Get-WindowsArch) -ne 'arm64') { throw 'Wrong native architecture' }
    $env:PROCESSOR_ARCHITEW6432 = 'AMD64'
    if ((Get-WindowsArch) -ne 'amd64') { throw 'Wrong native architecture' }
    $binDir = Join-Path $testDir 'bin'
    [void][IO.Directory]::CreateDirectory($binDir)
    $privatePath = Join-Path $testDir 'agent.env'
    Write-Utf8NoBomFile -Path $privatePath -Content 'NRE_AGENT_NAME=test' -Private
    Write-Utf8NoBomFile -Path $privatePath -Content 'NRE_AGENT_NAME=retry' -Private
    if (-not (Get-Acl -LiteralPath $privatePath).AreAccessRulesProtected) { throw 'Inherited permissions' }
    $asset = 'nre-agent-windows-amd64.exe'
    $source = Join-Path $testDir $asset
    $target = Join-Path $binDir 'agent.tmp.exe'
    [IO.File]::WriteAllText($source, 'MZ-test')
    $manifest = @{
        schema_version = 1
        platform = 'windows-amd64'
        filename = $asset
        size = (Get-Item -LiteralPath $source).Length
        sha256 = Get-Sha256HexBytes -Bytes ([IO.File]::ReadAllBytes($source))
    }
    [IO.File]::WriteAllText("$source.manifest.json", ($manifest | ConvertTo-Json))
    $options = @{
        AssetName = $asset
        ExpectedPlatform = 'windows-amd64'
        LocalScriptDir = $testDir
        DestPath = $target
        AuthenticatedControl = $true
    }
    Copy-OrDownloadBinary @options
    if (-not (Test-Path -LiteralPath $target)) { throw 'Missing verified file' }
    $installed = Join-Path $binDir 'nre-agent.exe'
    [IO.File]::WriteAllText($installed, 'previous')
    [void][IO.Directory]::CreateDirectory("$installed.manifest.json")
    Assert-Throws { Install-VerifiedBinary -SourcePath $target -DestPath $installed } '.'
    if ([IO.File]::ReadAllText($installed) -ne 'previous') { throw 'Binary was not restored' }
    [IO.Directory]::Delete("$installed.manifest.json")
    [IO.File]::WriteAllText("$installed.manifest.json", 'previous')
    Install-VerifiedBinary -SourcePath $target -DestPath $installed
    Verify-BinaryManifest -BinaryPath $installed -ManifestPath "$installed.manifest.json" -ExpectedFilename $asset -ExpectedPlatform 'windows-amd64'
    [IO.File]::WriteAllText($source, 'MZ-fail')
    Assert-Throws { Copy-OrDownloadBinary @options } 'SHA-256 mismatch'
    if (Test-Path -LiteralPath $target) { throw 'Unverified file retained' }

    function Start-Sleep { param($Seconds) }
    $script:attempts = 0
    function Invoke-WebRequest {
        param($Uri, $OutFile, $UseBasicParsing, $TimeoutSec)
        $script:attempts++
        [IO.File]::WriteAllText($OutFile, 'partial')
        if ($script:attempts -lt 3) { throw 'transient' }
        if ($Uri -like '*.manifest.json*') { throw 'manifest unavailable' }
    }
    $options.CustomBinaryUrl = 'https://example.invalid/agent?query=1'
    Assert-Throws { Copy-OrDownloadBinary @options } 'manifest unavailable'
    if ($script:attempts -ne 6 -or (Test-Path -LiteralPath $target) -or
        (Test-Path -LiteralPath "$target.manifest.json")) { throw 'Incorrect download retry or cleanup' }
    $options.CustomBinaryUrl = 'http://example.invalid/agent'
    Assert-Throws { Copy-OrDownloadBinary @options } 'non-HTTPS'

    function Invoke-ScCommand { param($Arguments, [switch]$IgnoreError) }
    function Wait-ServiceStatus { param($Name, $DesiredStatus, $TimeoutSeconds, [switch]$AllowMissing)
        if ($TimeoutSeconds -lt 25) { throw 'Service shutdown window too short' }
        return $false
    }
    Assert-Throws { Stop-AgentServiceAndWait } 'did not stop'
    $launcher = Join-Path $binDir 'run-agent.ps1'
    Write-AgentLauncher -LauncherPath $launcher
    $content = [IO.File]::ReadAllText($launcher)
    [void][scriptblock]::Create($content)
    if ($content -notmatch '--env-file' -or $content.Contains($testDir)) { throw 'Incorrect launcher' }

    # CLI validation: mutually exclusive firewall & uninstall options.
    Assert-Throws { & "$PSScriptRoot\join-agent.ps1" -ConfigureFirewall -SkipFirewall } 'Choose only one of -ConfigureFirewall and -SkipFirewall'
    Assert-Throws { & "$PSScriptRoot\join-agent.ps1" -Uninstall -ConfigureFirewall } '-Uninstall cannot be combined'
    Assert-Throws { & "$PSScriptRoot\join-agent.ps1" -Uninstall -SkipFirewall } '-Uninstall cannot be combined'

    # Firewall management tests with mocked NetSecurity cmdlets.
    $script:mockFirewallRules = New-Object System.Collections.Generic.List[object]
    $script:mockFirewallRules.Add([pscustomobject]@{ Name = 'user-1'; DisplayName = 'User-Custom-Rule' })
    $script:mockFirewallRules.Add([pscustomobject]@{ Name = 'panel-1'; DisplayName = 'NRE-Panel-Binary' })
    $script:mockFirewallRules.Add([pscustomobject]@{ Name = 'agent-old'; DisplayName = 'NRE-Agent-Legacy' })
    $script:newRuleCalls = 0
    $script:removedRuleNames = New-Object System.Collections.Generic.List[string]

    function Get-NetFirewallRule {
        return $script:mockFirewallRules.ToArray()
    }
    function Remove-NetFirewallRule {
        param([string]$Name)
        $script:removedRuleNames.Add($Name)
        for ($i = $script:mockFirewallRules.Count - 1; $i -ge 0; $i--) {
            if ($script:mockFirewallRules[$i].Name -eq $Name) {
                $script:mockFirewallRules.RemoveAt($i)
            }
        }
    }
    function New-NetFirewallRule {
        param(
            [string]$DisplayName,
            [string]$Direction,
            [string]$Program,
            [string]$Action,
            [string]$Profile,
            [string]$Description
        )
        $script:newRuleCalls++
        $rule = [pscustomobject]@{
            Name        = "created-$($script:newRuleCalls)"
            DisplayName = $DisplayName
            Direction   = $Direction
            Program     = $Program
            Action      = $Action
            Profile     = $Profile
            Description = $Description
        }
        $script:mockFirewallRules.Add($rule)
        return $rule
    }

    # SkipFirewall must not add or remove any rule.
    $skipped = Invoke-AgentFirewallStep -BinPath $installed -IsAdmin:$true -Configure:$false -Skip:$true
    if ($skipped -or $script:newRuleCalls -ne 0 -or $script:removedRuleNames.Count -ne 0) {
        throw 'SkipFirewall modified firewall rules unexpectedly'
    }

    # Default (neither flag) must not add or remove any rule.
    $defaultFw = Invoke-AgentFirewallStep -BinPath $installed -IsAdmin:$true -Configure:$false -Skip:$false
    if ($defaultFw -or $script:newRuleCalls -ne 0 -or $script:removedRuleNames.Count -ne 0) {
        throw 'Default firewall step modified firewall rules unexpectedly'
    }

    # Non-admin ConfigureFirewall must safely decline without touching NetSecurity.
    $nonAdminFw = Invoke-AgentFirewallStep -BinPath $installed -IsAdmin:$false -Configure:$true -Skip:$false
    if ($nonAdminFw -or $script:newRuleCalls -ne 0 -or $script:removedRuleNames.Count -ne 0) {
        throw 'Non-admin ConfigureFirewall should not modify firewall rules'
    }

    # Admin ConfigureFirewall must replace only NRE-Agent-* rules and preserve all others.
    $adminFw = Invoke-AgentFirewallStep -BinPath $installed -IsAdmin:$true -Configure:$true -Skip:$false
    if (-not $adminFw -or $script:newRuleCalls -ne 1) {
        throw 'Admin ConfigureFirewall failed to create NRE-Agent-Binary rule'
    }
    $displayNames = @($script:mockFirewallRules | ForEach-Object { $_.DisplayName })
    if ($displayNames -notcontains 'NRE-Agent-Binary') { throw 'Missing NRE-Agent-Binary rule' }
    if ($displayNames -contains 'NRE-Agent-Legacy') { throw 'Stale NRE-Agent-* rule was not cleaned up' }
    if ($displayNames -notcontains 'User-Custom-Rule' -or $displayNames -notcontains 'NRE-Panel-Binary') {
        throw 'Unrelated firewall rules were unexpectedly modified'
    }

    # Non-admin Remove-AgentFirewallRules must not remove rules.
    $removedNonAdmin = @(Remove-AgentFirewallRules -IsAdmin:$false -Quiet)
    if ($removedNonAdmin.Count -ne 0) { throw 'Non-admin removal should not touch rules' }

    # Uninstall cleanup via Invoke-UninstallAgent must remove only NRE-Agent-* rules.
    $uninstallDir = Join-Path $testDir 'uninstall-target'
    [void][IO.Directory]::CreateDirectory((Join-Path $uninstallDir 'bin'))
    function Stop-ExistingWindowsAgent { param($TargetBinPath) }
    function Remove-LegacyScheduledTask { }
    function Remove-ExistingWindowsService { }
    Invoke-UninstallAgent -TargetDataDir $uninstallDir -IsAdmin:$true
    $remainingNames = @($script:mockFirewallRules | ForEach-Object { $_.DisplayName })
    if ($remainingNames -contains 'NRE-Agent-Binary') { throw 'Uninstall failed to remove NRE-Agent-Binary rule' }
    if ($remainingNames -notcontains 'User-Custom-Rule' -or $remainingNames -notcontains 'NRE-Panel-Binary') {
        throw 'Uninstall touched unrelated firewall rules'
    }
    if (Test-Path -LiteralPath $uninstallDir) { throw 'Uninstall failed to remove data directory' }

    # Runtime mode guidance: non-admin Scheduled Task fallback vs Administrator Windows Service.
    $fallbackGuidance = (Get-RuntimeModeGuidanceLines -Mode 'task-user-fallback' -BinPath $installed -EnvPath $privatePath -FirewallConfigured:$false -FirewallSkipped:$false) -join "`n"
    foreach ($expected in @('AtLogOn', 'Limited', 'Administrator', 'New-NetFirewallRule', 'status', 'logs', 'diagnose')) {
        if ($fallbackGuidance -notmatch [regex]::Escape($expected)) {
            throw "Scheduled Task fallback guidance missing expected detail: $expected"
        }
    }
    $serviceGuidance = (Get-RuntimeModeGuidanceLines -Mode 'service' -BinPath $installed -EnvPath $privatePath -FirewallConfigured:$true -FirewallSkipped:$false) -join "`n"
    foreach ($expected in @('LocalSystem', 'NRE-Agent-*', 'status', 'logs', 'diagnose')) {
        if ($serviceGuidance -notmatch [regex]::Escape($expected)) {
            throw "Windows Service guidance missing expected detail: $expected"
        }
    }

    Write-Host 'Windows installer tests passed'
} finally {
    $env:PROCESSOR_ARCHITEW6432 = $originalArch
    [IO.Directory]::Delete($testDir, $true)
}
