mod crypto;
mod proxy;
mod store;

use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};

use base64::engine::general_purpose::STANDARD;
use base64::Engine;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{AppHandle, Manager, RunEvent, State, WebviewUrl, WebviewWindowBuilder, WindowEvent};
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_opener::OpenerExt;

use crate::crypto::DeviceKey;
use crate::store::{DesktopStateSnapshot, HubStore};

struct DesktopAppState {
    hubs: Arc<HubStore>,
    device_key: Arc<DeviceKey>,
    hostname: String,
    quitting: AtomicBool,
    tray_status: Mutex<Option<MenuItem<tauri::Wry>>>,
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

fn show_main_window(app: &AppHandle) {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
    }
}

#[tauri::command]
fn desktop_get_state(state: State<'_, DesktopAppState>) -> DesktopStateSnapshot {
    state.hubs.snapshot(
        state.device_key.public_key_spki_b64(),
        state.hostname.clone(),
    )
}

#[tauri::command]
fn desktop_save_hub(
    state: State<'_, DesktopAppState>,
    id: Option<String>,
    title: String,
    url: String,
) -> Result<DesktopStateSnapshot, String> {
    state.hubs.save_hub(id, title, url)?;
    Ok(state.hubs.snapshot(
        state.device_key.public_key_spki_b64(),
        state.hostname.clone(),
    ))
}

#[tauri::command]
fn desktop_select_hub(
    state: State<'_, DesktopAppState>,
    id: String,
) -> Result<DesktopStateSnapshot, String> {
    state.hubs.select_hub(&id)?;
    Ok(state.hubs.snapshot(
        state.device_key.public_key_spki_b64(),
        state.hostname.clone(),
    ))
}

#[tauri::command]
fn desktop_remove_hub(
    state: State<'_, DesktopAppState>,
    id: String,
) -> Result<DesktopStateSnapshot, String> {
    state.hubs.remove_hub(&id)?;
    Ok(state.hubs.snapshot(
        state.device_key.public_key_spki_b64(),
        state.hostname.clone(),
    ))
}

#[tauri::command]
fn desktop_set_hub_auth(
    state: State<'_, DesktopAppState>,
    hub_id: String,
    token: String,
    device_name: Option<String>,
) -> Result<DesktopStateSnapshot, String> {
    state.hubs.set_hub_auth(&hub_id, token, device_name)?;
    Ok(state.hubs.snapshot(
        state.device_key.public_key_spki_b64(),
        state.hostname.clone(),
    ))
}

#[tauri::command]
fn desktop_clear_hub_token(
    state: State<'_, DesktopAppState>,
    hub_id: Option<String>,
) -> Result<DesktopStateSnapshot, String> {
    state.hubs.clear_hub_token(hub_id.as_deref())?;
    Ok(state.hubs.snapshot(
        state.device_key.public_key_spki_b64(),
        state.hostname.clone(),
    ))
}

#[tauri::command]
fn desktop_device_key_public(state: State<'_, DesktopAppState>) -> String {
    state.device_key.public_key_spki_b64()
}

#[tauri::command]
fn desktop_device_key_sign(
    state: State<'_, DesktopAppState>,
    message_b64: String,
) -> Result<String, String> {
    let bytes = STANDARD
        .decode(message_b64.as_bytes())
        .map_err(|e| format!("invalid base64 message: {e}"))?;
    let sig = state.device_key.sign_asn1_der(&bytes);
    Ok(STANDARD.encode(sig))
}

#[tauri::command]
fn desktop_open_external(app: AppHandle, url: String) -> Result<(), String> {
    app.opener()
        .open_url(&url, None::<&str>)
        .map_err(|e| format!("无法打开外部链接：{e}"))
}

