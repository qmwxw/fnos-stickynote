#!/bin/bash

# 停止13390端口的服务
echo "Stopping any existing service on port 13390..."
PID=$(lsof -t -i :13390)
if [ -n "$PID" ]; then
  kill $PID
  echo "Stopped existing service (PID: $PID)"
  sleep 1
fi

# 启动服务
echo "Starting StickyNote Personal server..."
go run main.go
