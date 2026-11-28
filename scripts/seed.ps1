$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")

if (Get-Command go -ErrorAction SilentlyContinue) {
    Push-Location server
    try {
        go run ./cmd/seed
    }
    finally {
        Pop-Location
    }
}
else {
    Write-Host "go not found locally. The routes service seeds automatically on an empty database."
    Write-Host "Reset demo data with: .\scripts\reset-demo.ps1"
}
