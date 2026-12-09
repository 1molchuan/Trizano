# 内存预算

一条命令检查桌面程序（`desktop-go`）走完一条固定路线后各站的内存，超出 `budget.json` 里的上限就失败（退出码 1）：

```sh
native/membudget/run.sh /tmp/membudget
```

要 Docker、Go 和 Node 22 以上，一次约 5 分钟。不要在 worktree 里跑 pnpm，这里也用不到。

## 它做什么

- 用当前 worktree 构建 hub、节点、假智能体，以及带 MyGo automation 插件的桌面程序。automation 插件经 `-overlay` 加入，不往 worktree 里写文件。
- 第一次运行时，用 `Dockerfile` 构建镜像 `trizano-membudget:1`（Debian 13 的 GTK 4.18、Xvfb、中日韩字体）。
- 在 47990–47999 里找一个空闲端口，起一个临时 hub，状态都放在 `<工作目录>/state`。
- 造数据：对拍台的 `seed.mjs`，加上 `bulk.mjs`（120 个短会话、两条 300 轮的长会话、一个带三张截图的会话）。
- 在容器里的 1920×1200 虚拟屏上运行程序。容器里没有显卡，MyGo 用 CPU 绘制，和没有显卡的 Linux 一样。
- `pair.mjs` 配对；`route.mjs` 走路线，最后 `down.sh` 收掉容器、hub、节点和它的终端。

## 站与数字

| 站 | 做了什么 |
|---|---|
| `home` | 启动 15 秒后的首页 |
| `long` | 打开长会话，加载全部更早的轮次并滚到头 |
| `images` | 打开截图会话，展开图片条 |
| `sessions` | 再开四个会话 |
| `panes` | 打开文件、Git、终端窗格 |
| `idle` | 回到新会话页，停 `IDLE_MS`（默认 60 秒） |
| `hidden` | 关窗口（藏到托盘），停 `HIDDEN_MS`（默认 30 秒） |

每站记两个数，单位都是 MB：

- `anon`：进程的匿名内存，取 `smaps_rollup` 的 `Pss_Anon`。
- `goLive`：Go 堆里活着的对象，取程序自己导出的内存报告里的 `heap/objects`（导出前先做一次 GC）。

`budget.json` 里每个数是 2026-12-09 三次实测里的最大值加约 25% 的余量。改了什么让内存涨了，先弄清楚涨在哪：结果在 `<工作目录>/result.json`，每站的内存报告在 `<工作目录>/data/top.onemolchuan.code.desktop/diagnostics/`；要每站的 heap.pprof，用 `TRIZANO_MEMPROFILE=1 native/membudget/run.sh <工作目录>` 跑（程序默认不采样堆，采样本身常驻约 2 MiB）。只有确实该涨时才改上限，并在提交说明里写理由。

这里量的是 CPU 绘制：Windows 上 Direct3D、macOS 上 Metal 那一层的内存这里没有（见内存报告的 `gpu`、`regions`）。
