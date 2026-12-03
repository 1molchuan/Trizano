mod crypto;
mod forward;
mod proxy;
mod standalone;
mod store;

#[cfg(target_os = "macos")]
use std::process::Command;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};

use rand::RngCore;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{AppHandle, Manager, RunEvent, WebviewUrl, WebviewWindowBuilder, WindowEvent};
use tauri_plugin_notification::{NotificationExt, PermissionState};
use tauri_plugin_opener::OpenerExt;

use crate::crypto::DeviceKey;
use crate::forward::ForwardManager;
use crate::proxy::{DesktopRuntime, NativeHooks};
use crate::standalone::StandaloneManager;
use crate::store::{DesktopMode, HubStore};

struct DesktopAppState {
    standalone: Arc<StandaloneManager>,
    forwards: Arc<ForwardManager>,
    quitting: AtomicBool,
    tray_status: Mutex<Option<MenuItem<tauri::Wry>>>,
    tray_web: Mutex<Option<MenuItem<tauri::Wry>>>,
    tray_web_url: Mutex<Option<String>>,
}

struct TauriNativeHooks {
    app: AppHandle,
}

impl NativeHooks for TauriNativeHooks {
    fn open_external(&self, url: &str) -> Result<(), String> {
        self.app
            .opener()
            .open_url(url, None::<&str>)
            .map_err(|e| format!("无法打开外部链接：{e}"))
    }

    fn set_badge(&self, waiting: u32, running: u32) {
        #[cfg(any(target_os = "macos", target_os = "linux"))]
        if let Some(window) = self.app.get_webview_window("main") {
            let count = if waiting > 0 {
                Some(waiting as i64)
            } else {
                None
            };
            let _ = window.set_badge_count(count);
        }

        let label = match (waiting, running) {
            (0, 0) => "状态：空闲".to_string(),
            (w, 0) => format!("待确认：{w}"),
            (0, r) => format!("运行中：{r}"),
            (w, r) => format!("待确认：{w} · 运行中：{r}"),
        };
        if let Some(st) = self.app.try_state::<DesktopAppState>() {
            if let Ok(guard) = st.tray_status.lock() {
                if let Some(item) = guard.as_ref() {
                    let _ = item.set_text(&label);
                }
            }
        }
        if let Some(tray) = self.app.tray_by_id("main-tray") {
            let tooltip = if waiting > 0 {
                format!("Trizano（{waiting} 个待确认）")
            } else if running > 0 {
                format!("Trizano（{running} 个运行中）")
            } else {
                "Trizano".to_string()
            };
            let _ = tray.set_tooltip(Some(tooltip));
        }
    }

    fn notify(&self, title: &str, body: &str) -> Result<(), String> {
        let notif = self.app.notification();
        if let Ok(state) = notif.permission_state() {
            match state {
                PermissionState::Denied => {
                    return Err("系统已关闭 Trizano 的通知权限，请在系统设置中允许通知".to_string());
                }
                PermissionState::Prompt | PermissionState::PromptWithRationale => {
                    if let Ok(PermissionState::Denied) = notif.request_permission() {
                        return Err("系统已拒绝通知权限".to_string());
                    }
                }
                PermissionState::Granted => {}
            }
        }
        notif
            .builder()
            .title(title)
            .body(body)
            .show()
            .map_err(|e| format!("发送系统通知失败：{e}"))
    }

    fn notification_permission(&self) -> Result<String, String> {
        let state = self
            .app
            .notification()
            .permission_state()
            .map_err(|e| format!("读取通知权限失败：{e}"))?;
        Ok(permission_state_str(state).to_string())
    }

    fn request_notification_permission(&self) -> Result<String, String> {
        let state = self
            .app
            .notification()
            .request_permission()
            .map_err(|e| format!("请求通知权限失败：{e}"))?;
        Ok(permission_state_str(state).to_string())
    }

    fn focus_window(&self) {
        show_main_window(&self.app);
    }

    fn start_dragging(&self) {
        if let Some(window) = self.app.get_webview_window("main") {
            let _ = window.start_dragging();
        }
    }

    fn sync_tray_web_url(&self, web_url: Option<String>) {
        if let Some(st) = self.app.try_state::<DesktopAppState>() {
            if let Ok(mut u) = st.tray_web_url.lock() {
                *u = web_url.clone();
            }
            if let Ok(guard) = st.tray_web.lock() {
                if let Some(item) = guard.as_ref() {
                    if let Some(url) = web_url {
                        let _ = item.set_text(format!("打开本地 Web 端 ({url})"));
                        let _ = item.set_enabled(true);
                    } else {
                        let _ = item.set_text("本地 Web 端（未启动）");
                        let _ = item.set_enabled(false);
                    }
                }
            }
        }
    }
}

