# Builds mullsocks.exe. Tags/ldflags mirror sing-box's own Windows release.
param([string]$Version = "0.2.0")
$env:CGO_ENABLED = '0'
# Exit codes, not $ErrorActionPreference: PowerShell 5 treats any go stderr line as an error.
go vet ./...;                                                if ($LASTEXITCODE) { exit 1 }
go test -ldflags=-checklinkname=0 ./...;                     if ($LASTEXITCODE) { exit 1 }
go build -trimpath -ldflags "-s -w -checklinkname=0 -X main.version=$Version" `
  -o mullsocks.exe .;                                        if ($LASTEXITCODE) { exit 1 }
Write-Host "built mullsocks.exe $Version"
