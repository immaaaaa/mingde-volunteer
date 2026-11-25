param([Parameter(Mandatory)][ValidatePattern('^[1-9][0-9]\.(0[1-9]|1[0-2])\.(0|[1-9][0-9]*)$')][string]$Version)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$go = (Get-Command go.exe -CommandType Application | Select-Object -First 1).Source
$tag = "school/$Version"
$prefix = 'github.com/usememos/memos/internal/version'
$previousEnvironment = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH; CGO_ENABLED = $env:CGO_ENABLED }

Push-Location $root
try {
    $commit = git rev-parse HEAD
    if ($LASTEXITCODE -ne 0) { throw 'Cannot resolve Git HEAD.' }
    $tagCommit = git rev-list -n 1 $tag --
    if ($LASTEXITCODE -ne 0 -or $tagCommit -ne $commit) { throw "HEAD must be tagged $tag." }
    $changes = git status --porcelain --untracked-files=no
    if ($LASTEXITCODE -ne 0 -or $changes) { throw 'The tracked working tree must be clean.' }
    $output = Join-Path $root "release/$Version"
    if (Test-Path -LiteralPath $output) { throw "Release directory already exists: $output" }

    try {
        pnpm --dir web release
        if ($LASTEXITCODE -ne 0) { throw 'Frontend build failed.' }
        $env:CGO_ENABLED = '0'
        $env:GOARCH = 'amd64'
        $scratch = New-Item -ItemType Directory -Path (Join-Path $root 'tmp') -Force
        $stage = New-Item -ItemType Directory -Path (Join-Path $scratch.FullName ('package-' + [guid]::NewGuid().ToString('N')))
        foreach ($platform in @('linux', 'windows')) {
            $env:GOOS = $platform
            $name = if ($platform -eq 'windows') { 'volunteer-windows-amd64.exe' } else { 'volunteer-linux-amd64' }
            & $go build -buildvcs=false -trimpath -ldflags "-s -w -X $prefix.Version=$Version -X $prefix.Commit=$commit" -o (Join-Path $stage.FullName $name) ./cmd/memos
            if ($LASTEXITCODE -ne 0) { throw "Build failed for $platform." }
        }
        Copy-Item -LiteralPath 'release/volunteer.service' -Destination $stage.FullName
        $checksums = Get-ChildItem -LiteralPath $stage.FullName -File | Sort-Object Name | ForEach-Object {
            '{0}  {1}' -f (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant(), $_.Name
        }
        [IO.File]::WriteAllText((Join-Path $stage.FullName 'SHA256SUMS'), ($checksums -join "`n") + "`n")
        [IO.File]::WriteAllText((Join-Path $stage.FullName 'VERSION'), "Version $Version`nCommit $commit`n")
        Move-Item -LiteralPath $stage.FullName -Destination $output
        Write-Host "Packaged $tag in $output"
    } finally {
        git restore --worktree -- server/frontend/dist/index.html
    }
} finally {
    foreach ($name in $previousEnvironment.Keys) { [Environment]::SetEnvironmentVariable($name, $previousEnvironment[$name], 'Process') }
    Pop-Location
}
