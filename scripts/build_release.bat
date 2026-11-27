@echo off
chcp 65001 >nul
setlocal

echo ========================================================
echo   MedMarket Intelligence v1.0.0 - Production Build
echo ========================================================
echo.

echo [1/4] Running Go static analysis (go vet)...
go vet ./...
if %errorlevel% neq 0 (
    echo [ERROR] go vet failed!
    exit /b %errorlevel%
)

echo.
echo [2/4] Running full Go test suite...
go test ./...
if %errorlevel% neq 0 (
    echo [ERROR] Go tests failed!
    exit /b %errorlevel%
)

echo.
echo [3/4] Building React/TypeScript frontend...
pushd frontend
call npm run build
set FRONTEND_ERR=%errorlevel%
popd
if %FRONTEND_ERR% neq 0 (
    echo [ERROR] Frontend build failed!
    exit /b %FRONTEND_ERR%
)

echo.
echo [4/4] Building standalone Windows executable with Wails...
wails build -clean
if %errorlevel% neq 0 (
    echo [ERROR] Wails production build failed!
    exit /b %errorlevel%
)

echo.
echo ========================================================
echo   BUILD SUCCEEDED!
echo   Output: build\bin\medmarket-intelligence.exe
echo ========================================================
endlocal