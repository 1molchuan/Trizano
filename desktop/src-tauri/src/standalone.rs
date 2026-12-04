use std::fs::{self, File, OpenOptions, TryLockError};
use std::net::TcpListener;
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::sync::Mutex;
use std::time::{Duration, Instant};

use crate::store::{StandaloneConfig, StandaloneStatus};

struct RunningHub {
    child: Child,
    port: u16,
    listen_all: bool,
}

#[derive(Debug, Clone)]
pub struct BundledBins {
    pub hub: PathBuf,
    pub node: PathBuf,
    pub dist: PathBuf,
}

/// Manages the desktop-owned standalone local `trizano-carbon` Hub + `trizano-h3`
/// endpoint (Mode 1 — T3code-style desktop-first mode that also exposes a full
/// local Web UI at `http://localhost:<port>`, which the Hub always accepts as
/// a passkey origin; an IP origin is not a valid WebAuthn RP ID).
pub struct StandaloneManager {
    data_dir: PathBuf,
    /// Where the bundle keeps its resources (Tauri's `bundle.resources`),
    /// among them `dist/`, the node programs for ssh and WSL nodes: beside
    /// the app on Windows, `Contents/Resources` on macOS, `/usr/lib/<app>`
    /// on Linux. None outside a bundle.
    resource_dir: Option<PathBuf>,
    inner: Mutex<Inner>,
}

struct Inner {
    running: Option<RunningHub>,
    last_error: Option<String>,
}

impl StandaloneManager {
    pub fn new(data_dir: PathBuf, resource_dir: Option<PathBuf>) -> Self {
        Self {
            data_dir,
            resource_dir,
            inner: Mutex::new(Inner {
                running: None,
                last_error: None,
            }),
        }
    }

    pub fn hub_data_dir(&self) -> PathBuf {
        self.data_dir.join("standalone-hub")
    }

    pub fn node_data_dir(&self) -> PathBuf {
        self.data_dir.join("standalone-node")
    }

    pub fn find_binaries(&self) -> Option<BundledBins> {
        let exe_name = if cfg!(windows) {
            "trizano-carbon.exe"
        } else {
            "trizano-carbon"
        };
        let node_name = if cfg!(windows) {
            "trizano-h3.exe"
        } else {
            "trizano-h3"
        };

        let mut candidates: Vec<PathBuf> = Vec::new();
        if let Ok(exe) = std::env::current_exe() {
            if let Some(dir) = exe.parent() {
                candidates.push(dir.to_path_buf());
                // macOS .app/Contents/Resources fallback
                if let Some(contents) = dir.parent() {
                    candidates.push(contents.join("Resources"));
                }
            }
        }
        if let Ok(home) = std::env::var("HOME").or_else(|_| std::env::var("USERPROFILE")) {
            candidates.push(PathBuf::from(home).join(".trizano").join("app"));
        }

        for dir in candidates {
            let hub = dir.join(exe_name);
            let node = dir.join(node_name);
            if hub.is_file() && node.is_file() {
                let dist = Self::find_dist(self.resource_dir.as_deref(), &dir);
                return Some(BundledBins { hub, node, dist });
            }
        }
        None
    }

    /// The bundle's `dist/` among its resources, else the one beside the
    /// programs, as in `~/.trizano/app`.
    fn find_dist(resource_dir: Option<&Path>, bins_dir: &Path) -> PathBuf {
        resource_dir
            .map(|r| r.join("dist"))
            .filter(|d| d.is_dir())
            .unwrap_or_else(|| bins_dir.join("dist"))
    }

    pub fn status(&self, cfg: &StandaloneConfig) -> StandaloneStatus {
        let mut guard = self.inner.lock().expect("standalone lock");
        let is_alive = if let Some(ref mut proc) = guard.running {
            match proc.child.try_wait() {
                Ok(None) => true,
                Ok(Some(code)) => {
                    guard.last_error = Some(format!("本机端点已退出（{code}）"));
                    guard.running = None;
                    false
                }
                Err(e) => {
                    guard.last_error = Some(format!("检测本机端点状态失败：{e}"));
                    guard.running = None;
                    false
                }
            }
        } else {
            false
        };

        let active_port = guard
            .running
            .as_ref()
            .map(|r| r.port)
            .unwrap_or(cfg.port);
        let active_listen_all = guard
            .running
            .as_ref()
            .map(|r| r.listen_all)
            .unwrap_or(cfg.listen_all);

        StandaloneStatus {
            running: is_alive,
            port: active_port,
            listen_all: active_listen_all,
            url: format!("http://127.0.0.1:{active_port}"),
            web_url: format!("http://localhost:{active_port}"),
            data_dir: self.hub_data_dir().display().to_string(),
            bundled_available: self.find_binaries().is_some(),
            device_name: cfg.device_name.clone(),
            has_token: cfg.token.as_deref().is_some_and(|t| !t.is_empty()),
            last_error: guard.last_error.clone(),
        }
    }

