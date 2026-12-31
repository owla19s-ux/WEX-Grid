@echo off
cd /d "%~dp0"
powershell -NoProfile -Command "Get-Process WEX-Grid -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq (Join-Path (Get-Location) 'WEX-Grid.exe') } | Stop-Process"
