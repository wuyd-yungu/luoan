@echo off
chcp 65001 >nul
echo ==== Build Protobuf Go Code ====

:: 脚本所在目录，末尾自带 \
set SCRIPT_DIR=%~dp0
:: 项目根目录，往上跳两级到 luoan 根
set ROOT=%SCRIPT_DIR%..\..\
cd /d %ROOT%


echo GOPATH=%GOPATH%
echo SCRIPT_DIR=%SCRIPT_DIR%
echo Project Root=%ROOT%

echo.
echo 【protoc】
%SCRIPT_DIR%protoc.exe --version
echo 【protoc-gen-go】
protoc-gen-go --version
echo.

echo api\proto：
dir api\proto\
echo.

:: -I. 导入搜索根目录，编译gate.proto
%SCRIPT_DIR%protoc.exe -I. --go_out=. api/proto/gate.proto



echo api\proto\pb\：
dir api\proto\pb\
echo.


echo SUCCESS: proto pb.go 生成成功！

