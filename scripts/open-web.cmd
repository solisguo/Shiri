@echo off
setlocal
set "data=%LOCALAPPDATA%\Shiri"
if not exist "%data%\" mkdir "%data%"
if errorlevel 1 exit /b 1
pushd "%data%" || exit /b 1
set "url=http://127.0.0.1:3334/"
curl.exe --noproxy "*" -fs --max-time 2 "%url%api/status" >nul
if errorlevel 1 (
    start "Shiri local service" "%~dp0shiri-service.exe"
    curl.exe --noproxy "*" -fs --retry 8 --retry-connrefused --retry-delay 1 --max-time 2 "%url%api/status" >nul
    if errorlevel 1 (
        echo Could not start Shiri. Check the service window for details.
        popd
        exit /b 1
    )
)
start "" "%url%"
popd
