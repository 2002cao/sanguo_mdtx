# 本地自测：起模拟服 + 跑压测，全程回环，不接触任何真实服务
# 用法：.\scripts\run-local.ps1 [-Concurrency 4] [-Qps 30] [-Duration 15s]
param(
    [int]$Concurrency = 4,
    [int]$Qps = 30,
    [string]$Duration = "15s",
    [int]$Port = 20060
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot

if (-not (Test-Path "$root/bin/mocklogin.exe")) {
    & "$PSScriptRoot/build.ps1"
}

$srv = Start-Process -FilePath "$root/bin/mocklogin.exe" -ArgumentList "-addr","127.0.0.1:$Port" -PassThru -WindowStyle Hidden
try {
    Start-Sleep -Milliseconds 600
    Write-Host "[run] 模拟服 PID=$($srv.Id) 监听 127.0.0.1:$Port" -ForegroundColor Cyan

    & "$root/bin/mdtx.exe" `
        -host 127.0.0.1 -port $Port `
        -uid 258494524 `
        -c $Concurrency -qps $Qps -d $Duration `
        -report "$root/report.json" `
        -log warn
}
finally {
    if ($srv -and -not $srv.HasExited) {
        Stop-Process -Id $srv.Id -Force
        Write-Host "[run] 模拟服已停止" -ForegroundColor Cyan
    }
}
