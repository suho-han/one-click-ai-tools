#Requires -Version 5.1
<#
.SYNOPSIS
Install oct (one-click-ai-tools) on Windows from GitHub Releases.

.DESCRIPTION
Downloads the matching Windows release archive, verifies its SHA256 checksum
(and Sigstore attestation when gh is available), installs oct.exe to the
install directory, adds it to the user PATH, and optionally runs oct config.

Run without manually downloading anything:
  irm https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.ps1 | iex

Environment variables (matching scripts/install.sh):
  OCT_VERSION                      Release tag or "latest" (default: latest)
  OCT_INSTALL_DIR                  Install directory (default: %USERPROFILE%\.local\bin)
  OCT_INSTALL_SKIP_CHECKSUM=1      Skip SHA256 verification
  OCT_INSTALL_SKIP_ATTESTATION=1   Skip gh attestation verification
  OCT_INSTALL_REQUIRE_ATTESTATION=1 Fail if gh attestation verification is unavailable
  OCT_INSTALL_SKIP_PATH=1          Do not modify the user PATH
  OCT_INSTALL_RUN_CONFIG=0         Do not run oct config
  OCT_INSTALL_DRY_RUN=1            Print the install plan without installing
#>
[CmdletBinding()]
param(
    [string]$Version = $env:OCT_VERSION,
    [string]$InstallDir = $env:OCT_INSTALL_DIR
)

