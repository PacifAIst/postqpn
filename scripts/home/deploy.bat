@echo off
rem SPDX-License-Identifier: MIT
rem PostQPN: set up your VPS once (runs deploy.ps1; Windows blocks double-clicked .ps1 files).
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0deploy.ps1" %*
