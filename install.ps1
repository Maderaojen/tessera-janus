# Installs or updates Janus on Windows, for your user only:
#
#   irm https://github.com/Maderaojen/tessera-janus/releases/latest/download/install.ps1 | iex
#
# It downloads one program, checks it against SHA256SUMS of the same release, lets
# it install itself with `janus install`, and adds its folder to your PATH.
#
#   JANUS_VERSION    a version such as 0.5.0, instead of the latest
#   JANUS_BIN_DIR    folder for the commands (default: %USERPROFILE%\.local\bin)
#   JANUS_DATA_DIR   folder for the program (default: %USERPROFILE%\.local\share\janus)
#   JANUS_BASE_URL   only for tests: replaces https://github.com/Maderaojen/tessera-janus/releases
#
# Works in Windows PowerShell 5.1 and PowerShell 7. Everything is in a function
# that the last line calls: a download that was cut off runs nothing. It stops
# with throw, because exit would close the window it was typed in.

function Install-Janus {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue' # drawing progress makes downloads slow in 5.1
  function Stop-Install([string]$Why) { throw "Janus was not installed: $Why" }

  if ($env:OS -ne 'Windows_NT') {
    Stop-Install 'this script is for Windows. On Linux and macOS run: curl -fsSL https://github.com/Maderaojen/tessera-janus/releases/latest/download/install.sh | sh'
  }
  # A 32-bit PowerShell has the real processor in the second variable.
  $processor = $env:PROCESSOR_ARCHITECTURE
  if ($env:PROCESSOR_ARCHITEW6432) { $processor = $env:PROCESSOR_ARCHITEW6432 }
  switch ($processor) {
    'AMD64' { $processor = 'amd64' }
    'ARM64' { $processor = 'arm64' }
    default { Stop-Install "there is no Janus for $processor processors, only for amd64 (x64) and arm64." }
  }

  $folder = $env:JANUS_BIN_DIR
  if (-not $folder) { $folder = Join-Path $env:USERPROFILE '.local\bin' }
  # .NET has a current folder of its own, so it needs the full path.
  $folder = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($folder).TrimEnd('\')

  $base = 'https://github.com/Maderaojen/tessera-janus/releases'
  if ($env:JANUS_BASE_URL) { $base = $env:JANUS_BASE_URL }
  $from = "$base/latest/download"
  if ($env:JANUS_VERSION) { $from = "$base/download/v" + ($env:JANUS_VERSION -replace '^v', '') }
  $name = "janus-windows-$processor.exe"

  # 5.1 may still offer only older versions of TLS, which GitHub refuses.
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

  $temporary = Join-Path ([IO.Path]::GetTempPath()) ('janus-install.' + [Guid]::NewGuid().ToString('N'))
  New-Item -ItemType Directory -Force -Path $temporary | Out-Null
  $before = @{ JANUS_LANG = $env:JANUS_LANG; JANUS_BIN_DIR = $env:JANUS_BIN_DIR }
  try {
    Write-Host "Downloading $name"
    foreach ($file in 'SHA256SUMS', $name) {
      try {
        Invoke-WebRequest -UseBasicParsing -Uri "$from/$file" -OutFile (Join-Path $temporary $file)
      } catch {
        Stop-Install "$from/$file could not be downloaded. $($_.Exception.Message)"
      }
    }

    $wanted = $null
    foreach ($line in [IO.File]::ReadAllLines((Join-Path $temporary 'SHA256SUMS'))) {
      $parts = $line.Trim() -split '\s+', 2
      if ($parts.Count -eq 2 -and $parts[1].TrimStart('*') -ceq $name) { $wanted = $parts[0]; break }
    }
    if (-not $wanted) { Stop-Install "SHA256SUMS does not list $name, so the download cannot be checked." }
    $program = Join-Path $temporary $name
    $got = (Get-FileHash -LiteralPath $program -Algorithm SHA256).Hash
    if ($got -ne $wanted) {
      Stop-Install 'the checksum of the download is wrong. Nothing was changed; try again later.'
    }

    $env:JANUS_LANG = 'en'
    $env:JANUS_BIN_DIR = $folder
    & $program --version | Out-Null
    if ($LASTEXITCODE -ne 0) { Stop-Install 'the downloaded program does not run on this computer.' }
    # It puts itself in place, and refuses to replace what is not its own.
    & $program install
    if ($LASTEXITCODE -ne 0) { Stop-Install 'the reason is above.' }
  } finally {
    $env:JANUS_LANG = $before.JANUS_LANG
    $env:JANUS_BIN_DIR = $before.JANUS_BIN_DIR
    Remove-Item -LiteralPath $temporary -Recurse -Force -ErrorAction SilentlyContinue
  }

  # The registry, because [Environment] would replace %NAMES% in PATH by their values.
  $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
  try {
    $path = [string]$key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
    $there = $path -split ';' | Where-Object { [Environment]::ExpandEnvironmentVariables($_).TrimEnd('\') -eq $folder }
    if (-not $there) {
      $longer = (@($path.TrimEnd(';'), $folder) | Where-Object { $_ }) -join ';'
      $key.SetValue('Path', $longer, [Microsoft.Win32.RegistryValueKind]::ExpandString)
      # Removing a variable that does not exist tells other programs to read PATH again.
      [Environment]::SetEnvironmentVariable('JANUS_PATH_CHANGED', $null, 'User')
      Write-Host "Added $folder to your PATH. Terminals that are open now, apart from this one, have to be opened again."
    }
  } finally {
    $key.Close()
  }
  $here = $env:Path -split ';' | Where-Object { $_.TrimEnd('\') -eq $folder }
  if (-not $here) { $env:Path = $env:Path.TrimEnd(';') + ';' + $folder }

  $first = Get-Command janus -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
  if ($first -and $first.Source -ne (Join-Path $folder 'janus.exe')) {
    Write-Host "Your shell finds another janus first: $($first.Source)"
  }

  Write-Host ''
  Write-Host 'Next: janus add      make a profile for another account'
  Write-Host '      janus --help   everything else'
}

Install-Janus
