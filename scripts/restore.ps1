[CmdletBinding(SupportsShouldProcess, ConfirmImpact = 'High')]
param([Parameter(Mandatory)][string]$Path)

$ErrorActionPreference = 'Stop'
$Path = (Resolve-Path -LiteralPath $Path).ProviderPath
if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) { throw 'Specify a pg_dump archive file.' }
$remote = $null

Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $backend = docker compose ps --status running -q backend
    if ($LASTEXITCODE -ne 0) { throw 'Could not inspect Compose services.' }
    if ($backend) { throw 'Stop the backend before restoring.' }

    $database = docker compose exec -T postgres printenv POSTGRES_DB
    if ($LASTEXITCODE -ne 0) { throw 'Start PostgreSQL before restoring.' }
    $dbUser = docker compose exec -T postgres printenv POSTGRES_USER
    if ($LASTEXITCODE -ne 0) { throw 'Could not read the PostgreSQL user name.' }
    $query = "SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname NOT IN ('pg_catalog', 'information_schema', 'public') AND nspname NOT LIKE 'pg_%') OR EXISTS (SELECT 1 FROM pg_class WHERE relnamespace = 'public'::regnamespace)"
    $occupied = docker compose exec -T postgres psql -X -At -v ON_ERROR_STOP=1 -U $dbUser -d $database -c $query
    if ($LASTEXITCODE -ne 0 -or $occupied -ne 'f') { throw 'Restore requires an empty database.' }
    if (-not $PSCmdlet.ShouldProcess($database, "Restore $Path")) { return }

    $remoteDir = docker compose exec -T postgres mktemp -d /tmp/campuslost.XXXXXXXX
    if ($LASTEXITCODE -ne 0) { throw 'Could not create temporary directory in PostgreSQL container.' }
    $remote = "$remoteDir/restore.dump"
    docker compose cp $Path "postgres:${remote}"
    if ($LASTEXITCODE -ne 0) { throw 'Could not copy the dump into PostgreSQL container.' }
    docker compose exec -T postgres pg_restore -U $dbUser -d $database --single-transaction --exit-on-error --no-owner --no-acl $remote
    if ($LASTEXITCODE -ne 0) { throw 'pg_restore failed. Its transaction was rolled back.' }
    Write-Output 'Restore complete. Start the stack to apply pending migrations.'
} finally {
    try {
        if ($remote) {
            docker compose exec -T postgres rm -- $remote | Out-Null
            docker compose exec -T postgres rmdir -- $remoteDir | Out-Null
        }
    } finally { Pop-Location }
}
