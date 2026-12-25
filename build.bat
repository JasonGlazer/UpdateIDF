@echo off
rem Build IDFVersionUpdater.exe. The first time takes several minutes.
cd /d "%~dp0"
if not exist converter\program\Transition.exe (
    echo Put Transition.exe in converter\program first, see README.md.
    exit /b 1
)
set CGO_ENABLED=1
go build -ldflags "-s -w -H=windowsgui" -o IDFVersionUpdater.exe .
