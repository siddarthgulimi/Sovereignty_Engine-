@echo off
title Sovereignty Engine Suite
cd /d "%~dp0"
if /I "%PROCESSOR_ARCHITECTURE%"=="ARM64" (
  "SovereigntyEngine-arm64.exe" %*
) else (
  "SovereigntyEngine.exe" %*
)
pause
