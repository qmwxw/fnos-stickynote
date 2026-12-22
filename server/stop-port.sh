#!/bin/bash

# 停止13390端口的服务
echo "Stopping service on port 13390..."

# 查找占用13390端口的进程ID
PID=$(lsof -t -i :13390)

if [ -z "$PID" ]; then
  echo "No service found on port 13390"
else
  echo "Found process $PID on port 13390"
  kill $PID
  echo "Service stopped successfully"
fi
