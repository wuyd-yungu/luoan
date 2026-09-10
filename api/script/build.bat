@echo off
echo ==== Build Protobuf Go Code ====

:: script dir, trailing backslash
set SCRIPT_DIR=%~dp0
:: project root, two levels up
set ROOT=%SCRIPT_DIR%..\..\
cd /d %ROOT%

echo GOPATH=%GOPATH%
echo SCRIPT_DIR=%SCRIPT_DIR%
echo Project Root=%ROOT%

echo.
echo [protoc]
%SCRIPT_DIR%protoc.exe --version
echo [protoc-gen-go]
protoc-gen-go --version
echo [protoc-gen-go-grpc]
protoc-gen-go-grpc --version
echo.

echo proto sources:
dir /s /b api\proto\*.proto
echo.

:: -I. import root, compile all protos (messages + grpc service)
:: go_package decides output: gate -> api/gate/v1, login -> api/login/v1, logic -> api/logic/v1, chat -> api/chat/v1, battle -> api/battle/v1
%SCRIPT_DIR%protoc.exe -I. --go_out=. --go-grpc_out=. api/proto/gate/v1/gate.proto api/proto/login/v1/login.proto api/proto/logic/v1/logic.proto api/proto/chat/v1/chat.proto api/proto/battle/v1/battle.proto

echo generated:
dir /s /b api\gate\v1\*.go api\login\v1\*.go api\logic\v1\*.go api\chat\v1\*.go api\battle\v1\*.go 2>nul
echo.

echo SUCCESS: proto pb.go / pb_grpc.go generated!
