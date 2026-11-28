$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")

Write-Host "Starting postgres + 5 services + web..."
docker compose up -d --build

Write-Host ""
Write-Host "Site:  https://localhost"
Write-Host "API:   http://127.0.0.1:8080/api/health"
Write-Host "Logs:  docker compose logs -f"
Write-Host ""
Write-Host "For frontend hot reload run in another terminal:"
Write-Host "  bun run dev:client"
