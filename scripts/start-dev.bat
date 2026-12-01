@echo off
REM 一键启动本地开发环境：先起 Anvil 本地链，再起后端服务
REM 用法：双击运行，或命令行 scripts\start-dev.bat

echo ==========================================
echo   启动 Web3 钱包学习项目 - 本地开发环境
echo ==========================================
echo.

echo [1/2] 启动 Anvil 本地链 (http://127.0.0.1:8545)...
start "Anvil 本地链" cmd /k anvil

echo [2/2] 启动后端服务 (http://localhost:8080)...
cd /d %~dp0..\backend
go run ./cmd/server

pause
