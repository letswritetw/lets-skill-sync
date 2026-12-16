@echo off
rem Double-click installer for lss on Windows.
rem Downloads the latest release, verifies its checksum, adds it to PATH, then opens the interface.
setlocal
title Let's Skills Sync installer
echo Installing lss (Let's Skills Sync) ...
echo.
if defined LSS_INSTALLER (
  powershell -NoProfile -ExecutionPolicy Bypass -File "%LSS_INSTALLER%"
) else (
  powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://raw.githubusercontent.com/letswritetw/lets-skill-sync/main/install.ps1 | iex"
)
if errorlevel 1 (
  echo.
  echo Install failed. See the message above.
  if not defined LSS_NO_LAUNCH pause
  exit /b 1
)
set "LSS_DIR=%LOCALAPPDATA%\Programs\lss"
if defined INSTALL_DIR set "LSS_DIR=%INSTALL_DIR%"
if defined LSS_NO_LAUNCH exit /b 0
echo.
echo Opening lss in your browser. It runs in the background; stop it with "Quit lss" in its settings page.
start "lss" "%LSS_DIR%\lss.exe"
timeout /t 5 >nul
