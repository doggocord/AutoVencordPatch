@echo off
setlocal
if "%VENCORD_BRANCH%"=="" set VENCORD_BRANCH=stable
set CGO_ENABLED=0
go build -ldflags="-H=windowsgui -X main.branch=%VENCORD_BRANCH%" --tags avp_win -o autovencordpatch.exe
if errorlevel 1 exit /b 1
echo Built autovencordpatch.exe for branch %VENCORD_BRANCH%
endlocal
