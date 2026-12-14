@echo off
rem Build ONE exe and package it twice (WorkBuddy / DSH). The edition is decided at
rem runtime by the json file next to the exe, so both zips carry the same binary.
rem
rem Usage:  tools\build.cmd [server]
rem   server  optional base URL written into each json, e.g. https://www.runwuai.com
rem           omit it to let the exe use its saved / built-in server.
rem
rem Output: dist\*.zip (see tools\package.ps1).
rem NOTE: keep this file ASCII-only -- cmd on zh-CN reads it as GBK.
cd /d "%~dp0.."
wails build
if errorlevel 1 exit /b 1
powershell -NoProfile -ExecutionPolicy Bypass -File tools\package.ps1 -Server "%~1"
if errorlevel 1 exit /b 1
echo.
echo Done.
