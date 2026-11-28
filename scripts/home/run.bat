@echo off
rem SPDX-License-Identifier: MIT
rem PostQPN: connect to your VPS (runs run.ps1; Windows blocks double-clicked .ps1 files).
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0run.ps1" %*
