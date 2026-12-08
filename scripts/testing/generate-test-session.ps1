param(
    [string]$ConfigPath = (Join-Path $PSScriptRoot '..\..\.tools\pinchtab-debug\config.json'),
    [string]$Server = 'http://127.0.0.1:19867',
    [string]$ProfileName = 'session-auth-functional',
    [string]$AgentId = 'functional-agent',
    [string]$Label = 'fixed-local-tests',
    [string]$OutputPath = (Join-Path $PSScriptRoot '..\..\.tools\pinchtab-debug\test-session.env')
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$projectDir = [System.IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\..'))
$binary = Join-Path $projectDir 'bin\windows-amd64\pinchtab.exe'
$configPath = [System.IO.Path]::GetFullPath($ConfigPath)
$outputPath = [System.IO.Path]::GetFullPath($OutputPath)

if (-not (Test-Path -LiteralPath $binary -PathType Leaf)) {
    throw "Generated binary not found: $binary. Run IntelliJ 'BUILD - All Platforms' first."
}
if (-not (Test-Path -LiteralPath $configPath -PathType Leaf)) {
    throw "Local test configuration not found: $configPath"
}

$env:PINCHTAB_CONFIG = $configPath
$env:PINCHTAB_SERVER = $Server

$profilesOut = Join-Path ([System.IO.Path]::GetTempPath()) ("pinchtab-profiles-{0}.json" -f [guid]::NewGuid())
$profilesError = Join-Path ([System.IO.Path]::GetTempPath()) ("pinchtab-profiles-{0}.err" -f [guid]::NewGuid())
try {
    $process = Start-Process -FilePath $binary -ArgumentList @('profiles', '--json') -NoNewWindow -Wait -PassThru -RedirectStandardOutput $profilesOut -RedirectStandardError $profilesError
    if ($process.ExitCode -ne 0) {
        throw "Failed to list profiles from $Server"
    }
    $profilesJson = Get-Content -Raw -LiteralPath $profilesOut
} finally {
    Remove-Item -LiteralPath $profilesOut, $profilesError -Force -ErrorAction SilentlyContinue
}
$profiles = $profilesJson | ConvertFrom-Json
$profile = @($profiles | Where-Object { $_.name -eq $ProfileName })
if ($profile.Count -eq 0) {
    $createProfileOut = Join-Path ([System.IO.Path]::GetTempPath()) ("pinchtab-profile-create-{0}.txt" -f [guid]::NewGuid())
    $createProfileError = Join-Path ([System.IO.Path]::GetTempPath()) ("pinchtab-profile-create-{0}.err" -f [guid]::NewGuid())
    try {
        $process = Start-Process -FilePath $binary -ArgumentList @('profiles', 'create', $ProfileName) -NoNewWindow -Wait -PassThru -RedirectStandardOutput $createProfileOut -RedirectStandardError $createProfileError
        if ($process.ExitCode -ne 0) {
            throw "Failed to create local test profile '$ProfileName'"
        }
        $created = Get-Content -Raw -LiteralPath $createProfileOut
    } finally {
        Remove-Item -LiteralPath $createProfileOut, $createProfileError -Force -ErrorAction SilentlyContinue
    }
    $profileId = (($created -split "`t")[0]).Trim()
} elseif ($profile.Count -eq 1) {
    $profileId = $profile[0].id
} else {
    throw "More than one profile named '$ProfileName' exists; use a unique local test profile name."
}
if ([string]::IsNullOrWhiteSpace($profileId)) {
    throw "Profile '$ProfileName' has no immutable profile ID."
}

$createSessionOut = Join-Path ([System.IO.Path]::GetTempPath()) ("pinchtab-session-create-{0}.json" -f [guid]::NewGuid())
$createSessionError = Join-Path ([System.IO.Path]::GetTempPath()) ("pinchtab-session-create-{0}.err" -f [guid]::NewGuid())
try {
    $process = Start-Process -FilePath $binary -ArgumentList @('session', 'create', '--agent-id', $AgentId, '--profile-id', $profileId, '--label', $Label, '--json') -NoNewWindow -Wait -PassThru -RedirectStandardOutput $createSessionOut -RedirectStandardError $createSessionError
    if ($process.ExitCode -ne 0) {
        throw "Failed to create test session for profile '$profileId'"
    }
    $sessionJson = Get-Content -Raw -LiteralPath $createSessionOut
} finally {
    Remove-Item -LiteralPath $createSessionOut, $createSessionError -Force -ErrorAction SilentlyContinue
}
$session = $sessionJson | ConvertFrom-Json
if ($session.status -ne 'active' -or [string]::IsNullOrWhiteSpace($session.sessionToken)) {
    throw 'PinchTab did not return an active test session token.'
}

$parent = Split-Path -Parent $outputPath
New-Item -ItemType Directory -Force -Path $parent | Out-Null
$content = @(
    '# Generated locally by RUN - Generate Test Session Credential. Do not commit.',
    "PINCHTAB_SESSION=$($session.sessionToken)"
    "PINCHTAB_SESSION_ID=$($session.id)"
    "PINCHTAB_AGENT_ID=$AgentId"
    "PINCHTAB_PROFILE_ID=$profileId"
    "PINCHTAB_SERVER=$Server"
    "PINCHTAB_CONFIG=$configPath"
) -join [Environment]::NewLine
[System.IO.File]::WriteAllText($outputPath, $content + [Environment]::NewLine, [System.Text.UTF8Encoding]::new($false))

Write-Output "Created active local credential $($session.id) for agent $AgentId on $profileId."
Write-Output "Credential written to ignored file: $outputPath"
Write-Output 'Copy PINCHTAB_SESSION from that file into the local MCP environment; never commit the value.'
