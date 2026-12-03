@echo off
rem One-click AFK launcher. Runs scripts/afk.sh through Git Bash.
rem Usage: afk.cmd [start^|stop^|status^|-f^|--dry-run]
setlocal
chcp 65001 >nul

set "SCRIPT=%~dp0afk.sh"
set "BASH=%ProgramFiles%\Git\bin\bash.exe"
if not exist "%BASH%" set "BASH=%ProgramFiles%\Git\usr\bin\bash.exe"
if not exist "%BASH%" (
    where bash >nul 2>nul
    if errorlevel 1 (
        echo [afk] Git Bash not found. Install Git for Windows.
        exit /b 1
    )
    set "BASH=bash"
)

"%BASH%" "%SCRIPT%" %*
exit /b %ERRORLEVEL%