fn permission_state_str(state: PermissionState) -> &'static str {
    match state {
        PermissionState::Granted => "granted",
        PermissionState::Denied => "denied",
        PermissionState::Prompt | PermissionState::PromptWithRationale => "default",
    }
}

fn current_platform() -> &'static str {
    if cfg!(target_os = "macos") {
        "macos"
    } else if cfg!(target_os = "windows") {
        "windows"
    } else {
        "linux"
    }
}

fn detect_device_names() -> (String, String) {
    let raw_host = hostname::get()
        .ok()
        .and_then(|h| h.into_string().ok())
        .map(|s| s.trim_end_matches(".local").trim().to_string())
        .filter(|s| !s.is_empty())
        .unwrap_or_else(|| "Desktop".to_string());

    #[cfg(target_os = "macos")]
    let friendly = Command::new("scutil")
        .args(["--get", "ComputerName"])
        .output()
        .ok()
        .filter(|o| o.status.success())
        .map(|o| String::from_utf8_lossy(&o.stdout).trim().to_string())
        .filter(|s| !s.is_empty())
        .unwrap_or_else(|| raw_host.clone());

    #[cfg(not(target_os = "macos"))]
    let friendly = raw_host.clone();

    let os_tag = if cfg!(target_os = "macos") {
        "macOS 桌面端"
    } else if cfg!(target_os = "windows") {
        "Windows 桌面端"
    } else {
        "Linux 桌面端"
    };
    (raw_host, format!("{friendly} · {os_tag}"))
}

fn generate_secret() -> String {
    let mut bytes = [0u8; 32];
    rand::rngs::OsRng.fill_bytes(&mut bytes);
    bytes.iter().map(|b| format!("{b:02x}")).collect()
}

