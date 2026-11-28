$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")

Write-Host "Stopping stack and removing volumes..."
docker compose down -v

Write-Host "Starting fresh stack..."
docker compose up -d --build

Write-Host "Demo reset. Routes will be seeded automatically on first start."
Write-Host "Site: https://localhost"
