# Run in a child scope so "irm ... | iex" leaves the caller's preferences alone.
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    $arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    if ($env:OS -ne 'Windows_NT' -or $arch -ne 'AMD64') {
        throw 'Zinc requires Windows x64.'
    }

    $installDir = if ($env:INSTALL_DIR) {
        [IO.Path]::GetFullPath($env:INSTALL_DIR)
    } else {
        Join-Path $env:LOCALAPPDATA 'Programs\Zinc\bin'
    }
    $releases = 'https://github.com/xlsft/zinc/releases'
    $temp = Join-Path ([IO.Path]::GetTempPath()) ([IO.Path]::GetRandomFileName())
    $null = New-Item -ItemType Directory -Path $temp
    try {
        $sums = Join-Path $temp 'SHA256SUMS'
        Invoke-WebRequest -UseBasicParsing -Uri "$releases/latest/download/SHA256SUMS" -OutFile $sums
        $pattern = '^([0-9a-f]{64})\s+(zinc_([0-9]+\.[0-9]+\.[0-9]+)_windows_amd64\.zip)$'
        $entries = @(Select-String -LiteralPath $sums -Pattern $pattern)
        if ($entries.Count -ne 1) { throw 'Missing or ambiguous Windows checksum.' }
        $fields = $entries[0].Matches[0].Groups
        $expected = $fields[1].Value
        $name = $fields[2].Value
        $version = $fields[3].Value

        # Pin the asset to the version in the checksum file even if latest changes.
        $zip = Join-Path $temp $name
        Invoke-WebRequest -UseBasicParsing -Uri "$releases/download/v$version/$name" -OutFile $zip
        if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $expected) {
            throw 'Zinc archive failed SHA-256 verification.'
        }

        Expand-Archive -LiteralPath $zip -DestinationPath $temp
        $null = [IO.Directory]::CreateDirectory($installDir)
        $target = Join-Path $installDir 'zinc.exe'
        $staged = Join-Path $installDir ([IO.Path]::GetRandomFileName())
        try {
            [IO.File]::Copy((Join-Path $temp 'zinc.exe'), $staged)
            if ([IO.File]::Exists($target)) {
                [IO.File]::Replace($staged, $target, "$staged.bak")
                [IO.File]::Delete("$staged.bak")
            } else {
                [IO.File]::Move($staged, $target)
            }
        } finally {
            [IO.File]::Delete($staged)
        }
    } finally {
        Remove-Item -LiteralPath $temp -Recurse -Force
    }

    if (-not $env:INSTALL_DIR) {
        $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        if (($userPath -split ';') -notcontains $installDir) {
            $newPath = if ($userPath) { "$installDir;$userPath" } else { $installDir }
            [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
        }
    }
    if (($env:Path -split ';') -notcontains $installDir) {
        $env:Path = "$installDir;$env:Path"
    }
    Write-Host "Installed Zinc $version at $target"
}
