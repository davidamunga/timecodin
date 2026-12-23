# Connects this computer to TimeCodin. In PowerShell:
#
#   irm @ORIGIN@/install.ps1 | iex
#
# It gets the newest release from GitHub and checks it, puts the program in
# .timecodin\bin in your user folder, adds the extension to VS Code, Cursor,
# Windsurf and VSCodium if you have them, and signs this computer in through
# your browser. It doesn't need an administrator. Set $env:TIMECODIN_NO_EDITOR
# to 1 first to leave your editors alone.
#
# To keep everything on this computer, without an account anywhere:
#
#   $env:TIMECODIN_LOCAL = 1; irm @ORIGIN@/install.ps1 | iex
#
# That starts TimeCodin here instead of signing in, and opens it to set it up.

function Install-TimeCodin {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue' # drawing it makes downloads slow
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
  $server = '@ORIGIN@'
  $repo = '@REPO@'
  $releases = "https://github.com/$repo/releases"
  $tmp = Join-Path ([IO.Path]::GetTempPath()) ('timecodin-' + [Guid]::NewGuid())
  New-Item -ItemType Directory -Path $tmp | Out-Null
  try {
    # The newest release's page redirects to one that ends in its tag.
    $ask = [Net.WebRequest]::Create("$releases/latest")
    $ask.AllowAutoRedirect = $false
    $answer = $ask.GetResponse()
    $tag = ([string]$answer.Headers['Location'] -split '/')[-1]
    $answer.Close()
    if ($tag -notmatch '^v[0-9]') { throw "could not find the newest release at $releases" }
    Write-Host "Getting TimeCodin $tag..."
    $sums = Join-Path $tmp 'SHA256SUMS'
    Invoke-WebRequest -UseBasicParsing "$releases/download/$tag/SHA256SUMS" -OutFile $sums
    $known = @{}
    foreach ($line in Get-Content $sums) {
      $hash, $name = $line -split '\s+\*?', 2
      if ($name) { $known[$name] = $hash }
    }
    # Downloads a file of the release and checks it against SHA256SUMS.
    $get = {
      param($name)
      $path = Join-Path $tmp $name
      Invoke-WebRequest -UseBasicParsing "$releases/download/$tag/$name" -OutFile $path
      # Not Get-FileHash: Windows PowerShell can't find it when started from
      # PowerShell 7.
      $sha = [Security.Cryptography.SHA256]::Create()
      $hash = [BitConverter]::ToString($sha.ComputeHash([IO.File]::ReadAllBytes($path))) -replace '-'
      if (-not $known[$name] -or $hash -ne $known[$name]) {
        throw "$name isn't the file that was released, so it was not installed"
      }
      $path
    }

    # Windows on ARM runs this one too.
    $archive = & $get "timecodin_$($tag.Substring(1))_windows_amd64.tar.gz"
    & "$env:SystemRoot\System32\tar.exe" -xzf $archive -C $tmp timecodin.exe
    if ($LASTEXITCODE -ne 0) { throw 'could not unpack the download' }
    $bin = Join-Path $HOME '.timecodin\bin'
    New-Item -ItemType Directory -Force -Path $bin | Out-Null
    $program = Join-Path $bin 'timecodin.exe'
    if (Test-Path $program) {
      # A program in use can't be replaced, but it can be moved aside.
      $old = "$program.previous"
      Remove-Item -Force -ErrorAction SilentlyContinue $old
      Move-Item -Force $program $old
    }
    Move-Item (Join-Path $tmp 'timecodin.exe') $program
    Write-Host "Installed $program"

    $path = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (($path -split ';') -notcontains $bin) {
      [Environment]::SetEnvironmentVariable('Path', (@($path, $bin) | Where-Object { $_ }) -join ';', 'User')
      Write-Host 'Added it to your PATH. New terminals will find timecodin.'
    }
    if (($env:Path -split ';') -notcontains $bin) { $env:Path += ";$bin" }

    $extension = 'timecodin-vscode.vsix'
    if (-not $env:TIMECODIN_NO_EDITOR -and $known[$extension]) {
      $editors = @(foreach ($name in 'code', 'cursor', 'windsurf', 'codium') {
        Get-Command "$name.cmd" -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
      })
      if ($editors.Count -eq 0) {
        Write-Host 'No VS Code, Cursor, Windsurf or VSCodium found. If you use one, install the extension from'
        Write-Host "  $releases/latest/download/$extension"
      } else {
        $file = & $get $extension
        foreach ($editor in $editors) {
          # An editor's harmless warnings must not stop the rest.
          $ErrorActionPreference = 'Continue'
          # Up to 0.5.0 it had another publisher, so an editor would keep both.
          & $editor.Source --uninstall-extension timecodin.timecodin *> $null
          & $editor.Source --install-extension $file --force *> $null
          $ok = $LASTEXITCODE -eq 0
          $ErrorActionPreference = 'Stop'
          if ($ok) { Write-Host "Added the extension to $($editor.Name)." }
          else { Write-Host "Could not add the extension to $($editor.Name). Get it from $releases/latest/download/$extension" }
        }
      }
    }
  } finally {
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $tmp
  }

  Write-Host ''
  if ($env:TIMECODIN_LOCAL) {
    # Only this once: the next command may be to connect to another server.
    $env:TIMECODIN_LOCAL = $null
    if ([Console]::IsInputRedirected) {
      Write-Host 'Now start it: timecodin serve'
      return
    }
    Write-Host 'Starting TimeCodin on this computer. It runs until you close this window or press Ctrl-C.'
    Write-Host 'To start it again later: timecodin serve'
    & $program serve
    return
  }
  if ([Console]::IsInputRedirected) {
    Write-Host "Now sign in: timecodin login -server $server"
    return
  }
  & $program login -server $server
  if ($LASTEXITCODE -eq 0) {
    Write-Host ''
    Write-Host 'All set. If your editor is open, restart it, then code as usual.'
  }
}

Install-TimeCodin
