param([string]$Path)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
if (-not $Path) {
    $Path = Join-Path $root "backups/campuslost_$(Get-Date -Format yyyyMMdd_HHmmss).dump"
}
$Path = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Path)
if (Test-Path -LiteralPath $Path) { throw "File already exists: $Path" }
$parent = Split-Path -Parent $Path
if (-not (Test-Path -LiteralPath $parent -PathType Container)) {
    New-Item -ItemType Directory -Path $parent | Out-Null
}
$remote = $null

Push-Location $root
try {
    $dbUser = docker compose exec -T postgres printenv POSTGRES_USER
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL container is unavailable.' }
    $database = docker compose exec -T postgres printenv POSTGRES_DB
    if ($LASTEXITCODE -ne 0) { throw 'Could not read the PostgreSQL database name.' }
    $remote = docker compose exec -T postgres mktemp /tmp/campuslost.XXXXXXXX
    if ($LASTEXITCODE -ne 0) { throw 'Could not create temporary file in PostgreSQL container.' }
    docker compose exec -T postgres pg_dump -U $dbUser -d $database --format=custom --no-owner --no-acl --file $remote
    if ($LASTEXITCODE -ne 0) { throw 'pg_dump failed.' }
    docker compose cp "postgres:${remote}" $Path
    if ($LASTEXITCODE -ne 0) { throw 'Could not copy the dump. Check the destination for a partial file.' }
    Write-Output $Path
} finally {
    try {
        if ($remote) { docker compose exec -T postgres rm -- $remote | Out-Null }
    } finally { Pop-Location }
}
