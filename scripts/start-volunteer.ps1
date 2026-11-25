# Starts only the local school service, using its existing data directory.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$bin = Join-Path $root 'bin'
$exe = Join-Path $bin 'volunteer.exe'
$data = Join-Path $bin 'data'
$logs = Join-Path $root 'tmp'
$url = 'http://127.0.0.1:8081'
$curl = (Get-Command curl.exe -CommandType Application | Select-Object -First 1).Source

if (!(Test-Path -LiteralPath $exe -PathType Leaf)) { throw 'Build bin/volunteer.exe first.' }
New-Item -ItemType Directory -Path $logs -Force | Out-Null
$listeners = @(Get-NetTCPConnection -State Listen | Where-Object LocalPort -eq 8081)
$child = $null
if ($listeners.Count) {
    foreach ($listener in $listeners) {
        $owner = Get-CimInstance Win32_Process -Filter "ProcessId=$($listener.OwningProcess)"
        if ($listener.LocalAddress -ne '127.0.0.1' -or ($owner.ExecutablePath -ne $exe -and $owner.ExecutablePath -notlike "$root\tmp\volunteer-*.exe")) {
            throw 'An unexpected process is listening on port 8081.'
        }
    }
} else {
    $child = Start-Process -FilePath $exe -ArgumentList @('--addr','127.0.0.1','--port','8081','--data',"`"$data`"") `
        -WorkingDirectory $bin -WindowStyle Hidden -RedirectStandardOutput (Join-Path $logs 'volunteer.log') `
        -RedirectStandardError (Join-Path $logs 'volunteer.err.log') -PassThru
}

$deadline = [DateTime]::UtcNow.AddSeconds(15)
do {
    $health = & $curl --noproxy '*' --fail --silent --max-time 2 "$url/healthz"
    if ($LASTEXITCODE -eq 0 -and $health -eq 'Service ready.') {
        Write-Host "Volunteer service ready at $url/"
        return
    }
    if ($child -and $child.HasExited) { break }
    Start-Sleep -Milliseconds 250
} while ([DateTime]::UtcNow -lt $deadline)
throw "Volunteer service did not become healthy. Check $logs/volunteer.err.log."
