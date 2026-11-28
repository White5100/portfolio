$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")

Write-Host "== lint =="
bun run lint

Write-Host "== client typecheck =="
bun run --cwd client check

Write-Host "== client build =="
bun run --cwd client build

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
    Write-Host "go not found locally; using docker"
    docker run --rm -v "$($PWD.Path)\server:/src" -w /src golang:1.24-alpine `
        sh -c "go vet ./... && go test ./... && go build ./..."
}

Write-Host "== compose config =="
docker compose config | Out-Null

Write-Host "check: ok"
