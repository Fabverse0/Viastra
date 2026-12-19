# Starts the database, migrations, backend and frontend with one command.
# Press Ctrl+C to stop the backend and frontend. The database keeps running.
$ErrorActionPreference = 'Stop'

function Assert-Success($message) {
    if ($LASTEXITCODE -ne 0) { throw $message }
}

$backend = Join-Path $PSScriptRoot 'backend'
$frontend = Join-Path $PSScriptRoot 'frontend'
$vite = 'node_modules/vite/bin/vite.js'
$servers = @()

try {
    if (-not (Test-Path (Join-Path $PSScriptRoot '.env'))) {
        throw 'File .env belum ada. Ikuti langkah di README.md dulu.'
    }
    foreach ($port in 8081, 5173) {
        if (Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue) {
            throw "Port $port sedang dipakai. Mungkin Viastra sudah menyala di terminal lain."
        }
    }

    cmd /c 'docker info >nul 2>&1'
    if ($LASTEXITCODE -ne 0) {
        Write-Host 'Menyalakan Docker Desktop...'
        docker desktop start
        Assert-Success 'Docker Desktop tidak bisa dinyalakan. Buka manual, lalu coba lagi.'
    }

    Write-Host 'Menyiapkan database...'
    docker compose --project-directory $PSScriptRoot up -d --wait postgres
    Assert-Success 'Database tidak bisa dinyalakan.'

    Push-Location $backend
    try { goose -env ../.env up } finally { Pop-Location }
    Assert-Success 'Migration gagal.'

    if (-not (Test-Path (Join-Path $frontend $vite))) {
        Push-Location $frontend
        try { npm.cmd ci } finally { Pop-Location }
        Assert-Success 'Dependensi frontend gagal dipasang.'
    }

    $servers += Start-Process air -WorkingDirectory $backend -NoNewWindow -PassThru
    # Vite runs without npm, which would ask "Terminate batch job?" on Ctrl+C.
    # Google sign-in only works on port 5173, so Vite must not pick another one.
    $servers += Start-Process node -ArgumentList $vite, 'dev', '--strictPort' `
        -WorkingDirectory $frontend -NoNewWindow -PassThru

    Write-Host 'Buka http://localhost:5173. Tekan Ctrl+C untuk berhenti.' -ForegroundColor Green
    while (-not ($servers | Where-Object HasExited)) { Start-Sleep -Milliseconds 500 }
    throw 'Backend atau frontend berhenti sendiri. Lihat pesan di atas.'
}
catch {
    Write-Host $_.Exception.Message -ForegroundColor Red
    exit 1
}
finally {
    foreach ($server in $servers) {
        # /T also stops child processes, such as the API started by air.
        if (-not $server.HasExited) { cmd /c "taskkill /T /F /PID $($server.Id) >nul 2>&1" }
    }
}