    pub async fn start(&self, requested_port: u16, listen_all: bool) -> Result<u16, String> {
        // Fast path: already running with matching config.
        {
            let mut guard = self.inner.lock().map_err(|_| "standalone lock poisoned")?;
            if let Some(ref mut proc) = guard.running {
                if proc.child.try_wait().ok().flatten().is_none()
                    && proc.port == requested_port
                    && proc.listen_all == listen_all
                {
                    return Ok(proc.port);
                }
                terminate_child(&mut proc.child);
                guard.running = None;
            }
            guard.last_error = None;
        }

        let bins = self.find_binaries().ok_or_else(|| {
            "未找到内嵌的本机服务端（trizano-carbon / trizano-h3），请确认使用完整安装包".to_string()
        })?;

        let hub_dir = self.hub_data_dir();
        stop_stale_hub(&hub_dir).await?;
        let port = pick_available_port(requested_port, listen_all)?;
        let node_dir = self.node_data_dir();
        fs::create_dir_all(&hub_dir).map_err(|e| format!("无法创建本机 Hub 目录：{e}"))?;
        fs::create_dir_all(&node_dir).map_err(|e| format!("无法创建本机 Node 目录：{e}"))?;

        let log_path = self.data_dir.join("standalone-hub.log");
        let log_file = OpenOptions::new()
            .create(true)
            .append(true)
            .open(&log_path)
            .ok();
        let stdout_cfg = log_file
            .as_ref()
            .and_then(|f| f.try_clone().ok())
            .map(Stdio::from)
            .unwrap_or_else(Stdio::null);
        let stderr_cfg = log_file.map(Stdio::from).unwrap_or_else(Stdio::null);

        let bind_host = if listen_all { "0.0.0.0" } else { "127.0.0.1" };
        let listen_addr = format!("{bind_host}:{port}");

        let mut cmd = Command::new(&bins.hub);
        cmd.arg("--listen")
            .arg(&listen_addr)
            .arg("--data")
            .arg(&hub_dir)
            .arg("--node-bin")
            .arg(&bins.node)
            .arg("--node-root")
            .arg(&node_dir);

        if bins.dist.is_dir() {
            cmd.arg("--node-dist").arg(&bins.dist);
        }

        cmd.env("PATH", enriched_path())
            .stdin(Stdio::null())
            .stdout(stdout_cfg)
            .stderr(stderr_cfg);

        #[cfg(windows)]
        {
            use std::os::windows::process::CommandExt;
            const CREATE_NO_WINDOW: u32 = 0x0800_0000;
            cmd.creation_flags(CREATE_NO_WINDOW);
        }

        let child = cmd
            .spawn()
            .map_err(|e| format!("启动本机 Hub 失败：{e}"))?;

        {
            let mut guard = self.inner.lock().map_err(|_| "standalone lock poisoned")?;
            guard.running = Some(RunningHub {
                child,
                port,
                listen_all,
            });
        }

        // Wait until the local Hub answers HTTP on 127.0.0.1:<port>.
        let probe_url = format!("http://127.0.0.1:{port}/");
        let client = reqwest::Client::builder()
            .timeout(Duration::from_secs(2))
            .build()
            .map_err(|e| format!("http client error: {e}"))?;
        let deadline = Instant::now() + Duration::from_secs(18);

        while Instant::now() < deadline {
            // Check whether child crashed prematurely.
            {
                let mut guard = self.inner.lock().map_err(|_| "standalone lock poisoned")?;
                if let Some(ref mut proc) = guard.running {
                    if let Ok(Some(exit)) = proc.child.try_wait() {
                        guard.running = None;
                        let msg = format!(
                            "本机端点启动后异常退出（{exit}），日志：{}",
                            log_path.display()
                        );
                        guard.last_error = Some(msg.clone());
                        return Err(msg);
                    }
                }
            }
            if let Ok(resp) = client.get(&probe_url).send().await {
                if resp.status().is_success() || resp.status().as_u16() < 500 {
                    return Ok(port);
                }
            }
            tokio::time::sleep(Duration::from_millis(150)).await;
        }

        self.stop();
        let msg = format!(
            "等待本机端点就绪超时（127.0.0.1:{port}），日志：{}",
            log_path.display()
        );
        if let Ok(mut guard) = self.inner.lock() {
            guard.last_error = Some(msg.clone());
        }
        Err(msg)
    }

