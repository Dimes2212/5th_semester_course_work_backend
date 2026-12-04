param([string]$TunaDomain)

$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    if (-not (Test-Path -LiteralPath '.env' -PathType Leaf)) {
        throw 'Copy .env.example to .env and configure it first.'
    }

    $deadline = (Get-Date).AddMinutes(3)
    $dockerReady = $false
    do {
        try {
            docker info --format '{{.ServerVersion}}' 2>$null | Out-Null
            $dockerReady = $LASTEXITCODE -eq 0
        } catch {
            $dockerReady = $false
        }
        if ($dockerReady) { break }
        Start-Sleep -Seconds 3
    } while ((Get-Date) -lt $deadline)
    if (-not $dockerReady) { throw 'Docker Desktop is not ready.' }

    docker compose up -d --build
    if ($LASTEXITCODE -ne 0) { throw 'Compose failed. Check docker compose ps -a and the migrate logs.' }

    $deadline = (Get-Date).AddMinutes(2)
    $ready = $false
    $binding = docker compose port backend 8080
    if ($LASTEXITCODE -ne 0 -or $binding -notmatch '^127\.0\.0\.1:(\d+)$') {
        throw 'Backend must publish port 8080 on the loopback interface.'
    }
    $port = $Matches[1]
    do {
        try {
            $health = Invoke-WebRequest -UseBasicParsing -Uri "http://127.0.0.1:${port}/health" -TimeoutSec 5
            $ready = $health.StatusCode -eq 200
        } catch {
            Start-Sleep -Seconds 2
        }
    } while (-not $ready -and (Get-Date) -lt $deadline)
    docker compose ps -a
    if (-not $ready) { throw 'Backend health check failed. Check docker compose logs backend.' }

    if ($TunaDomain) {
        tuna http $port "--domain=$TunaDomain" --https-redirect --inspect=false
        if ($LASTEXITCODE -ne 0) { throw 'Tuna exited with an error.' }
    }
} finally {
    Pop-Location
}
