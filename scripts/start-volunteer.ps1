# Starts the local school instance and the existing, isolated LAN demo.
$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $PSScriptRoot
$bin = Join-Path $root 'bin'
$exe = Join-Path $bin 'volunteer.exe'
$localData = Join-Path $bin 'data'
$demo = Join-Path $root 'tmp\external-preview'
$demoData = Join-Path $demo 'data'
$gateway = Join-Path $PSScriptRoot 'volunteer-lan-gateway.cjs'
$legacyGateway = Join-Path $demo 'gateway.cjs'
$node = (Get-Command node.exe -CommandType Application | Select-Object -First 1).Source
$curl = (Get-Command curl.exe -CommandType Application | Select-Object -First 1).Source

foreach ($file in @($exe, (Join-Path $localData 'memos_prod.db'), (Join-Path $demoData 'memos_prod.db'), $gateway)) {
    if (!(Test-Path -LiteralPath $file -PathType Leaf)) {
        throw "Required file is missing: $file"
    }
}
$candidates = @(Get-NetIPAddress -AddressFamily IPv4 | Where-Object {
    $_.IPAddress -like '172.30.47.*' -and $_.PrefixLength -eq 24 -and $_.AddressState -eq 'Preferred'
})
if ($candidates.Count -ne 1) {
    throw 'Expected one active IPv4 address on the demo subnet 172.30.47.0/24.'
}
$lanAddress = $candidates[0].IPAddress

$logs = Join-Path $demo 'startup-logs'
New-Item -ItemType Directory -Path $logs -Force | Out-Null

function Start-VolunteerProcess {
    param($Name, $Address, $Port, $Executable, $Arguments, $WorkingDirectory, $MatchesProcess)

    $listener = Get-NetTCPConnection -State Listen -ErrorAction Stop | Where-Object LocalPort -eq $Port
    $child = $null
    if ($listener) {
        foreach ($connection in $listener) {
            $owner = Get-CimInstance Win32_Process -Filter "ProcessId=$($connection.OwningProcess)"
            if ($connection.LocalAddress -ne $Address -or !(& $MatchesProcess $owner)) {
                throw "Port $Port is already in use by an unexpected listener (PID $($connection.OwningProcess))."
            }
        }
    } else {
        $child = Start-Process -FilePath $Executable -ArgumentList $Arguments -WorkingDirectory $WorkingDirectory `
            -WindowStyle Hidden -RedirectStandardOutput (Join-Path $logs "$Name.log") `
            -RedirectStandardError (Join-Path $logs "$Name.err.log") -PassThru
    }

    $url = "http://${Address}:$Port"
    $deadline = [DateTime]::UtcNow.AddSeconds(15)
    do {
        $health = & $curl --noproxy '*' --fail --silent --max-time 2 "$url/healthz"
        if ($LASTEXITCODE -eq 0 -and $health -eq 'Service ready.') {
            $status = if ($child) { 'started' } else { 'already running' }
            Write-Host "$Name ${status}: $url/"
            return
        }
        if ($child -and $child.HasExited) { break }
        Start-Sleep -Milliseconds 250
    } while ([DateTime]::UtcNow -lt $deadline)
    throw "$Name did not become healthy. Check the logs in $logs."
}

Start-VolunteerProcess 'local' '127.0.0.1' 8081 $exe @('--addr', '127.0.0.1', '--port', '8081', '--data', "`"$localData`"") $bin {
    param($process)
    ($process.ExecutablePath -eq $exe -or $process.ExecutablePath -like "$root\tmp\volunteer-*.exe") -and
        $process.CommandLine -match '(?:^|\s)--port\s+8081(?:\s|$)'
}
Start-VolunteerProcess 'demo-backend' '127.0.0.1' 18881 $exe @('--addr', '127.0.0.1', '--port', '18881', '--data', "`"$demoData`"") $demo {
    param($process)
    ($process.ExecutablePath -eq $exe -or $process.ExecutablePath -like "$root\tmp\volunteer-*.exe") -and
        $process.CommandLine -like "*$demoData*"
}
Start-VolunteerProcess 'LAN-demo' $lanAddress 18882 $node @("`"$gateway`"", $lanAddress) $demo {
    param($process)
    $process.Name -eq 'node.exe' -and ($process.CommandLine -like "*$gateway*" -or $process.CommandLine -like "*$legacyGateway*")
}