#[tauri::command]
fn desktop_set_badge(
    app: AppHandle,
    state: State<'_, DesktopAppState>,
    waiting: u32,
    running: u32,
) {
    #[cfg(any(target_os = "macos", target_os = "linux"))]
    if let Some(window) = app.get_webview_window("main") {
        let count = if waiting > 0 { Some(waiting as i64) } else { None };
        let _ = window.set_badge_count(count);
    }

    let label = match (waiting, running) {
        (0, 0) => "状态：空闲".to_string(),
        (w, 0) => format!("待确认：{w}"),
        (0, r) => format!("运行中：{r}"),
        (w, r) => format!("待确认：{w} · 运行中：{r}"),
    };
    if let Ok(guard) = state.tray_status.lock() {
        if let Some(item) = guard.as_ref() {
            let _ = item.set_text(&label);
        }
    }
    if let Some(tray) = app.tray_by_id("main-tray") {
        let tooltip = if waiting > 0 {
            format!("1molchuan code（{waiting} 个待确认）")
        } else if running > 0 {
            format!("1molchuan code（{running} 个运行中）")
        } else {
            "1molchuan code".to_string()
        };
        let _ = tray.set_tooltip(Some(tooltip));
    }
}

#[tauri::command]
fn desktop_notify(app: AppHandle, title: String, body: String, _tag: Option<String>) {
    let _ = app.notification().builder().title(&title).body(&body).show();
}

#[tauri::command]
fn desktop_focus_window(app: AppHandle) {
    show_main_window(&app);
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let app = tauri::Builder::default()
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
            let host = hostname::get()
                .ok()
                .and_then(|h| h.into_string().ok())
                .unwrap_or_else(|| "Desktop".to_string());

            let port = tauri::async_runtime::block_on(proxy::start(hubs.clone()))?;

            // Build system tray menu for resident background operation.
            let show_item = MenuItem::with_id(app, "show", "打开 1molchuan code", true, None::<&str>)?;
            let status_item = MenuItem::with_id(app, "status", "状态：空闲", false, None::<&str>)?;
            let sep1 = PredefinedMenuItem::separator(app)?;
            let reload_item = MenuItem::with_id(app, "reload", "重新加载界面", true, None::<&str>)?;
            let sep2 = PredefinedMenuItem::separator(app)?;
            let quit_item = MenuItem::with_id(app, "quit", "退出 1molchuan code", true, None::<&str>)?;
            let tray_menu = Menu::with_items(
                app,
                &[&show_item, &status_item, &sep1, &reload_item, &sep2, &quit_item],
            )?;

            app.manage(DesktopAppState {
                hubs,
                device_key,
                hostname: host.clone(),
                quitting: AtomicBool::new(false),
                tray_status: Mutex::new(Some(status_item)),
            });

            let mut tray_builder = TrayIconBuilder::with_id("main-tray")
                .menu(&tray_menu)
                .tooltip("1molchuan code")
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
                    "reload" => {
                        if let Some(w) = app.get_webview_window("main") {
                            let _ = w.eval("window.location.reload()");
                        }
                    }
                    "quit" => {
                        if let Some(st) = app.try_state::<DesktopAppState>() {
                            st.quitting.store(true, Ordering::SeqCst);
                        }
                        app.exit(0);
                    }
                    _ => {}
                });
            if let Some(icon) = app.default_window_icon() {
                tray_builder = tray_builder.icon(icon.clone());
            }
            let _ = tray_builder.build(app)?;

            let info_json = serde_json::json!({
                "platform": current_platform(),
                "version": env!("CARGO_PKG_VERSION"),
                "hostname": host,
            });
            let init_script = format!("window.__MOLCHUAN_DESKTOP_INFO__ = {info_json};");

            let url: url::Url = format!("http://127.0.0.1:{port}/")
                .parse()
                .map_err(|e| format!("invalid local url: {e}"))?;

            let mut win_builder = WebviewWindowBuilder::new(app, "main", WebviewUrl::External(url))
                .title("1molchuan code")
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
        .invoke_handler(tauri::generate_handler![
            desktop_get_state,
            desktop_save_hub,
            desktop_select_hub,
            desktop_remove_hub,
            desktop_set_hub_auth,
            desktop_clear_hub_token,
            desktop_device_key_public,
            desktop_device_key_sign,
            desktop_open_external,
            desktop_set_badge,
            desktop_notify,
            desktop_focus_window,
        ])
        .build(tauri::generate_context!())
        .expect("failed to build 1molchuan desktop");

    app.run(|app_handle, event| match event {
        RunEvent::ExitRequested { .. } => {
            if let Some(st) = app_handle.try_state::<DesktopAppState>() {
                st.quitting.store(true, Ordering::SeqCst);
            }
        }
        #[cfg(target_os = "macos")]
        RunEvent::Reopen { .. } => {
            show_main_window(app_handle);
        }
        _ => {}
    });
}
