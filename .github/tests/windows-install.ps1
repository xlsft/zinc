# Exercise the same Invoke-Expression path as the README on an ephemeral Windows runner.
$ErrorActionPreference = 'Stop'
$installer = Get-Content -Raw -LiteralPath .\install.ps1
$env:INSTALL_DIR = Join-Path $env:RUNNER_TEMP 'Zinc test\bin'
$target = Join-Path $env:INSTALL_DIR 'zinc.exe'
$before = [Environment]::GetEnvironmentVariable('Path', 'User')
$installer | Invoke-Expression
$installer | Invoke-Expression
if ((Get-Command zinc.exe).Source -ne $target) { throw 'Unexpected executable on PATH.' }
if ((zinc.exe --version) -notmatch '^zinc [0-9]+\.[0-9]+\.[0-9]+$') { throw 'Version check failed.' }
if ([Environment]::GetEnvironmentVariable('Path', 'User') -ne $before) { throw 'Changed user PATH for a custom install.' }

$hash = (Get-FileHash -LiteralPath $target).Hash
& {
    function Invoke-WebRequest($Uri, $OutFile, [switch] $UseBasicParsing) {
        if ($Uri -like '*/SHA256SUMS') {
            Set-Content -LiteralPath $OutFile -Value (('0' * 64) + '  zinc_0.0.1_windows_amd64.zip')
        } else {
            Set-Content -LiteralPath $OutFile -Value 'corrupt'
        }
    }
    try {
        $installer | Invoke-Expression
        throw 'Accepted an invalid checksum.'
    } catch {
        if ($_.Exception.Message -notmatch 'failed SHA-256 verification') { throw }
    }
}
if ((Get-FileHash -LiteralPath $target).Hash -ne $hash) { throw 'Replaced a working installation.' }

# Exercise the default destination without touching a developer's actual profile.
if ($env:GITHUB_ACTIONS -eq 'true') {
    $env:INSTALL_DIR = $null
    $env:LOCALAPPDATA = Join-Path $env:RUNNER_TEMP 'Local AppData'
    $bin = Join-Path $env:LOCALAPPDATA 'Programs\Zinc\bin'
    try {
        $installer | Invoke-Expression
        $installer | Invoke-Expression
        $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        foreach ($value in @($userPath, $env:Path)) {
            if (@($value -split ';' | Where-Object { $_ -eq $bin }).Count -ne 1) {
                throw 'The default installation must add its bin directory to PATH exactly once.'
            }
        }
        if ((Get-Command zinc.exe).Source -ne (Join-Path $bin 'zinc.exe')) {
            throw 'The default install is not on the current PATH.'
        }
    } finally {
        [Environment]::SetEnvironmentVariable('Path', $before, 'User')
    }
}
