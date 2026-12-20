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
    Write-Host 'Windows installer tests passed'
} finally {
    $env:PROCESSOR_ARCHITEW6432 = $originalArch
    [IO.Directory]::Delete($testDir, $true)
}
