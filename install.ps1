# Docket installer for Windows: the terminal UI and the desktop app, from a GitHub release.
#
#   irm https://raw.githubusercontent.com/LangerSword/docket/main/install.ps1 | iex
#
# With options, save it first or use a script block:
#   & ([scriptblock]::Create((irm https://raw.githubusercontent.com/LangerSword/docket/main/install.ps1))) -Components tui,desktop
#
# Every download is checked against the release's SHA256SUMS before anything is installed, and
# nothing is written outside -Prefix (and your user PATH, only if you pass -AddToPath).
#
# The docket command itself is Python: install it with `pipx install docket` or `uv tool install docket`.
#
# NOTE: this script has not been run on Windows yet (the author has no Windows machine). install.sh,
# which it mirrors, is tested; treat this one as unverified until a release has been installed with it.
[CmdletBinding()]
param(
    [string]$Version = $env:DOCKET_VERSION,
    [string]$Prefix = $(if ($env:DOCKET_PREFIX) { $env:DOCKET_PREFIX } else { Join-Path $env:LOCALAPPDATA 'Docket' }),
    [ValidateSet('tui', 'desktop')][string[]]$Components = @('tui'),
    [string]$BaseUrl = $env:DOCKET_BASE_URL,
    [string]$Repo = $(if ($env:DOCKET_REPO) { $env:DOCKET_REPO } else { 'LangerSword/docket' }),
    [switch]$AddToPath,
    [switch]$DryRun,
    [switch]$Uninstall
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$bin = Join-Path $Prefix 'bin'

if ($Uninstall) {
    foreach ($name in 'docket-tui.exe', 'docket-desktop.exe') {
        $file = Join-Path $bin $name
        if (Test-Path $file) {
            if ($DryRun) { Write-Host "would remove $file" } else { Remove-Item $file -Force; Write-Host "removed $file" }
        }
    }
    return
}

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { 'amd64' }
    'ARM64' { 'arm64' }
    default { throw "unsupported CPU: $($env:PROCESSOR_ARCHITECTURE)" }
}

if (-not $Version) {
    if ($BaseUrl) { throw '-BaseUrl needs -Version too' }
    $latest = Invoke-RestMethod "https://api.github.com/repos/$Repo/releases/latest"
    $Version = $latest.tag_name
}
$Version = $Version.TrimStart('v')
if ($Version -notmatch '^[0-9A-Za-z.+-]+$') { throw "odd version: $Version" }

if (-not $BaseUrl) {
    $BaseUrl = "https://github.com/$Repo/releases/download/v$Version"
} elseif ($BaseUrl -notmatch '^(https://|file://|http://(127\.0\.0\.1|localhost|\[::1\]))') {
    throw '-BaseUrl must be https (http is allowed only to localhost)'
}
$BaseUrl = $BaseUrl.TrimEnd('/')

# The desktop app is published for 64-bit Intel and AMD only.
$plan = @()
foreach ($c in $Components) {
    $a = if ($c -eq 'desktop') { 'amd64' } else { $arch }
    if ($c -eq 'desktop' -and $arch -ne 'amd64') { throw 'the desktop app is not published for ARM64 Windows yet; use -Components tui' }
    $plan += [pscustomobject]@{ Component = $c; Name = "docket-$c`_$Version`_windows_$a"; Exe = "docket-$c.exe" }
}

Write-Host "docket $Version for windows/$arch, into $bin"
if ($DryRun) {
    Write-Host "would download from ${BaseUrl}:"
    foreach ($p in $plan) { Write-Host "  $($p.Name).zip" }
    Write-Host '  SHA256SUMS'
    return
}

$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("docket-install-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    Invoke-WebRequest "$BaseUrl/SHA256SUMS" -OutFile (Join-Path $tmp 'SHA256SUMS') -UseBasicParsing
    $sums = Get-Content (Join-Path $tmp 'SHA256SUMS')
    New-Item -ItemType Directory -Force -Path $bin | Out-Null
    foreach ($p in $plan) {
        $zip = Join-Path $tmp "$($p.Name).zip"
        Invoke-WebRequest "$BaseUrl/$($p.Name).zip" -OutFile $zip -UseBasicParsing
        $line = $sums | Where-Object { $_ -match "^[0-9a-fA-F]{64}\s+$([regex]::Escape($p.Name)).zip$" } | Select-Object -First 1
        if (-not $line) { throw "$($p.Name).zip is not listed in SHA256SUMS" }
        $want = ($line -split '\s+')[0].ToLower()
        $got = (Get-FileHash $zip -Algorithm SHA256).Hash.ToLower()
        if ($want -ne $got) { throw "checksum mismatch for $($p.Name).zip (wanted $want, got $got); nothing was installed" }
        Write-Host "  verified $($p.Name).zip"
        Expand-Archive -Path $zip -DestinationPath $tmp -Force
        Copy-Item (Join-Path $tmp "$($p.Name)\$($p.Exe)") (Join-Path $bin $p.Exe) -Force
    }
} finally {
    Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
}

Write-Host ''
Write-Host 'installed:'
foreach ($p in $plan) {
    $exe = Join-Path $bin $p.Exe
    Write-Host "  $exe   $(& $exe --version 2>$null | Select-Object -First 1)"
}

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $bin) {
    if ($AddToPath) {
        [Environment]::SetEnvironmentVariable('Path', "$userPath;$bin", 'User')
        Write-Host "added $bin to your user PATH; open a new terminal"
    } else {
        Write-Host ''
        Write-Host "$bin is not on your PATH. Add it for this session:"
        Write-Host "  `$env:Path += ';$bin'"
        Write-Host 'or run this installer again with -AddToPath.'
    }
}
