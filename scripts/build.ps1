# 构建脚本（Windows PowerShell）
# 用法：
#   .\scripts\build.ps1              # 纯 Go 后端
#   .\scripts\build.ps1 -Cgo         # 启用 C++ 后端（需要 g++/clang）
#
# 启用 -Cgo 时若 PATH 里没有 g++，会自动在 winget 安装目录 / MSYS2 默认目录中查找并临时加入 PATH。
param(
    [switch]$Cgo
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot

function Find-MinGW {
    $g = Get-Command g++ -ErrorAction SilentlyContinue
    if ($g) { return Split-Path -Parent $g.Source }
    foreach ($scope in @('User', 'Machine')) {
        $p = [Environment]::GetEnvironmentVariable('Path', $scope)
        if (-not $p) { continue }
        foreach ($seg in ($p -split ';')) {
            if ($seg -and (Test-Path (Join-Path $seg 'g++.exe'))) { return $seg }
        }
    }
    $pkg = Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet\Packages'
    if (Test-Path $pkg) {
        $hit = Get-ChildItem $pkg -Directory -ErrorAction SilentlyContinue |
            Where-Object { $_.Name -match 'WinLibs' } |
            ForEach-Object { Join-Path $_.FullName 'mingw64\bin' } |
            Where-Object { Test-Path (Join-Path $_ 'g++.exe') } |
            Select-Object -First 1
        if ($hit) { return $hit }
    }
    foreach ($cand in @('C:\msys64\ucrt64\bin', 'C:\msys64\mingw64\bin', 'C:\mingw64\bin', 'C:\MinGW\bin')) {
        if (Test-Path (Join-Path $cand 'g++.exe')) { return $cand }
    }
    return $null
}

Push-Location $root
try {
    if ($Cgo) {
        $bin = Find-MinGW
        if (-not $bin) {
            Write-Host "[build] 未找到 g++，无法启用 C++ 后端。" -ForegroundColor Red
            Write-Host "        安装：winget install --id BrechtSanders.WinLibs.POSIX.UCRT -e" -ForegroundColor Yellow
            exit 1
        }
        if (($env:Path -split ';') -notcontains $bin) {
            $env:Path = "$bin;$env:Path"
            Write-Host "[build] 已临时加入 PATH: $bin"
        }
        $env:CGO_ENABLED = "1"
        $v = (& g++ --version | Select-Object -First 1)
        Write-Host "[build] CGO 已启用：$v" -ForegroundColor Cyan
    }
    else {
        $env:CGO_ENABLED = "0"
        Write-Host "[build] 纯 Go 后端（不编译 C++）" -ForegroundColor Cyan
    }

    New-Item -ItemType Directory -Force -Path (Join-Path $root "bin") | Out-Null

    $commit = "dev"
    try {
        $c = git rev-parse --short HEAD 2>$null
        if ($LASTEXITCODE -eq 0 -and $c) { $commit = $c.Trim() }
    }
    catch { }

    $ldflags = "-s -w -X mouding/global.Version=0.1.0 -X mouding/global.Commit=$commit"

    Write-Host "[build] commit=$commit"
    go build -trimpath -ldflags $ldflags -o (Join-Path $root "bin/mdtx.exe") ./cmd/mdtx
    if ($LASTEXITCODE -ne 0) { throw "构建 mdtx 失败" }

    go build -trimpath -o (Join-Path $root "bin/mocklogin.exe") ./cmd/mocklogin
    if ($LASTEXITCODE -ne 0) { throw "构建 mocklogin 失败" }

    Write-Host "[build] 完成：" -ForegroundColor Green
    Get-ChildItem (Join-Path $root "bin") | Select-Object Name, Length | Format-Table -AutoSize
}
finally {
    Pop-Location
}
