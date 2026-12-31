@echo off
cd /d "%~dp0"
start "" "WEX-Grid.exe" --background
timeout /t 1 /nobreak >nul
start "" http://127.0.0.1:8765
