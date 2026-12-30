@echo off
setlocal
cd /d "%~dp0.."
if not exist dist mkdir dist
set "GO=go"
if exist go\bin\go.exe set "GO=%CD%\go\bin\go.exe"
set "CSC=%windir%\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
"%GO%" build -buildvcs=false -trimpath -ldflags="-s -w" -o dist\engine.exe . || exit /b 1
"%CSC%" /nologo /nowarn:0649 /codepage:65001 /target:exe /out:dist\IconBuilder.exe desktop\Art.cs || exit /b 1
dist\IconBuilder.exe || exit /b 1
"%CSC%" /nologo /nowarn:0649 /codepage:65001 /optimize+ /target:winexe /main:PortMate /platform:x64 /win32icon:dist\app.ico /out:dist\PortMate.exe /resource:dist\engine.exe,core /resource:desktop\RoomFirewall.ps1,firewall /r:System.Web.Extensions.dll desktop\Art.cs desktop\PortMate.cs || exit /b 1