# Run in a child scope so irm | iex does not leak variables, functions, or
# preference changes into the caller's PowerShell session.
& {
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$repo = 'suho-han/one-click-ai-tools'
$binName = 'oct'

function Write-Step([string]$Message) {
    Write-Host "==> $Message"
}

function Write-Note([string]$Message) {
    Write-Host "note: $Message"
}

function Fail([string]$Message) {
    throw "one-click-ai-tools installer: $Message"
}

function Test-Truthy([string]$Value) {
    if (-not $Value) { return $false }
    $v = $Value.Trim().ToLowerInvariant()
    return ($v -eq '1' -or $v -eq 'true' -or $v -eq 'yes')
}

function Test-EnvSetToZero([string]$Name) {
    $value = [Environment]::GetEnvironmentVariable($Name)
    return ($null -ne $value -and $value.Trim() -eq '0')
}

function Normalize-PathEntry([string]$Path) {
    if (-not $Path) { return '' }
    return $Path.Trim().TrimEnd('\', '/')
}

function Test-InteractiveSession() {
    try {
        return ([Environment]::UserInteractive -and -not [Console]::IsInputRedirected -and -not [Console]::IsOutputRedirected)
    } catch {
        return $false
    }
}

$skipChecksum = Test-Truthy $env:OCT_INSTALL_SKIP_CHECKSUM
$requireChecksum = -not (Test-EnvSetToZero 'OCT_INSTALL_REQUIRE_CHECKSUM')
$skipAttestation = Test-Truthy $env:OCT_INSTALL_SKIP_ATTESTATION
$requireAttestation = Test-Truthy $env:OCT_INSTALL_REQUIRE_ATTESTATION
$skipPath = Test-Truthy $env:OCT_INSTALL_SKIP_PATH
$runConfig = -not (Test-EnvSetToZero 'OCT_INSTALL_RUN_CONFIG')
$dryRun = Test-Truthy $env:OCT_INSTALL_DRY_RUN

if (-not $Version) { $Version = 'latest' }
$Version = $Version.Trim()

if (-not $InstallDir) {
    $InstallDir = Join-Path $env:USERPROFILE '.local\bin'
}
$InstallDir = [Environment]::ExpandEnvironmentVariables($InstallDir)
if ($InstallDir.StartsWith('~')) {
    $InstallDir = Join-Path $env:USERPROFILE $InstallDir.Substring(1).TrimStart('\', '/')
}
$InstallDir = [IO.Path]::GetFullPath($InstallDir)

$rawArch = $env:PROCESSOR_ARCHITEW6432
if (-not $rawArch) { $rawArch = $env:PROCESSOR_ARCHITECTURE }
if (-not $rawArch) { Fail 'cannot detect processor architecture' }
switch (($rawArch).ToUpperInvariant()) {
    'AMD64' { $goArch = 'amd64' }
    'ARM64' { $goArch = 'arm64' }
    default { Fail "unsupported architecture: $rawArch" }
}

$asset = "one-click-ai-tools_windows_$goArch.zip"
if ($Version.ToLowerInvariant() -eq 'latest') {
    $releaseBase = "https://github.com/$repo/releases/latest/download"
} else {
    if (-not $Version.StartsWith('v')) { $Version = "v$Version" }
    $releaseBase = "https://github.com/$repo/releases/download/$Version"
}

Write-Host 'one-click-ai-tools installer'
Write-Host "  version:     $Version"
Write-Host "  asset:       $asset"
Write-Host "  install dir: $InstallDir"

if ($dryRun) {
    Write-Host 'Dry run: no files downloaded or installed (OCT_INSTALL_DRY_RUN=1).'
    return
}

try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
} catch {
    # PowerShell 7 does not need the legacy TLS opt-in.
}

function Get-ReleaseFile([string]$Uri, [string]$OutFile) {
    try {
        Invoke-WebRequest -Uri $Uri -OutFile $OutFile -UseBasicParsing -Headers @{ 'User-Agent' = 'oct-installer' }
    } catch {
        Fail "download failed: $Uri ($($_.Exception.Message))"
    }
}

$tempDir = Join-Path ([IO.Path]::GetTempPath()) ('oct-install-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tempDir -Force | Out-Null
try {
    $archivePath = Join-Path $tempDir $asset
    Write-Step "Downloading $asset"
    Get-ReleaseFile "$releaseBase/$asset" $archivePath

    if ($skipChecksum) {
        Write-Note 'Checksum verification skipped (OCT_INSTALL_SKIP_CHECKSUM=1).'
    } else {
        $checksumsPath = Join-Path $tempDir 'checksums.txt'
        try {
            Get-ReleaseFile "$releaseBase/checksums.txt" $checksumsPath
        } catch {
            if ($requireChecksum) { throw }
            Write-Note 'checksums.txt not available; continuing without checksum verification.'
        }
        if (Test-Path -LiteralPath $checksumsPath) {
            $expected = $null
            foreach ($line in (Get-Content -LiteralPath $checksumsPath)) {
                if ($line -match '^([0-9a-fA-F]{64})\s+\*?(.+?)\s*$' -and $Matches[2] -eq $asset) {
                    $expected = $Matches[1].ToLowerInvariant()
                    break
                }
            }
            if (-not $expected) {
                if ($requireChecksum) {
                    Fail "checksum entry not found for $asset (set OCT_INSTALL_REQUIRE_CHECKSUM=0 to bypass)"
                }
                Write-Note "checksum entry not found for $asset; continuing without verification."
            } else {
                Write-Step 'Verifying SHA256 checksum'
                $actual = (Get-FileHash -LiteralPath $archivePath -Algorithm SHA256).Hash.ToLowerInvariant()
                if ($actual -ne $expected) {
                    Fail "checksum mismatch for $asset (expected $expected, got $actual)"
                }
                Write-Host "  checksum: $actual"
            }
        }
    }

    if ($skipAttestation) {
        Write-Note 'Attestation verification skipped (OCT_INSTALL_SKIP_ATTESTATION=1).'
    } elseif (Get-Command gh -ErrorAction SilentlyContinue) {
        # Windows PowerShell 5.1 can treat a redirected native stderr line as
        # terminating under ErrorActionPreference=Stop. Probe with Continue so
        # an older gh without the attestation command falls through cleanly.
        $ghVerifyOk = $false
        $probeErrorAction = $ErrorActionPreference
        try {
            $ErrorActionPreference = 'Continue'
            $ghHelp = (& gh attestation --help 2>&1 | Out-String)
            $ghVerifyOk = ($LASTEXITCODE -eq 0 -and $ghHelp -match '\bverify\b')
        } catch {
            $ghVerifyOk = $false
        } finally {
            $ErrorActionPreference = $probeErrorAction
        }
        if ($ghVerifyOk) {
            Write-Step 'Verifying artifact attestation'
            & gh attestation verify $archivePath -R $repo --digest-alg sha256 2>&1 | Out-Null
            if ($LASTEXITCODE -ne 0) {
                Fail "artifact attestation verification failed for $asset (set OCT_INSTALL_SKIP_ATTESTATION=1 to override)"
            }
            Write-Host '  attestation: verified'
        } elseif ($requireAttestation) {
            Fail "attestation verification required (OCT_INSTALL_REQUIRE_ATTESTATION=1) but gh does not support 'gh attestation verify'"
        } else {
            Write-Note 'Skipping artifact attestation verification (gh CLI does not support attestation verify).'
        }
    } elseif ($requireAttestation) {
        Fail 'attestation verification required (OCT_INSTALL_REQUIRE_ATTESTATION=1) but gh CLI is unavailable'
    } else {
        Write-Note 'Skipping artifact attestation verification (gh CLI not found).'
    }

    Write-Step "Extracting $asset"
    $extractDir = Join-Path $tempDir 'extract'
    Expand-Archive -LiteralPath $archivePath -DestinationPath $extractDir -Force
    $candidates = @(Get-ChildItem -LiteralPath $extractDir -Filter 'oct.exe' -File -Recurse)
    if ($candidates.Count -eq 0) {
        Fail "oct.exe not found inside $asset"
    }
    $sourceExe = $candidates[0].FullName

    Write-Step "Installing oct.exe to $InstallDir"
    if (-not (Test-Path -LiteralPath $InstallDir)) {
        New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    }
    $destExe = Join-Path $InstallDir 'oct.exe'
    $stagingExe = Join-Path $InstallDir ('.oct.exe.' + [Guid]::NewGuid().ToString('N') + '.tmp')
    Copy-Item -LiteralPath $sourceExe -Destination $stagingExe -Force
    try {
        Move-Item -LiteralPath $stagingExe -Destination $destExe -Force
    } catch {
        Remove-Item -LiteralPath $stagingExe -Force -ErrorAction SilentlyContinue
        Fail "could not replace $destExe (is oct currently running?): $($_.Exception.Message)"
    }
} finally {
    Remove-Item -LiteralPath $tempDir -Recurse -Force -ErrorAction SilentlyContinue
}

if ($skipPath) {
    Write-Note 'PATH update skipped (OCT_INSTALL_SKIP_PATH=1).'
} else {
    $normalizedInstall = Normalize-PathEntry $InstallDir
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (-not $userPath) { $userPath = '' }
    $alreadyInUserPath = $false
    foreach ($entry in ($userPath -split ';')) {
        if ((Normalize-PathEntry $entry).Equals($normalizedInstall, [StringComparison]::OrdinalIgnoreCase)) {
            $alreadyInUserPath = $true
            break
        }
    }
    if (-not $alreadyInUserPath) {
        $newUserPath = if ($userPath.Trim()) { "$normalizedInstall;$userPath" } else { $normalizedInstall }
        [Environment]::SetEnvironmentVariable('Path', $newUserPath, 'User')
        Write-Step "Added $normalizedInstall to user PATH"
    } else {
        Write-Host "  user PATH already contains $normalizedInstall"
    }

    $alreadyInProcessPath = $false
    foreach ($entry in ($env:Path -split ';')) {
        if ((Normalize-PathEntry $entry).Equals($normalizedInstall, [StringComparison]::OrdinalIgnoreCase)) {
            $alreadyInProcessPath = $true
            break
        }
    }
    if (-not $alreadyInProcessPath) {
        $env:Path = "$normalizedInstall;$env:Path"
    }
}

Write-Host ''
Write-Step 'Installed'
& $destExe --version
if ($LASTEXITCODE -ne 0) {
    Write-Note "Could not read the installed version from $destExe"
}

if (-not $runConfig) {
    Write-Note 'Configuration skipped (OCT_INSTALL_RUN_CONFIG=0).'
} elseif (Test-InteractiveSession) {
    Write-Step "Running $binName config"
    & $destExe config
    if ($LASTEXITCODE -ne 0) {
        Write-Note "Configuration was not completed. Run '$destExe config' later."
    }
} else {
    Write-Note "Non-interactive session: configuration skipped. Run '$binName config' later."
}

Write-Host "oct installed at $destExe"
}