    pub fn stop(&self) {
        if let Ok(mut guard) = self.inner.lock() {
            if let Some(ref mut proc) = guard.running {
                terminate_child(&mut proc.child);
            }
            guard.running = None;
        }
    }

    /// Stops the local node daemon, which outlives the hub that started it:
    /// `trizano-h3 stop` has it stop its agents and exit, if it runs.
    pub fn stop_node(&self) -> Result<(), String> {
        let Some(bins) = self.find_binaries() else {
            return Ok(());
        };
        let mut cmd = Command::new(&bins.node);
        cmd.arg("stop").arg("--root").arg(self.node_data_dir());

        #[cfg(windows)]
        {
            use std::os::windows::process::CommandExt;
            const CREATE_NO_WINDOW: u32 = 0x0800_0000;
            cmd.creation_flags(CREATE_NO_WINDOW);
        }

        let out = cmd.output().map_err(|e| format!("无法停止本机节点：{e}"))?;
        if out.status.success() {
            Ok(())
        } else {
            Err(format!(
                "停止本机节点失败：{}",
                String::from_utf8_lossy(&out.stderr).trim()
            ))
        }
    }

    /// Automatically approves a DeviceKey pairing code against the desktop's OWN
    /// standalone local Hub via its local admin socket (`trizano-carbon approve`).
    pub fn auto_approve(&self, code: &str) -> Result<(), String> {
        let trimmed = code.trim();
        if trimmed.is_empty() {
            return Err("配对码不能为空".to_string());
        }
        let bins = self
            .find_binaries()
            .ok_or_else(|| "未找到本机 trizano-carbon 命令".to_string())?;
        let hub_dir = self.hub_data_dir();

        let mut cmd = Command::new(&bins.hub);
        cmd.arg("approve")
            .arg("--data")
            .arg(&hub_dir)
            .arg(trimmed)
            .env("PATH", enriched_path());

        #[cfg(windows)]
        {
            use std::os::windows::process::CommandExt;
            const CREATE_NO_WINDOW: u32 = 0x0800_0000;
            cmd.creation_flags(CREATE_NO_WINDOW);
        }

        let output = cmd
            .output()
            .map_err(|e| format!("自动批准本机配对失败：{e}"))?;

        if !output.status.success() {
            let stderr = String::from_utf8_lossy(&output.stderr).trim().to_string();
            let stdout = String::from_utf8_lossy(&output.stdout).trim().to_string();
            let detail = if !stderr.is_empty() { stderr } else { stdout };
            return Err(format!("自动批准本机配对失败：{detail}"));
        }
        Ok(())
    }
}

impl Drop for StandaloneManager {
    fn drop(&mut self) {
        self.stop();
    }
}

fn pick_available_port(preferred: u16, listen_all: bool) -> Result<u16, String> {
    let host = if listen_all { "0.0.0.0" } else { "127.0.0.1" };
    for offset in 0..25u16 {
        let candidate = preferred.saturating_add(offset);
        if candidate < 1024 {
            continue;
        }
        if TcpListener::bind((host, candidate)).is_ok() {
            return Ok(candidate);
        }
    }
    Err(format!("端口 {preferred} 附近均被占用，请换一个端口号"))
}

