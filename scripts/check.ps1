$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")

$bun = (Get-Command bun -ErrorAction SilentlyContinue).Source
if (-not $bun) {
    $bun = Join-Path $env:USERPROFILE ".bun\bin\bun.exe"
}
if (-not (Test-Path $bun)) {
    throw "bun not found. Install bun or add it to PATH."
}

Write-Host "== lint =="
& $bun run lint

Write-Host "== client typecheck =="
& $bun run --cwd client check

Write-Host "== client tests =="
& $bun run test

Write-Host "== route data =="
& $bun run validate:routes

Write-Host "== client build =="
& $bun run --cwd client build

Write-Host "== go =="
if (Get-Command go -ErrorAction SilentlyContinue) {
    Push-Location server
    try {
        go vet ./...
        go test ./...
        go build ./...
    }
    finally {
        Pop-Location
    }
}
else {
    Write-Host "go not found locally; trying docker"
    docker info *> $null
    if ($LASTEXITCODE -eq 0) {
        docker run --rm -v "$($PWD.Path)\server:/src" -w /src golang:1.27.4-alpine3.24 `
            sh -c "go vet ./... && go test ./... && go build ./..."
    }
    else {
        Write-Warning "go and docker daemon are unavailable; Go checks skipped"
    }
}

Write-Host "== compose config =="
docker info *> $null
if ($LASTEXITCODE -eq 0) {
    docker compose config | Out-Null
}
else {
    Write-Warning "docker daemon is unavailable; docker compose config skipped"
}

Write-Host "check: ok"
