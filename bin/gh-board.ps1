#requires -Version 5.1
<#
.SYNOPSIS
    Pull open GitHub pull requests or issues onto the BrainHydra board in BoardHydra.

.DESCRIPTION
    The board is "BrainHydra - Buffy's Workboard" on boardhydra.com.

    -Command setup    creates the "commands", "pull requests" and "github issues"
                      lists and the pinned /ghpr and /ghissue command cards.
    -Command ghpr     adds one card per open pull request to "pull requests".
    -Command ghissue  adds one card per open issue to "github issues".

    Cards are matched by URL/name, so running the same command twice does not
    duplicate anything. Nothing is moved, completed or pinned by ghpr/ghissue.

    The board key is read from BOARDHYDRA_API_KEY and BOARDHYDRA_BOARD_ID, or
    from %USERPROFILE%\.boardhydra\brainhydra-board.env. Never commit that file.
    Set BOARDHYDRA_ENV_FILE to use a different file, BOARDHYDRA_URL to point at
    another BoardHydra server.

.EXAMPLE
    powershell -NoProfile -ExecutionPolicy Bypass -File bin/gh-board.ps1 -Command ghpr

.EXAMPLE
    powershell -NoProfile -ExecutionPolicy Bypass -File bin/gh-board.ps1 -Command ghissue -DryRun
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidateSet('setup', 'ghpr', 'ghissue')]
    [string]$Command,

    [string]$Repo = 'MadeBySaints/brain-hydra',

    [ValidateRange(1, 100)]
    [int]$Limit = 100,

    [switch]$DryRun
)

$ErrorActionPreference = 'Stop'
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    # Windows PowerShell otherwise decodes gh's UTF-8 output with the console code page.
    [Console]::OutputEncoding = [Text.Encoding]::UTF8
} catch { }

$boardBase = if ($env:BOARDHYDRA_URL) { $env:BOARDHYDRA_URL.TrimEnd('/') } else { 'https://boardhydra.com/api/v1' }
$envFile = if ($env:BOARDHYDRA_ENV_FILE) { $env:BOARDHYDRA_ENV_FILE } else { Join-Path $HOME '.boardhydra\brainhydra-board.env' }

function Import-BoardEnv {
    param([string]$Path)
    if (-not (Test-Path -LiteralPath $Path)) { return }
    foreach ($line in Get-Content -LiteralPath $Path) {
        $text = $line.Trim()
        if (-not $text -or $text.StartsWith('#') -or -not $text.Contains('=')) { continue }
        $at = $text.IndexOf('=')
        $name = $text.Substring(0, $at).Trim()
        $value = $text.Substring($at + 1).Trim()
        if ($name -and -not [Environment]::GetEnvironmentVariable($name)) {
            Set-Item -Path "Env:$name" -Value $value
        }
    }
}

Import-BoardEnv $envFile

$boardKey = $env:BOARDHYDRA_API_KEY
$boardId = $env:BOARDHYDRA_BOARD_ID
if (-not $boardKey -or -not $boardId) {
    throw "BoardHydra is not configured. Add BOARDHYDRA_API_KEY and BOARDHYDRA_BOARD_ID to $envFile (create a board-scoped key in BoardHydra: Account -> API)."
}

function Invoke-BoardApi {
    param(
        [string]$Method,
        [string]$Path,
        $Body
    )
    $params = @{
        Method      = $Method
        Uri         = "$boardBase$Path"
        Headers     = @{ Authorization = "Bearer $boardKey" }
        ErrorAction = 'Stop'
    }
    if ($null -ne $Body) {
        $json = $Body | ConvertTo-Json -Depth 8 -Compress
        $params.ContentType = 'application/json; charset=utf-8'
        $params.Body = [Text.Encoding]::UTF8.GetBytes($json)
    }
    Invoke-RestMethod @params
}

$script:snapshot = Invoke-BoardApi -Method GET -Path "/boards/$boardId"

function Ensure-List {
    param(
        [string]$Name,
        [double]$Pos = 0
    )
    $found = @($script:snapshot.lists | Where-Object { $_.name -eq $Name } | Select-Object -First 1)
    if ($found.Count -gt 0) { return $found[0] }

    if ($DryRun) {
        Write-Host "would create list '$Name'"
        return [pscustomobject]@{ id = "dry-$Name"; name = $Name }
    }

    $body = @{ name = $Name }
    if ($Pos -gt 0) { $body.pos = $Pos }
    $list = Invoke-BoardApi -Method POST -Path "/boards/$boardId/lists" -Body $body
    Write-Host "created list '$Name'"
    $script:snapshot.lists = @($script:snapshot.lists) + $list
    return $list
}