/// Stops the hub a previous run left holding `hub_dir` (after a crash, or a
/// kill that skipped `stop`), so the one about to start can take it. The
/// hub holds `hub.lock` while it runs and writes its pid to `hub.pid`.
async fn stop_stale_hub(hub_dir: &Path) -> Result<(), String> {
    let lock = match File::open(hub_dir.join("hub.lock")) {
        Ok(f) => f,
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => return Ok(()),
        Err(e) => return Err(format!("无法检查本机 Hub 的数据目录：{e}")),
    };
    let held = |lock: &File| match lock.try_lock() {
        Ok(()) => lock
            .unlock()
            .map(|()| false)
            .map_err(|e| format!("无法检查本机 Hub 的数据目录：{e}")),
        Err(TryLockError::WouldBlock) => Ok(true),
        Err(TryLockError::Error(e)) => Err(format!("无法检查本机 Hub 的数据目录：{e}")),
    };
    if !held(&lock)? {
        return Ok(());
    }
    let pid = fs::read_to_string(hub_dir.join("hub.pid")).map_err(|e| {
        format!("上次运行的本机 Hub 还占用着数据目录，读不到它的进程号（{e}），请在任务管理器里结束 trizano-carbon 后重试")
    })?;
    let pid = pid.trim();
    kill_pid(pid);
    let deadline = Instant::now() + Duration::from_secs(5);
    while held(&lock)? {
        if Instant::now() >= deadline {
            return Err(format!(
                "上次运行的本机 Hub（进程 {pid}）没有退出，请在任务管理器里结束它后重试"
            ));
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    Ok(())
}

fn kill_pid(pid: &str) {
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        let _ = Command::new("taskkill")
            .args(["/F", "/PID", pid])
            .creation_flags(CREATE_NO_WINDOW)
            .status();
    }
    #[cfg(unix)]
    {
        let _ = Command::new("kill").args(["-TERM", pid]).status();
    }
}

fn terminate_child(child: &mut Child) {
    #[cfg(unix)]
    {
        let pid = child.id().to_string();
        let _ = Command::new("kill").args(["-TERM", &pid]).status();
        let deadline = Instant::now() + Duration::from_secs(3);
        while Instant::now() < deadline {
            if child.try_wait().ok().flatten().is_some() {
                return;
            }
            std::thread::sleep(Duration::from_millis(80));
        }
    }
    let _ = child.kill();
    let _ = child.wait();
}

/// macOS / Linux GUI bundles inherit a minimal PATH (/usr/bin:/bin); enrich it
/// so the local node discovers Homebrew, Claude, Codex, Antigravity, Node, etc.
fn enriched_path() -> String {
    let existing = std::env::var("PATH").unwrap_or_default();
    let mut parts: Vec<String> = Vec::new();
    if let Ok(home) = std::env::var("HOME").or_else(|_| std::env::var("USERPROFILE")) {
        let h = Path::new(&home);
        for rel in [
            ".local/bin",
            ".cargo/bin",
            "go/bin",
            ".bun/bin",
            ".npm-global/bin",
            ".volta/bin",
            ".asdf/shims",
            ".mise/shims",
        ] {
            parts.push(h.join(rel).display().to_string());
        }
    }
    #[cfg(target_os = "macos")]
    {
        parts.push("/opt/homebrew/bin".to_string());
        parts.push("/opt/homebrew/sbin".to_string());
        parts.push("/usr/local/bin".to_string());
        parts.push("/usr/local/go/bin".to_string());
    }
    #[cfg(target_os = "linux")]
    {
        parts.push("/usr/local/bin".to_string());
        parts.push("/usr/local/go/bin".to_string());
        parts.push("/opt/node24/bin".to_string());
    }
    let sep = if cfg!(windows) { ";" } else { ":" };
    for seg in existing.split(sep) {
        if !seg.is_empty() && !parts.iter().any(|p| p == seg) {
            parts.push(seg.to_string());
        }
    }
    parts.join(sep)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn dist_among_resources_else_beside_programs() {
        let base =
            std::env::temp_dir().join(format!("molchuan-dist-test-{}", uuid::Uuid::new_v4()));
        let resources = base.join("resources");
        let bins = base.join("bins");
        fs::create_dir_all(resources.join("dist")).unwrap();
        fs::create_dir_all(&bins).unwrap();
        assert_eq!(
            StandaloneManager::find_dist(Some(&resources), &bins),
            resources.join("dist")
        );
        // Resources without dist/, or no bundle: the directory beside the programs.
        assert_eq!(
            StandaloneManager::find_dist(Some(&bins), &bins),
            bins.join("dist")
        );
        assert_eq!(StandaloneManager::find_dist(None, &bins), bins.join("dist"));
        fs::remove_dir_all(&base).unwrap();
    }
}
