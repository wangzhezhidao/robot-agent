#!/bin/bash
# 编译windows,linux,macos可执行文件 为arm64和amd64架构

set -e

build_windows_amd64() {
    echo "Building windows/amd64..."
    GOOS=windows GOARCH=amd64 go build -o bin/agent/windows/amd64/agent.exe ./cmd/agent/main.go
}

build_windows_arm64() {
    echo "Building windows/arm64..."
    GOOS=windows GOARCH=arm64 go build -o bin/agent/windows/arm64/agent.exe ./cmd/agent/main.go
}

build_linux_amd64() {
    echo "Building linux/amd64..."
    GOOS=linux GOARCH=amd64 go build -o bin/agent/linux/amd64/agent ./cmd/agent/main.go
}

build_linux_arm64() {
    echo "Building linux/arm64..."
    GOOS=linux GOARCH=arm64 go build -o bin/agent/linux/arm64/agent ./cmd/agent/main.go
}

build_macos_amd64() {
    echo "Building macos/amd64..."
    GOOS=darwin GOARCH=amd64 go build -o bin/agent/macos/amd64/agent ./cmd/agent/main.go
}

build_macos_arm64() {
    echo "Building macos/arm64..."
    GOOS=darwin GOARCH=arm64 go build -o bin/agent/macos/arm64/agent ./cmd/agent/main.go
}

all() {
    build_windows_amd64
    build_windows_arm64
    build_linux_amd64
    build_linux_arm64
    build_macos_amd64
    build_macos_arm64
    echo "All builds completed."
}

TARGET="${1:-all}"

case "$TARGET" in
    all)              all ;;
    win-amd)        build_windows_amd64 ;;
    win-arm)        build_windows_arm64 ;;
    linux-amd)      build_linux_amd64 ;;
    linux-arm)      build_linux_arm64 ;;
    macos-amd)      build_macos_amd64 ;;
    macos-arm)      build_macos_arm64 ;;
    *)
        echo "Usage: $0 [all|win-amd|win-arm|linux-amd|linux-arm|macos-amd|macos-arm]"
        exit 1
        ;;
esac
