@echo off
cd /d "%~dp0"
volunteer-windows-amd64.exe --addr 127.0.0.1 --port 8081 --data "%~dp0data"
pause
