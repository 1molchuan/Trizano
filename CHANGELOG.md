# 更新日志

本文件记录 Trizano 各版本的用户可见变更，遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 约定。

## [Unreleased]

### 新增
- 桌面端自动更新：接入 MyGo 签名更新与增量更新，支持自动检查与后台下载、macOS 菜单与托盘「检查更新…」入口，以及 Web 设置 → 关于中的「桌面应用」状态区块。
- 独立模式重启确认：本机节点仍有运行中任务时，重启更新前可选择仍要重启、等任务结束后重启或取消。

### 修复
- 独立模式本机节点 `trizano-h3` 复制到用户数据目录按构建号运行，避免 Windows 自更新时因进程占用安装目录文件失败。

## [0.10.0]

### 变更
- 统一协议与客户端命名至 Trizano（`trizano-carbon`、`trizano-h3`、`~/.trizano/`、`trizano.*.v1`）。
- 桌面端迁移至 MyGo（`desktop-go/`），支持 macOS、Windows 与 Linux 原生外壳、系统托盘与独立/远端双模式。
- 随 GitHub Release 发布全平台桌面安装包、Hub 压缩包与 Android APK。
