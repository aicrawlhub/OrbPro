@echo off
rem Double-click friendly wrapper for scripts\stockpro.ps1 (Windows Command Prompt).
rem Usage: scripts\stockpro.cmd demo   (or setup, test, scan, live, build, package)
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0stockpro.ps1" %*
if "%~1"=="" pause
