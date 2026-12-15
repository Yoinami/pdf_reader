$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    go test ./...
    if ($LASTEXITCODE) { throw 'Tests failed' }
    go vet ./...
    if ($LASTEXITCODE) { throw 'Vet failed' }
    New-Item -ItemType Directory -Force dist | Out-Null
    go build -buildmode=c-shared -o dist/pdfReader.dll ./cmd/dll
    if ($LASTEXITCODE) { throw 'DLL build failed' }
    go build -o dist/pdfReader.exe ./cmd/pdfreader
    if ($LASTEXITCODE) { throw 'CLI build failed' }
} finally {
    Pop-Location
}