fn show_main_window(app: &AppHandle) {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
    }
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let app = tauri::Builder::default()
        // A second launch (the window closed to the tray, then the app opened
        // again) shows this instance's window instead of starting another
        // that would fight it over the local hub.
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            show_main_window(app)
        }))
        .plugin(tauri_plugin_notification::init())
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_window_state::Builder::default().build())
        .setup(|app| {
            let data_dir = app
                .path()
                .app_data_dir()
                .map_err(|e| format!("failed to resolve app data dir: {e}"))?;
            let device_key = Arc::new(DeviceKey::load_or_create(&data_dir.join("device_key.pem"))?);
            let hubs = Arc::new(HubStore::load(data_dir.join("hubs.json")));
            let resource_dir = app.path().resource_dir().ok();
            let standalone = Arc::new(StandaloneManager::new(data_dir.clone(), resource_dir));
            let forwards = Arc::new(ForwardManager::new());
            let (host, device_title) = detect_device_names();
            let secret = generate_secret();

            // Build system tray menu for resident background operation.
            let show_item =
                MenuItem::with_id(app, "show", "打开 Trizano", true, None::<&str>)?;
            let status_item = MenuItem::with_id(app, "status", "状态：空闲", false, None::<&str>)?;
            let web_item =
                MenuItem::with_id(app, "open_web", "本地 Web 端（未启动）", false, None::<&str>)?;
            let sep1 = PredefinedMenuItem::separator(app)?;
            let reload_item = MenuItem::with_id(app, "reload", "重新加载界面", true, None::<&str>)?;
            let sep2 = PredefinedMenuItem::separator(app)?;
            let quit_item =
                MenuItem::with_id(app, "quit", "退出 Trizano", true, None::<&str>)?;
            let tray_menu = Menu::with_items(
                app,
                &[
                    &show_item,
                    &status_item,
                    &web_item,
                    &sep1,
                    &reload_item,
                    &sep2,
                    &quit_item,
                ],
            )?;

            app.manage(DesktopAppState {
                standalone: standalone.clone(),
                forwards: forwards.clone(),
                quitting: AtomicBool::new(false),
                tray_status: Mutex::new(Some(status_item)),
                tray_web: Mutex::new(Some(web_item)),
                tray_web_url: Mutex::new(None),
            });

            let mut tray_builder = TrayIconBuilder::with_id("main-tray")
                .menu(&tray_menu)
                .tooltip("Trizano")
                .show_menu_on_left_click(false)
                .on_tray_icon_event(|tray, event| {
                    if let TrayIconEvent::Click {
                        button: MouseButton::Left,
                        button_state: MouseButtonState::Up,
                        ..
                    } = event
                    {
                        show_main_window(tray.app_handle());
                    }
                })
                .on_menu_event(|app, event| match event.id.as_ref() {
                    "show" => show_main_window(app),
                    "open_web" => {
                        if let Some(st) = app.try_state::<DesktopAppState>() {
                            if let Ok(u) = st.tray_web_url.lock() {
                                if let Some(url) = u.as_ref() {
                                    let _ = app.opener().open_url(url, None::<&str>);
                                }
                            }
                        }
                    }
                    "reload" => {
                        if let Some(w) = app.get_webview_window("main") {
                            let _ = w.eval("window.location.reload()");
                        }
                    }
                    "quit" => {
                        if let Some(st) = app.try_state::<DesktopAppState>() {
                            st.quitting.store(true, Ordering::SeqCst);
                            st.forwards.stop_all();
                            st.standalone.stop();
                        }
                        app.exit(0);
                    }
                    _ => {}
                });
            if let Some(icon) = app.default_window_icon() {
                tray_builder = tray_builder.icon(icon.clone());
            }
            let _ = tray_builder.build(app)?;

            let native: Arc<dyn NativeHooks> = Arc::new(TauriNativeHooks {
                app: app.handle().clone(),
            });

            // Auto-start standalone local Hub if the user previously chose Mode 1.
            if hubs.mode() == DesktopMode::Standalone {
                let cfg = hubs.standalone_config();
                let st_clone = standalone.clone();
                let hubs_clone = hubs.clone();
                let native_clone = native.clone();
                tauri::async_runtime::spawn(async move {
                    if let Ok(actual_port) = st_clone.start(cfg.port, cfg.listen_all).await {
                        let _ = hubs_clone.update_standalone_settings(actual_port, cfg.listen_all);
                        native_clone
                            .sync_tray_web_url(Some(format!("http://localhost:{actual_port}")));
                    }
                });
            }

            let runtime = DesktopRuntime {
                hubs,
                device_key,
                standalone,
                forwards,
                hostname: host.clone(),
                device_title: device_title.clone(),
                secret: secret.clone(),
                native: Some(native),
            };
            let port = tauri::async_runtime::block_on(proxy::start(runtime))?;

            let info_json = serde_json::json!({
                "platform": current_platform(),
                "version": env!("CARGO_PKG_VERSION"),
                "hostname": host,
                "deviceTitle": device_title,
                "secret": secret,
            });
            let init_script = format!("window.__MOLCHUAN_DESKTOP_INFO__ = {info_json};");

            let url: url::Url = format!("http://127.0.0.1:{port}/")
                .parse()
                .map_err(|e| format!("invalid local url: {e}"))?;

            #[cfg_attr(not(target_os = "macos"), allow(unused_mut))]
            let mut win_builder =
                WebviewWindowBuilder::new(app, "main", WebviewUrl::External(url))
                    .title("Trizano")
                    .inner_size(1340.0, 860.0)
                    .min_inner_size(900.0, 620.0)
                    .center()
                    .initialization_script(&init_script);

            #[cfg(target_os = "macos")]
            {
                win_builder = win_builder
                    .title_bar_style(tauri::TitleBarStyle::Overlay)
                    .hidden_title(true);
            }

            let main_window = win_builder.build()?;

            // Hide to tray on window close so the agent console stays resident.
            let app_handle = app.handle().clone();
            main_window.on_window_event(move |event| {
                if let WindowEvent::CloseRequested { api, .. } = event {
                    let quitting = app_handle
                        .try_state::<DesktopAppState>()
                        .is_some_and(|st| st.quitting.load(Ordering::SeqCst));
                    if !quitting {
                        api.prevent_close();
                        if let Some(w) = app_handle.get_webview_window("main") {
                            let _ = w.hide();
                        }
                    }
                }
            });

            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("failed to build 1molchuan desktop");

    app.run(|app_handle, event| match event {
        RunEvent::ExitRequested { .. } => {
            if let Some(st) = app_handle.try_state::<DesktopAppState>() {
                st.quitting.store(true, Ordering::SeqCst);
                st.forwards.stop_all();
                st.standalone.stop();
            }
        }
        #[cfg(target_os = "macos")]
        RunEvent::Reopen { .. } => {
            show_main_window(app_handle);
        }
        _ => {}
    });
}
