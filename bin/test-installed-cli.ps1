# Installed-CLI smoke test for the Windows package. It builds the release
# binaries from the current source into a temporary folder, then builds a throwaway installer with a
# unique Inno AppId and no shortcuts, so it can never upgrade or uninstall a
# real BrainHydra installation. It installs that package into a temporary folder,
# runs the release paths against a temporary project and removes both again
# unless -Keep is passed.
#
# Usage:
#   powershell -NoProfile -ExecutionPolicy Bypass -File bin/test-installed-cli.ps1
#   powershell -NoProfile -ExecutionPolicy Bypass -File bin/test-installed-cli.ps1 -Keep
param(
  [string]$Iscc = '',
  [switch]$Keep
)

$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$temp = Join-Path $env:TEMP ('brainhydra-installed-test-' + [guid]::NewGuid().ToString('N'))
$app = Join-Path $temp 'app'
$project = Join-Path $temp 'project'
$installLog = Join-Path $temp 'install.log'
$releaseDir = Join-Path $temp 'release'
$brainhydra = Join-Path $app 'brainhydra.exe'
$uninstaller = Join-Path $app 'unins000.exe'
$testSpec = ''
$testInstaller = ''
$testAppId = ''
$envNames = @(
  'BRAINHYDRA_CONFIG_DIR',
  'BRAINHYDRA_CLAUDE_DIR',
  'BRAINHYDRA_CODEX_DIR',
  'BRAINHYDRA_FREEBUFF_DIR',
  'BRAINHYDRA_FREEBUFF_DESKTOP_DIR',
  'BRAINHYDRA_GEMINI_DIR',
  'BRAINHYDRA_NO_SPAWN'
)
$oldEnv = @{}
foreach ($name in $envNames) {
  $oldEnv[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
}

function Step([string]$Message) {
  Write-Host "== $Message"
}

function Find-Iscc {
  if ($Iscc) {
    return (Resolve-Path -LiteralPath $Iscc).Path
  }
  $command = Get-Command ISCC.exe -ErrorAction SilentlyContinue
  if ($command) { return $command.Source }
  foreach ($candidate in @(
    (Join-Path $root 'build/inno-setup/ISCC.exe'),
    (Join-Path ${env:ProgramFiles(x86)} 'Inno Setup 6/ISCC.exe')
  )) {
    if (Test-Path -LiteralPath $candidate -PathType Leaf) { return $candidate }
  }
  throw 'Inno Setup 6 is required; install ISCC.exe or pass -Iscc.'
}

function Find-Go {
  $command = Get-Command go -ErrorAction SilentlyContinue
  if ($command) { return $command.Source }
  $candidate = Join-Path $env:ProgramFiles 'Go/bin/go.exe'
  if (Test-Path -LiteralPath $candidate -PathType Leaf) { return $candidate }
  throw 'Go 1.23 or newer is required.'
}

function Build-Release {
  $go = Find-Go
  $release = $releaseDir
  New-Item -ItemType Directory -Force $release | Out-Null
  Push-Location $root
  try {
    & $go build -trimpath -ldflags '-s -w' -o (Join-Path $release 'brainhydra.exe') ./cmd/brainhydra
    if ($LASTEXITCODE -ne 0) { throw 'brainhydra.exe build failed' }
    & $go build -trimpath -ldflags '-H windowsgui -s -w' -o (Join-Path $release 'brainhydra-desktop.exe') ./cmd/brainhydra-desktop
    if ($LASTEXITCODE -ne 0) { throw 'brainhydra-desktop.exe build failed' }
  } finally {
    Pop-Location
  }
}

function Build-TestInstaller([string]$Version) {
  $release = $releaseDir
  foreach ($name in @('brainhydra.exe', 'brainhydra-desktop.exe')) {
    if (!(Test-Path -LiteralPath (Join-Path $release $name) -PathType Leaf)) {
      throw "Missing test release binary: $name"
    }
  }
  $iscc = Find-Iscc
  $id = '{{' + [guid]::NewGuid().ToString().ToUpper() + '}'
  $script:testAppId = $id
  $name = 'BrainHydra-Test-' + [guid]::NewGuid().ToString('N').Substring(0, 8)
  $script:testSpec = Join-Path $root ("pkgbuild/brainhydra-test-" + [guid]::NewGuid().ToString('N') + ".iss")
  $spec = Get-Content -LiteralPath (Join-Path $root 'pkgbuild/windows.iss') -Raw
  $spec = $spec -replace 'AppId=\{\{[^}\r\n]+\}', ('AppId=' + $id)
  $spec = $spec -replace 'OutputBaseFilename=[^\r\n]+', ('OutputBaseFilename=' + $name)
  $spec = $spec.Replace('Source: "..\build\release\brainhydra.exe"', ('Source: "' + (Join-Path $release 'brainhydra.exe') + '"'))
  $spec = $spec.Replace('Source: "..\build\release\brainhydra-desktop.exe"', ('Source: "' + (Join-Path $release 'brainhydra-desktop.exe') + '"'))
  # A test install must not create or replace Start-menu or desktop shortcuts,
  # and must not launch the dashboard after a silent install.
  $spec = $spec -replace '(?ms)^\[Icons\]\r?\n.*?(?=^\[Run\])', ''
  $spec = $spec -replace '(?ms)^\[Run\]\r?\n.*\z', ''
  # Refuse to compile if a source edit changed the template in a way the
  # substitutions no longer match: a silent miss could target the real install.
  if ($spec -notmatch ('AppId=' + [regex]::Escape($id))) { throw 'test AppId substitution did not apply' }
  if ($spec -match 'AppId=\{\{256C589A') { throw 'production AppId survived the test rewrite' }
  if ($spec.Contains('..\build\release\brainhydra.exe') -or $spec.Contains('..\build\release\brainhydra-desktop.exe')) {
    throw 'production release source survived the test rewrite'
  }
  if ($spec -notmatch [regex]::Escape((Join-Path $release 'brainhydra.exe'))) { throw 'test brainhydra.exe source was not substituted' }
  if ($spec -match '(?m)^\[Icons\]') { throw '[Icons] section survived the test rewrite' }
  if ($spec -match '(?m)^\[Run\]') { throw '[Run] section survived the test rewrite' }
  Set-Content -LiteralPath $testSpec -Value $spec -Encoding Ascii
  $compilerOutput = & $iscc "/DAppVersion=$Version" $testSpec 2>&1
  if ($LASTEXITCODE -ne 0) {
    throw "ISCC exited $LASTEXITCODE`n$(($compilerOutput | Out-String).Trim())"
  }
  $script:testInstaller = Join-Path $root ('build/installer/' + $name + '.exe')
  if (!(Test-Path -LiteralPath $testInstaller -PathType Leaf)) {
    throw "ISCC did not create $testInstaller"
  }
  return $testInstaller
}

function Invoke-BrainHydra {
  param([string[]]$Arguments)
  $output = & $brainhydra @Arguments 2>&1
  $code = $LASTEXITCODE
  $text = ($output | Out-String).Trim()
  if ($code -ne 0) {
    throw "brainhydra $($Arguments -join ' ') exited $code`n$text"
  }
  return $text
}

# Every file (by hash) and folder under $Dir except .git, so a before/after
# comparison proves a command left a project exactly as it was.
function Get-TreeSnapshot([string]$Dir) {
  $base = (Resolve-Path -LiteralPath $Dir).Path.TrimEnd('\', '/')
  $rows = foreach ($item in Get-ChildItem -LiteralPath $Dir -Recurse -Force) {
    $rel = $item.FullName.Substring($base.Length + 1).Replace('\', '/')
    if ($rel -eq '.git' -or $rel.StartsWith('.git/')) { continue }
    if ($item.PSIsContainer) {
      "$rel`tdir"
    } else {
      "$rel`t$((Get-FileHash -LiteralPath $item.FullName -Algorithm SHA256).Hash)"
    }
  }
  return (@($rows) | Sort-Object) -join "`n"
}

function Get-DocumentSnapshot {
  $rows = foreach ($name in @('AGENTS.md', '.brainhydra/wiki.md', '.brainhydra/index.md')) {
    $path = Join-Path $project $name
    $file = Get-Item -LiteralPath $path
    $hash = (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash
    "$name`t$hash`t$($file.LastWriteTimeUtc.Ticks)"
  }
  return ($rows -join "`n")
}

$installed = $false
$success = $false
$memoryBefore = ''
try {
  New-Item -ItemType Directory -Force $temp, $project | Out-Null

  # Keep the test away from the user's real provider stores and recents.
  $env:BRAINHYDRA_CONFIG_DIR = Join-Path $temp 'config'
  $env:BRAINHYDRA_CLAUDE_DIR = Join-Path $temp 'stores/claude'
  $env:BRAINHYDRA_CODEX_DIR = Join-Path $temp 'stores/codex'
  $env:BRAINHYDRA_FREEBUFF_DIR = Join-Path $temp 'stores/freebuff'
  $env:BRAINHYDRA_FREEBUFF_DESKTOP_DIR = Join-Path $temp 'stores/freebuff-desktop'
  $env:BRAINHYDRA_GEMINI_DIR = Join-Path $temp 'stores/gemini'
  # Never probe or talk to a dashboard the user may have running.
  $env:BRAINHYDRA_NO_SPAWN = '1'

  $versionSource = Get-Content -LiteralPath (Join-Path $root 'internal/version/version.go') -Raw
  if ($versionSource -notmatch 'Version\s*=\s*"([^"]+)"') {
    throw 'Cannot read the version from internal/version/version.go'
  }
  $expectedVersion = $Matches[1]

  Step 'Building release binaries from HEAD'
  Build-Release
  Step 'Building an isolated test installer'
  $Installer = Build-TestInstaller $expectedVersion
  Write-Host "   $Installer"

  Step 'Installing into a temporary folder'
  $arguments = @(
    '/VERYSILENT',
    '/SUPPRESSMSGBOXES',
    '/NORESTART',
    '/SP-',
    '/NOICONS',
    '/TASKS=""',
    "/DIR=`"$app`"",
    "/LOG=`"$installLog`""
  )
  $setup = Start-Process -FilePath $Installer -ArgumentList $arguments -Wait -PassThru
  if ($setup.ExitCode -ne 0) {
    throw "Installer exited $($setup.ExitCode); see $installLog"
  }
  $installed = $true
  foreach ($name in @('brainhydra.exe', 'brainhydra-desktop.exe')) {
    if (!(Test-Path -LiteralPath (Join-Path $app $name) -PathType Leaf)) {
      throw "Installer did not create $name"
    }
  }

  New-Item -ItemType Directory -Force $project | Out-Null
  Set-Content -LiteralPath (Join-Path $project 'README.md') -Value '# Installed CLI test' -Encoding Ascii
  & git -C $project init -q
  if ($LASTEXITCODE -ne 0) { throw 'git init failed' }

  Step 'Installed binary version'
  $version = Invoke-BrainHydra @('version')
  if ($version -ne "BrainHydra $expectedVersion") {
    throw "Unexpected version output: $version (expected BrainHydra $expectedVersion)"
  }

  Step 'brainhydra init, AGENTS.md plus the two memory files in .brainhydra'
  $init = Invoke-BrainHydra @('init', '--project', $project)
  Write-Host ($init -split "`n" | Select-Object -First 6 | Out-String).Trim()
  foreach ($target in @('AGENTS.md', '.brainhydra/wiki.md', '.brainhydra/index.md')) {
    if (!(Test-Path -LiteralPath (Join-Path $project $target) -PathType Leaf)) {
      throw "Missing memory file: $target"
    }
  }
  # BrainHydra 2.0 writes one entry file. The per-tool copies are gone.
  foreach ($target in @('CLAUDE.md', 'GEMINI.md', '.github/copilot-instructions.md', 'wiki.md', 'index.md')) {
    if (Test-Path -LiteralPath (Join-Path $project $target)) {
      throw "init created $target, which BrainHydra no longer writes"
    }
  }
  Step 'Claude hooks and both MCP registrations'
  $hooksPath = Join-Path $project '.claude/settings.local.json'
  $hooks = Get-Content -LiteralPath $hooksPath -Raw | ConvertFrom-Json
  foreach ($event in @('SessionStart', 'UserPromptSubmit', 'Stop', 'PreCompact', 'SessionEnd')) {
    if (-not ($hooks.hooks.PSObject.Properties.Name -contains $event)) {
      throw "Missing Claude hook: $event"
    }
  }
  foreach ($mcpFile in @('.mcp.json', '.agents/mcp.json')) {
    $mcp = Get-Content -LiteralPath (Join-Path $project $mcpFile) -Raw | ConvertFrom-Json
    if (!$mcp.mcpServers.brainhydra) {
      throw "Missing BrainHydra MCP server in $mcpFile"
    }
  }

  Step 'brainhydra status --json'
  $status = Invoke-BrainHydra @('status', '--project', $project, '--json') | ConvertFrom-Json
  if (!$status.agents -or !$status.wiki -or !$status.index -or !$status.claude -or !$status.claudeMCP -or !$status.freebuff) {
    throw "Status is missing an installed piece: $($status | ConvertTo-Json -Compress)"
  }

  if (!($status.footprint | Where-Object { $_.path -eq '.brainhydra/wiki.md' -and $_.exists })) {
    throw 'Status footprint does not list .brainhydra/wiki.md as present'
  }
  $statusText = Invoke-BrainHydra @('status', '--project', $project)
  if ($statusText -notmatch '\.brainhydra/wiki\.md') {
    throw "Plain status does not mention the memory files:`n$statusText"
  }

  Step 'brainhydra doctor'
  $doctor = Invoke-BrainHydra @('doctor', '--project', $project)
  if ($doctor -match '(?m)^\s*(FAIL|WARN)') {
    throw "Doctor reported a problem:`n$doctor"
  }
  Write-Host ($doctor -split "`n" | Select-Object -First 4 | Out-String).Trim()

  Step 'brainhydra handoff and brainhydra search'
  Invoke-BrainHydra @('handoff', '--project', $project, '--summary', 'Installed CLI end-to-end sentinel', '--next', 'Run the release gate', '--avoid', 'Do not skip the handoff') | Out-Null
  Invoke-BrainHydra @('remember', '--project', $project, 'Installed CLI search sentinel') | Out-Null
  $search = Invoke-BrainHydra @('search', '--project', $project, '--json', 'sentinel') | ConvertFrom-Json
  if ($search.text -notmatch 'Installed CLI end-to-end sentinel' -or $search.text -notmatch 'Installed CLI search sentinel') {
    throw "Search did not return the handoff and note:`n$($search.text)"
  }

  Step 'brainhydra export and brainhydra import'
  # Add a digest directly to the test state so the installed binary exercises
  # the session path, not only notes and handoffs. This is a throwaway project.
  $statePath = Join-Path $project '.brainhydra/state.json'
  $state = Get-Content -LiteralPath $statePath -Raw | ConvertFrom-Json
  $session = [pscustomobject]@{
    id = 'installed-archive-session'
    source = 'codex'
    file = ''
    started = (Get-Date).ToUniversalTime().AddMinutes(-5).ToString('o')
    ended = (Get-Date).ToUniversalTime().ToString('o')
    title = 'Installed archive session sentinel'
    asked = @('Check the digest merge')
    did = 'The installed CLI preserved a session digest'
    files = @('internal/session.go')
    records = 4
  }
  $state.sessions = @($state.sessions | Where-Object { $_ }) + $session
  $stateJson = $state | ConvertTo-Json -Depth 20
  [System.IO.File]::WriteAllText($statePath, $stateJson, (New-Object System.Text.UTF8Encoding($false)))
  $archive = Join-Path $temp 'memory-archive.json'
  $archiveTarget = Join-Path $temp 'archive target'
  New-Item -ItemType Directory -Force $archiveTarget | Out-Null
  Invoke-BrainHydra @('export', '--project', $project, '--output', $archive) | Out-Null
  if (!(Test-Path -LiteralPath $archive -PathType Leaf)) {
    throw "Export did not create $archive"
  }
  Invoke-BrainHydra @('init', '--project', $archiveTarget) | Out-Null
  Invoke-BrainHydra @('import', '--project', $archiveTarget, $archive) | Out-Null
  $archiveWiki = Get-Content -LiteralPath (Join-Path $archiveTarget '.brainhydra/wiki.md') -Raw
  if ($archiveWiki -notmatch 'Installed CLI end-to-end sentinel' -or $archiveWiki -notmatch 'Installed CLI search sentinel') {
    throw 'Import did not render the exported handoff and note in the target project'
  }
  $archiveSearch = Invoke-BrainHydra @('search', '--project', $archiveTarget, '--json', 'Installed archive session sentinel') | ConvertFrom-Json
  if ($archiveSearch.text -notmatch 'The installed CLI preserved a session digest') {
    throw 'Import did not carry the session digest into the target project'
  }

  Step 'brainhydra sync --json settles the documents'
  $settled = Invoke-BrainHydra @('sync', '--project', $project, '--json') | ConvertFrom-Json
  Write-Host "   indexed $($settled.files) files, $($settled.sessions) sessions, $($settled.notes) notes"

  Step 'A clean second sync writes nothing'
  $before = Get-DocumentSnapshot
  Start-Sleep -Milliseconds 1100
  $clean = Invoke-BrainHydra @('sync', '--project', $project, '--json') | ConvertFrom-Json
  $after = Get-DocumentSnapshot
  if ($clean.updated -and @($clean.updated).Count -gt 0) {
    throw "Clean sync reported updates: $($clean.updated -join ', ')"
  }
  if ($before -ne $after) {
    throw "Clean sync changed a managed document:`nBEFORE:`n$before`nAFTER:`n$after"
  }

  $memoryBefore = Get-DocumentSnapshot

  Step 'brainhydra clean: a dry run changes nothing, --yes restores the project'
  # A separate throwaway project that already has user files, so the memory
  # snapshot above stays valid for the uninstall check.
  $cleanProject = Join-Path $temp 'clean-project'
  New-Item -ItemType Directory -Force $cleanProject | Out-Null
  & git -C $cleanProject init -q
  if ($LASTEXITCODE -ne 0) { throw 'git init failed' }
  Set-Content -LiteralPath (Join-Path $cleanProject 'AGENTS.md') -Value "# My project`n`nAlways run the tests first." -Encoding Ascii
  Set-Content -LiteralPath (Join-Path $cleanProject '.gitignore') -Value "node_modules/`n*.log" -Encoding Ascii
  $cleanBefore = Get-TreeSnapshot $cleanProject
  Invoke-BrainHydra @('init', '--project', $cleanProject) | Out-Null
  $cleanInstalled = Get-TreeSnapshot $cleanProject
  if ($cleanInstalled -eq $cleanBefore) {
    throw 'init changed nothing in the clean test project'
  }
  $cleanStatus = Invoke-BrainHydra @('status', '--project', $cleanProject, '--json') | ConvertFrom-Json
  if (!$cleanStatus.registered) {
    throw 'init did not add the project to the project list'
  }
  $dry = Invoke-BrainHydra @('clean', '--project', $cleanProject)
  if ($dry -notmatch 'Dry run' -or $dry -notmatch 'would remove the managed block from AGENTS\.md') {
    throw "Unexpected clean dry-run output:`n$dry"
  }
  if ((Get-TreeSnapshot $cleanProject) -ne $cleanInstalled) {
    throw 'clean without --yes changed the project'
  }
  $cleaned = Invoke-BrainHydra @('clean', '--project', $cleanProject, '--yes')
  if ($cleaned -notmatch 'Cleaned') {
    throw "Unexpected clean output:`n$cleaned"
  }
  if ((Get-TreeSnapshot $cleanProject) -ne $cleanBefore) {
    throw "clean --yes did not restore the project`nBEFORE:`n$cleanBefore`nAFTER:`n$(Get-TreeSnapshot $cleanProject)"
  }
  $cleanStatus = Invoke-BrainHydra @('status', '--project', $cleanProject, '--json') | ConvertFrom-Json
  if ($cleanStatus.registered) {
    throw 'clean --yes left the project in the project list'
  }

  $success = $true
} finally {
  foreach ($name in $envNames) {
    [Environment]::SetEnvironmentVariable($name, $oldEnv[$name], 'Process')
  }
  if ($Keep) {
    Write-Host "Kept test folders: $temp"
  } else {
    if ($installed -and (Test-Path -LiteralPath $uninstaller -PathType Leaf)) {
      $uninstall = Start-Process -FilePath $uninstaller -ArgumentList @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART') -Wait -PassThru
      if ($uninstall.ExitCode -ne 0) {
        throw "Uninstaller exited $($uninstall.ExitCode)"
      }
      for ($i = 0; $i -lt 20 -and (Test-Path -LiteralPath $brainhydra -PathType Leaf); $i++) {
        Start-Sleep -Milliseconds 250
      }
      if (Test-Path -LiteralPath $brainhydra -PathType Leaf) {
        throw "Uninstaller left $brainhydra behind"
      }
      if ($testAppId) {
        $key = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\$($testAppId)_is1"
        for ($i = 0; $i -lt 20 -and (Test-Path -LiteralPath $key); $i++) {
          Start-Sleep -Milliseconds 250
        }
        if (Test-Path -LiteralPath $key) {
          throw "Uninstaller left registry key $key"
        }
      }
      if ($memoryBefore -and (Get-DocumentSnapshot) -ne $memoryBefore) {
        throw 'Uninstall changed project memory'
      }
    }
    Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue
    if ($testSpec) { Remove-Item -LiteralPath $testSpec -Force -ErrorAction SilentlyContinue }
    if ($testInstaller) { Remove-Item -LiteralPath $testInstaller -Force -ErrorAction SilentlyContinue }
  }
}

if ($success) {
  Write-Host 'PASS: installed CLI init, memory files, hooks, status, doctor, handoff, search, archive import/export, JSON, clean sync, clean dry run and --yes, and uninstall cleanup'
}
