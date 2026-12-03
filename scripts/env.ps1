# 在当前 PowerShell 会话里启用 MinGW-w64（g++）与 CGO。
#
# 用法：
#   . .\scripts\env.ps1          # 注意前面的点，表示在当前会话生效
#   . .\scripts\env.ps1 -Check   # 只检查不修改
param(
    [switch]$Check
)

function Find-MinGW {
    # 1) 已在 PATH 里
    $g = Get-Command g++ -ErrorAction SilentlyContinue
    if ($g) { return Split-Path -Parent $g.Source }

    # 2) 用户/系统 PATH 注册表项（新装但父进程环境未刷新时）
    foreach ($scope in @('User', 'Machine')) {
        $p = [Environment]::GetEnvironmentVariable('Path', $scope)
        if (-not $p) { continue }
        foreach ($seg in ($p -split ';')) {
            if ($seg -and $seg -match 'mingw64\\bin$' -and (Test-Path (Join-Path $seg 'g++.exe'))) {
                return $seg
            }
        }
    }

    # 3) winget 便携包默认目录
    $root = Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet\Packages'
    if (Test-Path $root) {
        $hit = Get-ChildItem $root -Directory -ErrorAction SilentlyContinue |
            Where-Object { $_.Name -match 'WinLibs' } |
            ForEach-Object { Join-Path $_.FullName 'mingw64\bin' } |
            Where-Object { Test-Path (Join-Path $_ 'g++.exe') } |
            Select-Object -First 1
        if ($hit) { return $hit }
    }

    # 4) 常见手装位置
    foreach ($cand in @('C:\msys64\ucrt64\bin', 'C:\msys64\mingw64\bin', 'C:\mingw64\bin', 'C:\MinGW\bin')) {
        if (Test-Path (Join-Path $cand 'g++.exe')) { return $cand }
    }
    return $null
}

$bin = Find-MinGW
if (-not $bin) {
    Write-Host "未找到 g++。安装方式：" -ForegroundColor Yellow
    Write-Host "  winget install --id BrechtSanders.WinLibs.POSIX.UCRT -e"
    return
}

Write-Host "MinGW bin: $bin" -ForegroundColor Cyan
if ($Check) {
    & (Join-Path $bin 'g++.exe') --version | Select-Object -First 1
    return
}

if (($env:Path -split ';') -notcontains $bin) {
    $env:Path = "$bin;$env:Path"
    Write-Host "已加入当前会话 PATH" -ForegroundColor Green
}
$env:CGO_ENABLED = "1"
Write-Host "CGO_ENABLED=1" -ForegroundColor Green
g++ --version | Select-Object -First 1