function Ensure-CommandCard {
    param(
        [string]$ListId,
        [string]$Name,
        [string]$Desc
    )
    $found = @($script:snapshot.cards | Where-Object { $_.idList -eq $ListId -and $_.name -eq $Name } | Select-Object -First 1)
    if ($found.Count -gt 0) {
        $card = $found[0]
        if ($card.desc -ne $Desc) {
            if ($DryRun) {
                Write-Host "would update $Name"
            } else {
                $card = Invoke-BoardApi -Method PATCH -Path "/cards/$($card.id)" -Body @{ desc = $Desc }
                Write-Host "updated $Name"
            }
        }
        if (-not $card.pinned) {
            if ($DryRun) {
                Write-Host "would pin $Name"
            } else {
                $card = Invoke-BoardApi -Method PATCH -Path "/cards/$($card.id)" -Body @{ pinned = $true }
                Write-Host "pinned $Name"
            }
        }
        return $card
    }

    if ($DryRun) {
        Write-Host "would create and pin $Name"
        return
    }

    $card = Invoke-BoardApi -Method POST -Path "/boards/$boardId/cards" -Body @{ idList = $ListId; name = $Name; desc = $Desc }
    $card = Invoke-BoardApi -Method PATCH -Path "/cards/$($card.id)" -Body @{ pinned = $true }
    Write-Host "created and pinned $Name"
    $script:snapshot.cards = @($script:snapshot.cards) + $card
    return $card
}

$prCommandCard = @'
Pulls the open GitHub pull requests for MadeBySaints/brain-hydra onto this board.

Run:
powershell -NoProfile -ExecutionPolicy Bypass -File bin/gh-board.ps1 -Command ghpr

Creates one card per open pull request in the "pull requests" list, headed "#123 <title>" with the pull request URL, author, draft state and last update. Existing cards are skipped, so it is safe to run again. Nothing is moved, completed or pinned.

Script: bin/gh-board.ps1  -  Agent command: .claude/commands/ghpr.md
'@

$issueCommandCard = @'
Pulls the open GitHub issues for MadeBySaints/brain-hydra onto this board.

Run:
powershell -NoProfile -ExecutionPolicy Bypass -File bin/gh-board.ps1 -Command ghissue

Creates one card per open issue in the "github issues" list, headed "#123 <title>" with the issue URL, author, labels and last update. Existing cards are skipped, so it is safe to run again. Nothing is moved, completed or pinned.

Script: bin/gh-board.ps1  -  Agent command: .claude/commands/ghissue.md
'@

function Get-GitHubItems {
    param([string]$Kind)
    if ($Kind -eq 'pr') {
        $raw = & gh pr list --repo $Repo --state open --limit $Limit --json number,title,url,author,isDraft,updatedAt 2>$null
    } else {
        $raw = & gh issue list --repo $Repo --state open --limit $Limit --json number,title,url,author,labels,updatedAt 2>$null
    }
    if ($LASTEXITCODE -ne 0) {
        throw "gh $Kind list failed for $Repo. Check that the GitHub CLI is installed and signed in (gh auth status)."
    }
    $parsed = $raw | Out-String | ConvertFrom-Json
    # Windows PowerShell turns an empty JSON array into $null; do not loop over it.
    return @($parsed | Where-Object { $null -ne $_ })
}

function Sync-GitHubItems {
    param(
        [string]$Kind,
        [string]$ListName
    )
    $list = Ensure-List -Name $ListName
    $items = @(Get-GitHubItems -Kind $Kind)
    $created = 0
    $skipped = 0

    foreach ($item in $items) {
        $name = "#$($item.number) $($item.title)"
        $author = if ($item.author) { $item.author.login } else { 'unknown' }
        $isDuplicate = @($script:snapshot.cards | Where-Object {
            $_.idList -eq $list.id -and ($_.name -eq $name -or ($_.desc -and $_.desc.Contains($item.url)))
        }).Count -gt 0
        if ($isDuplicate) { $skipped++; continue }

        if ($Kind -eq 'pr') {
            $draft = if ($item.isDraft) { ' (draft)' } else { '' }
            $desc = "$($item.url)`nPR #$($item.number) by @$author$draft - updated $($item.updatedAt)"
        } else {
            $labels = @($item.labels | ForEach-Object { $_.name }) -join ', '
            $desc = "$($item.url)`nIssue #$($item.number) by @$author - updated $($item.updatedAt)"
            if ($labels) { $desc += "`nLabels: $labels" }
        }

        if ($DryRun) {
            Write-Host "would add $name"
            $created++
            continue
        }

        $null = Invoke-BoardApi -Method POST -Path "/boards/$boardId/cards" -Body @{ idList = $list.id; name = $name; desc = $desc }
        $created++
    }

    Write-Host "$Command`: $created new card(s) in '$ListName', $skipped already on the board."
}

switch ($Command) {
    'setup' {
        $commands = Ensure-List -Name 'commands' -Pos 1
        $null = Ensure-List -Name 'pull requests'
        $null = Ensure-List -Name 'github issues'
        $null = Ensure-CommandCard -ListId $commands.id -Name '/ghpr' -Desc $prCommandCard.Trim()
        $null = Ensure-CommandCard -ListId $commands.id -Name '/ghissue' -Desc $issueCommandCard.Trim()
    }
    'ghpr' {
        Sync-GitHubItems -Kind 'pr' -ListName 'pull requests'
    }
    'ghissue' {
        Sync-GitHubItems -Kind 'issue' -ListName 'github issues'
    }
}
