# Makes, checks and restores encrypted database backups. See README.md.
#   .\backup.ps1 create
#   .\backup.ps1 check [file]
#   .\backup.ps1 restore <file> <new database>
#   .\backup.ps1 -Source neon            back up the database on Neon
#   .\backup.ps1 -Source neon check
# No $ErrorActionPreference = 'Stop': with it, redirecting the output to a log
# file would turn the first line on stderr into a crash.
[CmdletBinding(PositionalBinding = $false)]
param(
    [ValidateSet('laptop', 'neon')][string]$Source = 'laptop',
    [Parameter(ValueFromRemainingArguments)][string[]]$Rest = @()
)
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Host 'Go tidak ditemukan. Pasang Go, atau buka terminal baru.' -ForegroundColor Red
    exit 1
}

$backend = Join-Path $PSScriptRoot 'backend'
go build -C $backend -o bin/backup.exe ./cmd/backup
if ($LASTEXITCODE -ne 0) { exit 1 }

# The current folder stays, so that a relative file name means what was typed.
& (Join-Path $backend 'bin\backup.exe') -project $PSScriptRoot -source $Source.ToLower() @Rest
exit $LASTEXITCODE
