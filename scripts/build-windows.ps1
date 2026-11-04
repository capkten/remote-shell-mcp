$ErrorActionPreference = 'Stop'
$repo = Split-Path $PSScriptRoot -Parent
Push-Location $repo
try {
    $version = (Get-Content desktop/package.json -Raw | ConvertFrom-Json).version
    go test ./...
    if ($LASTEXITCODE) { throw 'Go tests failed' }
    go vet ./...
    if ($LASTEXITCODE) { throw 'Go vet failed' }
    New-Item -ItemType Directory -Force dev-bin | Out-Null
    go build -trimpath -o dev-bin/remote-shell-mcpd.exe ./cmd/remote-shell-mcpd
    if ($LASTEXITCODE) { throw 'Daemon build failed' }
    go build -trimpath "-ldflags=-X=main.version=$version" -o dev-bin/remote-shell-mcp.exe ./cmd/remote-shell-mcp
    if ($LASTEXITCODE) { throw 'MCP build failed' }
    Push-Location desktop
    try {
        npm ci --no-audit --no-fund
        if ($LASTEXITCODE) { throw 'npm ci failed' }
        npm run prepare:electron
        if ($LASTEXITCODE) { throw 'Electron download failed' }
        npm run package
        if ($LASTEXITCODE) { throw 'Desktop package failed' }
    } finally { Pop-Location }
} finally { Pop-Location }
