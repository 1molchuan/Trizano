use std::collections::HashSet;
use std::future::Future;
use std::net::SocketAddr;
use std::pin::Pin;
use std::sync::{Arc, Mutex};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use axum::body::{Body, Bytes};
use axum::extract::ws::{Message as AxumWsMsg, WebSocket, WebSocketUpgrade};
use axum::extract::{FromRequestParts, Request, State};
use axum::http::header::{
    AUTHORIZATION, CACHE_CONTROL, CONNECTION, CONTENT_LENGTH, CONTENT_TYPE, COOKIE, HOST, ORIGIN,
    SET_COOKIE, TRANSFER_ENCODING, UPGRADE,
};
use axum::http::request::Parts;
use axum::http::{HeaderMap, HeaderName, HeaderValue, StatusCode};
use axum::middleware::{self, Next};
use axum::response::{IntoResponse, Response};
use axum::routing::{any, get, post};
use axum::{Json, Router};
use base64::engine::general_purpose::{STANDARD, URL_SAFE_NO_PAD};
use base64::Engine;
use futures_util::{SinkExt, Stream, StreamExt};
use rand::rngs::OsRng;
use rand::RngCore;
use rust_embed::RustEmbed;
use serde::de::{DeserializeOwned, IgnoredAny};
use serde::{Deserialize, Serialize};
use tokio::net::TcpListener;
use tokio_tungstenite::tungstenite::client::IntoClientRequest;
use tokio_tungstenite::tungstenite::{Error as TungError, Message as TungWsMsg};
use url::Url;

use crate::crypto::{verify_asn1_der, DeviceKey};
use crate::forward::{ForwardManager, TunnelDialer, WsStream};
use crate::standalone::StandaloneManager;
use crate::store::{DesktopMode, DesktopStateSnapshot, Entry, EntryRef, HubStore, Route};

const DESKTOP_SECRET_HEADER: &str = "x-molchuan-desktop-secret";

/// The response header an entry hands a renewed ticket in
/// (decentralization-spec S10.4). The proxy keeps it; the page never sees it.
const TICKET_HEADER: &str = "x-molchuan-token";

/// How far an entry's Hello timestamp may be from this clock.
const HELLO_MAX_SKEW_MS: i64 = 5 * 60 * 1000;

/// How long to wait on the current entry's Hello before starting the next one
/// (decentralization-spec S11.3).
const HAPPY_EYEBALLS_DELAY: Duration = Duration::from_millis(250);

const WATCH_PATH: &str = "/molchuan.hub.v1.EventService/Watch";

/// How long an entry may take to answer a Watch before the proxy counts it
/// unreachable and tries the next one.
const WATCH_ANSWER_TIMEOUT: Duration = Duration::from_secs(5);

/// Where the window loads the Web UI from. The WebView keeps what the UI
/// stores, like this device's settings and layout, by origin, so the port
/// stays the same from one launch to the next.
const PREFERRED_PORT: u16 = 47801;

/// Production Web UI bundle embedded directly into the desktop binary.
#[derive(RustEmbed)]
#[folder = "../../server/hub/webui/dist"]
struct WebAssets;

/// Platform native callbacks wired by Tauri (optional so unit tests run headless).
pub trait NativeHooks: Send + Sync {
    fn open_external(&self, url: &str) -> Result<(), String>;
    fn set_badge(&self, waiting: u32, running: u32);
    fn notify(&self, title: &str, body: &str) -> Result<(), String>;
    fn notification_permission(&self) -> Result<String, String>;
    fn request_notification_permission(&self) -> Result<String, String>;
    fn focus_window(&self);
    fn start_dragging(&self);
    fn sync_tray_web_url(&self, web_url: Option<String>);
}

#[derive(Clone)]
pub struct DesktopRuntime {
    pub hubs: Arc<HubStore>,
    pub device_key: Arc<DeviceKey>,
    pub standalone: Arc<StandaloneManager>,
    pub forwards: Arc<ForwardManager>,
    pub hostname: String,
    pub device_title: String,
    pub secret: String,
    pub native: Option<Arc<dyn NativeHooks>>,
}

impl DesktopRuntime {
    pub fn snapshot(&self) -> DesktopStateSnapshot {
        let cfg = self.hubs.standalone_config();
        let st = self.standalone.status(&cfg);
        if let Some(ref hooks) = self.native {
            hooks.sync_tray_web_url(if st.running {
                Some(st.web_url.clone())
            } else {
                None
            });
        }
        self.hubs.snapshot(
            st,
            self.device_key.public_key_spki_b64(),
            self.hostname.clone(),
            self.device_title.clone(),
        )
    }
}

#[derive(Clone)]
struct ProxyState {
    rt: DesktopRuntime,
    http: reqwest::Client,
    /// The origin the window loads from, like "http://127.0.0.1:47801".
    origin: String,
    /// Entries whose Hello this process checked, by origin and key: the
    /// ticket goes to no other.
    verified: Arc<Mutex<HashSet<(String, String)>>>,
    /// Hubs whose current entry this process reached on its last send. Missing
    /// on the first send of the process or after the current entry was
    /// unreachable, which makes `via_group` race Hello before sending.
    reached: Arc<Mutex<HashSet<String>>>,
}

/// Starts the localhost-only desktop control API + Hub reverse proxy + static
/// Web UI server on a loopback port and returns the bound port: PREFERRED_PORT
/// unless something else holds it.
pub async fn start(rt: DesktopRuntime) -> Result<u16, String> {
    let http = reqwest::Client::builder()
        .connect_timeout(Duration::from_secs(15))
        .redirect(reqwest::redirect::Policy::none())
        .build()
        .map_err(|e| format!("failed to build http client: {e}"))?;

    let listener = match TcpListener::bind(SocketAddr::from(([127, 0, 0, 1], PREFERRED_PORT))).await
    {
        Ok(listener) => listener,
        Err(_) => TcpListener::bind(SocketAddr::from(([127, 0, 0, 1], 0)))
            .await
            .map_err(|e| format!("failed to bind local proxy: {e}"))?,
    };
    let port = listener
        .local_addr()
        .map_err(|e| format!("failed to inspect local proxy addr: {e}"))?
        .port();

    let state = ProxyState {
        rt,
        http,
        origin: format!("http://127.0.0.1:{port}"),
        verified: Arc::default(),
        reached: Arc::default(),
    };
    let app = Router::new()
        .route("/_desktop/state", get(api_get_state))
        .route("/_desktop/mode", post(api_set_mode))
        .route("/_desktop/standalone/start", post(api_standalone_start))
        .route("/_desktop/standalone/stop", post(api_standalone_stop))
        .route("/_desktop/standalone/auto-approve", post(api_standalone_auto_approve))
        .route("/_desktop/hubs/save", post(api_save_hub))
        .route("/_desktop/hubs/select", post(api_select_hub))
        .route("/_desktop/hubs/remove", post(api_remove_hub))
        .route("/_desktop/hubs/auth", post(api_set_hub_auth))
        .route("/_desktop/hubs/pin", post(api_pin_hub))
        .route("/_desktop/hubs/clear-token", post(api_clear_hub_token))
        .route("/_desktop/device-key/public", get(api_device_key_public))
        .route("/_desktop/device-key/sign", post(api_device_key_sign))
        .route("/_desktop/open-external", post(api_open_external))
        .route("/_desktop/badge", post(api_set_badge))
        .route("/_desktop/notify", post(api_notify))
        .route("/_desktop/notify/permission", get(api_notify_permission))
        .route(
            "/_desktop/notify/request-permission",
            post(api_notify_request_permission),
        )
        .route("/_desktop/focus", post(api_focus))
        .route("/_desktop/drag", post(api_drag))
        .route("/_desktop/forwards", get(api_list_forwards))
        .route("/_desktop/forwards/start", post(api_start_forward))
        .route("/_desktop/forwards/stop", post(api_stop_forward))
        .fallback(any(dispatch))
        .layer(middleware::from_fn_with_state(
            state.clone(),
            require_window,
        ))
        .with_state(state);

    tokio::spawn(async move {
        let _ = axum::serve(listener, app).await;
    });

    Ok(port)
}

fn check_secret(state: &ProxyState, headers: &axum::http::HeaderMap) -> Result<(), Response> {
    let provided = headers
        .get(DESKTOP_SECRET_HEADER)
        .and_then(|v| v.to_str().ok())
        .unwrap_or("");
    if provided != state.rt.secret {
        return Err((StatusCode::FORBIDDEN, "forbidden desktop control call").into_response());
    }
    Ok(())
}

fn json_err(status: StatusCode, msg: String) -> Response {
    (status, Json(serde_json::json!({ "error": msg }))).into_response()
}

async fn api_get_state(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    Json(state.rt.snapshot()).into_response()
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct SetModeReq {
    mode: DesktopMode,
}

async fn api_set_mode(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<SetModeReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if let Err(e) = state.rt.hubs.set_mode(body.mode) {
        return json_err(StatusCode::BAD_REQUEST, e);
    }
    Json(state.rt.snapshot()).into_response()
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct StandaloneStartReq {
    port: Option<u16>,
    listen_all: Option<bool>,
}

async fn api_standalone_start(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<StandaloneStartReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    let current = state.rt.hubs.standalone_config();
    let req_port = body.port.unwrap_or(current.port);
    let req_listen_all = body.listen_all.unwrap_or(current.listen_all);
    match state.rt.standalone.start(req_port, req_listen_all).await {
        Ok(actual_port) => {
            if let Err(e) = state
                .rt
                .hubs
                .update_standalone_settings(actual_port, req_listen_all)
            {
                return json_err(StatusCode::INTERNAL_SERVER_ERROR, e);
            }
            Json(state.rt.snapshot()).into_response()
        }
        Err(e) => json_err(StatusCode::INTERNAL_SERVER_ERROR, e),
    }
}

async fn api_standalone_stop(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    state.rt.standalone.stop();
    let standalone = state.rt.standalone.clone();
    match tokio::task::spawn_blocking(move || standalone.stop_node()).await {
        Ok(Ok(())) => Json(state.rt.snapshot()).into_response(),
        Ok(Err(e)) => json_err(StatusCode::INTERNAL_SERVER_ERROR, e),
        Err(e) => json_err(StatusCode::INTERNAL_SERVER_ERROR, e.to_string()),
    }
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct AutoApproveReq {
    code: String,
}

async fn api_standalone_auto_approve(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<AutoApproveReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    let standalone = state.rt.standalone.clone();
    let code = body.code;
    match tokio::task::spawn_blocking(move || standalone.auto_approve(&code)).await {
        Ok(Ok(())) => Json(serde_json::json!({ "ok": true })).into_response(),
        Ok(Err(e)) => json_err(StatusCode::INTERNAL_SERVER_ERROR, e),
        Err(e) => json_err(StatusCode::INTERNAL_SERVER_ERROR, e.to_string()),
    }
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct SaveHubReq {
    id: Option<String>,
    title: String,
    url: String,
}

async fn api_save_hub(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<SaveHubReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if let Err(e) = state.rt.hubs.save_hub(body.id, body.title, body.url) {
        return json_err(StatusCode::BAD_REQUEST, e);
    }
    Json(state.rt.snapshot()).into_response()
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct SelectHubReq {
    id: String,
}

async fn api_select_hub(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<SelectHubReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if let Err(e) = state.rt.hubs.select_hub(&body.id) {
        return json_err(StatusCode::BAD_REQUEST, e);
    }
    Json(state.rt.snapshot()).into_response()
}

async fn api_remove_hub(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<SelectHubReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if let Err(e) = state.rt.hubs.remove_hub(&body.id) {
        return json_err(StatusCode::BAD_REQUEST, e);
    }
    Json(state.rt.snapshot()).into_response()
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct SetHubAuthReq {
    hub_id: String,
    token: String,
    device_name: Option<String>,
}

async fn api_set_hub_auth(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<SetHubAuthReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if let Err(e) = state
        .rt
        .hubs
        .set_hub_auth(&body.hub_id, body.token, body.device_name)
    {
        return json_err(StatusCode::BAD_REQUEST, e);
    }
    if body.hub_id != "standalone" {
        tokio::spawn(refresh_entries(state.clone(), body.hub_id));
    }
    Json(state.rt.snapshot()).into_response()
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct PinHubReq {
    hub_id: String,
}

/// Pins the key of the entry a pairing goes to: the hub's current entry
/// signs a fresh nonce, and the key it signed with is the one its Hello has
/// to show before the ticket goes there.
async fn api_pin_hub(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<PinHubReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    let Some(route) = state.rt.hubs.hub_route(&body.hub_id) else {
        return json_err(StatusCode::BAD_REQUEST, "指定的 Hub 不存在".to_string());
    };
    let origin = &route.entries[route.current].origin;
    let key = match hello(&state.http, origin, None).await {
        Ok(key) => key,
        Err(e) => return json_err(StatusCode::BAD_GATEWAY, e),
    };
    if let Err(e) = state.rt.hubs.pin_key(&body.hub_id, origin, key) {
        return json_err(StatusCode::BAD_REQUEST, e);
    }
    Json(state.rt.snapshot()).into_response()
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct ClearTokenReq {
    hub_id: Option<String>,
}

async fn api_clear_hub_token(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<ClearTokenReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if let Err(e) = state.rt.hubs.clear_hub_token(body.hub_id.as_deref()) {
        return json_err(StatusCode::BAD_REQUEST, e);
    }
    Json(state.rt.snapshot()).into_response()
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct PublicKeyRes {
    public_key_b64: String,
}

async fn api_device_key_public(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    Json(PublicKeyRes {
        public_key_b64: state.rt.device_key.public_key_spki_b64(),
    })
    .into_response()
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct SignReq {
    message_b64: String,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct SignRes {
    signature_b64: String,
}

async fn api_device_key_sign(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<SignReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    let bytes = match STANDARD.decode(body.message_b64.as_bytes()) {
        Ok(b) => b,
        Err(e) => return json_err(StatusCode::BAD_REQUEST, format!("invalid base64: {e}")),
    };
    let sig = state.rt.device_key.sign_asn1_der(&bytes);
    Json(SignRes {
        signature_b64: STANDARD.encode(sig),
    })
    .into_response()
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct OpenExternalReq {
    url: String,
}

async fn api_open_external(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<OpenExternalReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if let Some(ref hooks) = state.rt.native {
        if let Err(e) = hooks.open_external(&body.url) {
            return json_err(StatusCode::INTERNAL_SERVER_ERROR, e);
        }
    }
    Json(serde_json::json!({ "ok": true })).into_response()
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct BadgeReq {
    waiting: u32,
    running: u32,
}

async fn api_set_badge(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<BadgeReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if let Some(ref hooks) = state.rt.native {
        hooks.set_badge(body.waiting, body.running);
    }
    Json(serde_json::json!({ "ok": true })).into_response()
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct NotifyReq {
    title: String,
    body: String,
}

async fn api_notify(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<NotifyReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if let Some(ref hooks) = state.rt.native {
        if let Err(e) = hooks.notify(&body.title, &body.body) {
            return json_err(StatusCode::INTERNAL_SERVER_ERROR, e);
        }
    }
    Json(serde_json::json!({ "ok": true })).into_response()
}

async fn api_notify_permission(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    let permission = match state.rt.native {
        Some(ref hooks) => match hooks.notification_permission() {
            Ok(p) => p,
            Err(e) => return json_err(StatusCode::INTERNAL_SERVER_ERROR, e),
        },
        None => "granted".to_string(),
    };
    Json(serde_json::json!({ "permission": permission })).into_response()
}

async fn api_notify_request_permission(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    let permission = match state.rt.native {
        Some(ref hooks) => match hooks.request_notification_permission() {
            Ok(p) => p,
            Err(e) => return json_err(StatusCode::INTERNAL_SERVER_ERROR, e),
        },
        None => "granted".to_string(),
    };
    Json(serde_json::json!({ "permission": permission })).into_response()
}

async fn api_focus(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if let Some(ref hooks) = state.rt.native {
        hooks.focus_window();
    }
    Json(serde_json::json!({ "ok": true })).into_response()
}

async fn api_drag(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if let Some(ref hooks) = state.rt.native {
        hooks.start_dragging();
    }
    Json(serde_json::json!({ "ok": true })).into_response()
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct StartForwardReq {
    node: String,
    port: u16,
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct StopForwardReq {
    port: u16,
}

struct ProxyTunnelDialer {
    state: ProxyState,
}

impl TunnelDialer for ProxyTunnelDialer {
    fn dial(&self, node: String) -> Pin<Box<dyn Future<Output = Result<WsStream, String>> + Send>> {
        let state = self.state.clone();
        Box::pin(async move {
            let route = state
                .rt
                .hubs
                .active_route()
                .ok_or_else(|| "请先选择启动模式或配置 Hub 地址".to_string())?;
            let path = format!("/nodes/{node}/molchuan.node.v1.PreviewService/Dial");
            dial_upstream_ws(&state, &route, &path).await
        })
    }
}

async fn api_list_forwards(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    Json(serde_json::json!({ "forwards": state.rt.forwards.list() })).into_response()
}

async fn api_start_forward(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<StartForwardReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    if state.rt.hubs.active_route().is_none() {
        return json_err(
            StatusCode::SERVICE_UNAVAILABLE,
            "请先选择启动模式或配置 Hub 地址".to_string(),
        );
    }
    let dialer: Arc<dyn TunnelDialer> = Arc::new(ProxyTunnelDialer {
        state: state.clone(),
    });
    match state.rt.forwards.start(body.node, body.port, dialer).await {
        Ok(entry) => Json(entry).into_response(),
        Err(e) => json_err(StatusCode::CONFLICT, e),
    }
}

async fn api_stop_forward(
    State(state): State<ProxyState>,
    headers: axum::http::HeaderMap,
    Json(body): Json<StopForwardReq>,
) -> Response {
    if let Err(r) = check_secret(&state, &headers) {
        return r;
    }
    state.rt.forwards.stop(body.port);
    Json(serde_json::json!({ "ok": true })).into_response()
}

/// Lets only the window's own page through. The proxy adds the hub token to
/// what it forwards, so it refuses a request addressed to another host name,
/// as a page of another site that resolves its name to 127.0.0.1 would send
/// (DNS rebinding), and one the browser says another origin sent.
async fn require_window(State(state): State<ProxyState>, req: Request, next: Next) -> Response {
    if !from_window(&req, &state.origin) {
        return (StatusCode::FORBIDDEN, "not the desktop window").into_response();
    }
    next.run(req).await
}

fn from_window(req: &Request, origin: &str) -> bool {
    let header = |name| req.headers().get(name).and_then(|v| v.to_str().ok());
    header(HOST) == origin.strip_prefix("http://")
        && header(ORIGIN).is_none_or(|sender| sender == origin)
}

fn is_hub_api_path(path: &str) -> bool {
    path.starts_with("/molchuan.") || path.starts_with("/nodes/")
}

async fn dispatch(State(state): State<ProxyState>, req: Request) -> Response {
    let path = req.uri().path().to_string();
    if is_hub_api_path(&path) {
        let is_ws = req
            .headers()
            .get(UPGRADE)
            .and_then(|v| v.to_str().ok())
            .is_some_and(|v| v.eq_ignore_ascii_case("websocket"));
        if is_ws {
            let (mut parts, _body) = req.into_parts();
            if let Ok(ws) = WebSocketUpgrade::from_request_parts(&mut parts, &state).await {
                return proxy_websocket(state, ws, parts).await;
            }
            return (StatusCode::BAD_REQUEST, "invalid websocket upgrade").into_response();
        }
        return proxy_http(state, req).await;
    }
    serve_asset(&path)
}

fn serve_asset(path: &str) -> Response {
    let trimmed = path.trim_start_matches('/');
    let key = if trimmed.is_empty() {
        "index.html"
    } else {
        trimmed
    };

    if let Some(asset) = WebAssets::get(key) {
        let mime = mime_guess::from_path(key).first_or_octet_stream();
        let cache = if key.starts_with("assets/") || key.starts_with("fonts/") {
            "public, max-age=31536000, immutable"
        } else {
            "no-cache"
        };
        return (
            StatusCode::OK,
            [
                (
                    CONTENT_TYPE,
                    HeaderValue::from_str(mime.as_ref())
                        .unwrap_or_else(|_| HeaderValue::from_static("application/octet-stream")),
                ),
                (CACHE_CONTROL, HeaderValue::from_static(cache)),
            ],
            asset.data.into_owned(),
        )
            .into_response();
    }

    if let Some(index) = WebAssets::get("index.html") {
        return (
            StatusCode::OK,
            [
                (
                    CONTENT_TYPE,
                    HeaderValue::from_static("text/html; charset=utf-8"),
                ),
                (CACHE_CONTROL, HeaderValue::from_static("no-cache")),
            ],
            index.data.into_owned(),
        )
            .into_response();
    }

    (StatusCode::NOT_FOUND, "Web UI bundle not found").into_response()
}

async fn proxy_http(state: ProxyState, req: Request) -> Response {
    let Some(route) = state.rt.hubs.active_route() else {
        return (StatusCode::SERVICE_UNAVAILABLE, "请先选择启动模式或配置 Hub 地址").into_response();
    };

    let (parts, body) = req.into_parts();
    let path_and_query = parts
        .uri
        .path_and_query()
        .map(|pq| pq.as_str())
        .unwrap_or("/");

    let method = match reqwest::Method::from_bytes(parts.method.as_str().as_bytes()) {
        Ok(m) => m,
        Err(_) => return (StatusCode::METHOD_NOT_ALLOWED, "Unsupported method").into_response(),
    };

    let mut headers = HeaderMap::new();
    for (name, value) in &parts.headers {
        if is_hop_by_hop(name)
            || name == HOST
            || name == COOKIE
            || name == AUTHORIZATION
            || name == ORIGIN
        {
            continue;
        }
        headers.append(name, value.clone());
    }

    // Failing over sends the request again, so it is read whole first; the
    // page's fetch sends its bodies whole anyway.
    let body = match axum::body::to_bytes(body, usize::MAX).await {
        Ok(b) => b,
        Err(e) => return (StatusCode::BAD_REQUEST, format!("读取请求失败：{e}")).into_response(),
    };

    let sent = send_upstream(
        &state,
        &route,
        method,
        path_and_query,
        &headers,
        parts.headers.contains_key(ORIGIN),
        body,
    )
    .await;
    let (upstream_resp, checked) = match sent {
        Ok(sent) => sent,
        Err(e) => return (StatusCode::BAD_GATEWAY, e).into_response(),
    };
    if checked {
        tokio::spawn(refresh_entries(state.clone(), route.hub_id.clone()));
    }

    let status = StatusCode::from_u16(upstream_resp.status().as_u16())
        .unwrap_or(StatusCode::BAD_GATEWAY);
    let mut response_builder = Response::builder().status(status);
    if let Some(headers) = response_builder.headers_mut() {
        for (name, value) in upstream_resp.headers() {
            if is_hop_by_hop(name)
                || name == SET_COOKIE
                || name == CONTENT_LENGTH
                || name == TICKET_HEADER
            {
                continue;
            }
            if let (Ok(hn), Ok(hv)) = (
                HeaderName::from_bytes(name.as_str().as_bytes()),
                HeaderValue::from_bytes(value.as_bytes()),
            ) {
                headers.append(hn, hv);
            }
        }
    }

    let stream = upstream_resp.bytes_stream();
    let body = if route.is_remote() && parts.uri.path() == WATCH_PATH {
        let hub_id = route.hub_id.clone();
        Body::from_stream(tap_roster_changes(stream, move || {
            tokio::spawn(refresh_entries(state.clone(), hub_id.clone()));
        }))
    } else {
        Body::from_stream(stream)
    };
    response_builder
        .body(body)
        .unwrap_or_else(|_| (StatusCode::INTERNAL_SERVER_ERROR, "proxy stream error").into_response())
}

/// What sending to one entry came to.
enum Attempt<T> {
    /// The entry answered, or the send failed in a way another entry would
    /// not mend.
    Done(T),
    /// No connection to the entry came about.
    Unreachable(String),
}

/// The order to try a group's entries in: the current one, then those
/// after it, wrapping around.
fn failover_order(current: usize, len: usize) -> impl Iterator<Item = usize> {
    (0..len).map(move |k| (current + k) % len)
}

/// Races Hello on the current entry and the next one (decentralization-spec
/// S11.3): the current entry starts at once, the next after 250ms or if the
/// current entry fails sooner. The first to pass wins and the other is dropped.
async fn race_hello<'a, T, F, Fut>(
    entries: &'a [T],
    current: usize,
    mut check: F,
) -> Result<(usize, String), String>
where
    F: FnMut(&'a T) -> Fut,
    Fut: Future<Output = Result<String, String>>,
{
    let next = (current + 1) % entries.len();
    let first = check(&entries[current]);
    tokio::pin!(first);

    let first_err = tokio::select! {
        biased;
        res = &mut first => match res {
            Ok(key) => return Ok((current, key)),
            Err(e) => Some(e),
        },
        _ = tokio::time::sleep(HAPPY_EYEBALLS_DELAY) => None,
    };
    if let Some(e1) = first_err {
        return match check(&entries[next]).await {
            Ok(key) => Ok((next, key)),
            Err(e2) => Err(format!("{e1}；{e2}")),
        };
    }

    let second = check(&entries[next]);
    tokio::pin!(second);
    tokio::select! {
        res = &mut first => match res {
            Ok(key) => Ok((current, key)),
            Err(e1) => match second.await {
                Ok(key) => Ok((next, key)),
                Err(e2) => Err(format!("{e1}；{e2}")),
            },
        },
        res = &mut second => match res {
            Ok(key) => Ok((next, key)),
            Err(e2) => match first.await {
                Ok(key) => Ok((current, key)),
                Err(e1) => Err(format!("{e1}；{e2}")),
            },
        },
    }
}

/// Whether a response is a reverse-proxy or tunnel error page (502/530 without
/// JSON), rather than a Connect error from the entry itself.
fn is_gateway_error(status: u16, headers: &HeaderMap) -> bool {
    if !matches!(status, 502 | 530) {
        return false;
    }
    let is_json = headers
        .get(CONTENT_TYPE)
        .and_then(|v| v.to_str().ok())
        .and_then(|v| v.split(';').next())
        .is_some_and(|mime| mime.trim().eq_ignore_ascii_case("application/json"));
    !is_json
}

/// Sends through the route's group: to its current entry, else to the next
/// one that can be reached, which becomes current (decentralization-spec
/// S11.2, S11.3). On the first send to a multi-entry group in this process, or
/// after the current entry was unreachable, races Hello on the current entry
/// and the next one before sending. Before the ticket of a remote hub first
/// goes to an entry in this process, the entry proves with Hello that it holds
/// the key pinned for it; one that does not is skipped. Returns the answer and
/// whether the entry's Hello was checked just now.
async fn via_group<T, Fut: Future<Output = Attempt<T>>>(
    state: &ProxyState,
    route: &Route,
    mut send: impl FnMut(String) -> Fut,
) -> Result<(T, bool), String> {
    let mut failures = Vec::new();
    let mut current = route.current;
    let mut raced: Option<(usize, bool)> = None;
    let mut skip = 0;

    if route.entries.len() > 1 && !state.is_reached(&route.hub_id) {
        match race_hello(&route.entries, current, |entry| async move {
            hello(&state.http, &entry.origin, entry.key.as_deref())
                .await
                .map_err(|e| format!("{}：{e}", entry.origin))
        })
        .await
        {
            Ok((winner, key)) => {
                let entry = &route.entries[winner];
                if winner != current {
                    state.rt.hubs.set_current(&route.hub_id, &entry.origin)?;
                    current = winner;
                }
                let fresh = state.record_verified(&route.hub_id, entry, key)?;
                raced = Some((winner, fresh));
            }
            Err(e) => {
                failures.push(e);
                skip = 2;
            }
        }
    }

    for i in failover_order(current, route.entries.len()).skip(skip) {
        let entry = &route.entries[i];
        let checked = if let Some((_, fresh)) = raced.filter(|(w, _)| *w == i) {
            fresh && route.token.is_some()
        } else if route.is_remote() && route.token.is_some() && !state.is_verified(entry) {
            let key = match hello(&state.http, &entry.origin, entry.key.as_deref()).await {
                Ok(key) => key,
                Err(e) => {
                    state.mark_unreachable(&route.hub_id);
                    failures.push(format!("{}：{e}", entry.origin));
                    continue;
                }
            };
            state.record_verified(&route.hub_id, entry, key)?;
            true
        } else {
            false
        };
        match send(entry.origin.clone()).await {
            Attempt::Done(answer) => {
                if i != current {
                    state.rt.hubs.set_current(&route.hub_id, &entry.origin)?;
                }
                state.mark_reached(&route.hub_id);
                return Ok((answer, checked));
            }
            Attempt::Unreachable(e) => {
                state.mark_unreachable(&route.hub_id);
                failures.push(format!("{}：{e}", entry.origin));
            }
        }
    }
    Err(format!("无法连接 Hub：{}", failures.join("；")))
}

impl ProxyState {
    fn is_verified(&self, entry: &Entry) -> bool {
        let verified = self.verified.lock().expect("verified entries lock");
        entry
            .key
            .as_ref()
            .is_some_and(|key| verified.contains(&(entry.origin.clone(), key.clone())))
    }

    fn record_verified(&self, hub_id: &str, entry: &Entry, key: String) -> Result<bool, String> {
        if entry.key.is_none() {
            self.rt.hubs.pin_key(hub_id, &entry.origin, key.clone())?;
        }
        Ok(self
            .verified
            .lock()
            .expect("verified entries lock")
            .insert((entry.origin.clone(), key)))
    }

    fn is_reached(&self, hub_id: &str) -> bool {
        self.reached
            .lock()
            .expect("reached hubs lock")
            .contains(hub_id)
    }

    fn mark_reached(&self, hub_id: &str) {
        self.reached
            .lock()
            .expect("reached hubs lock")
            .insert(hub_id.to_string());
    }

    fn mark_unreachable(&self, hub_id: &str) {
        self.reached
            .lock()
            .expect("reached hubs lock")
            .remove(hub_id);
    }
}

/// Sends a hub API request through the route's group with the ticket, and
/// keeps the ticket the entry renews. `page_origin` says the page sent an
/// Origin, which becomes the entry's own.
async fn send_upstream(
    state: &ProxyState,
    route: &Route,
    method: reqwest::Method,
    path_and_query: &str,
    headers: &HeaderMap,
    page_origin: bool,
    body: Bytes,
) -> Result<(reqwest::Response, bool), String> {
    let watch = path_and_query.starts_with(WATCH_PATH);
    let (answer, checked) = via_group(state, route, |base| {
        let mut builder = state
            .http
            .request(method.clone(), format!("{base}{path_and_query}"))
            .headers(headers.clone())
            .body(body.clone());
        if page_origin {
            if let Some(orig) = origin_of(&base) {
                builder = builder.header(ORIGIN, orig);
            }
        }
        if let Some(tok) = &route.token {
            builder = builder.bearer_auth(tok);
        }
        async move {
            let sent = if watch {
                // An entry answers a Watch at once with its hello; one that
                // takes connections but does not answer is hung.
                match tokio::time::timeout(WATCH_ANSWER_TIMEOUT, builder.send()).await {
                    Ok(sent) => sent,
                    Err(_) => return Attempt::Unreachable("入口没有应答事件流".to_string()),
                }
            } else {
                builder.send().await
            };
            match sent {
                Ok(resp) if is_gateway_error(resp.status().as_u16(), resp.headers()) => {
                    Attempt::Unreachable(resp.status().to_string())
                }
                Ok(resp) => Attempt::Done(Ok(resp)),
                Err(err) if err.is_connect() => Attempt::Unreachable(err.to_string()),
                Err(err) => Attempt::Done(Err(format!("无法连接 Hub ({base})：{err}"))),
            }
        }
    })
    .await?;
    let resp = answer?;
    keep_ticket(state, route, resp.headers())?;
    Ok((resp, checked))
}

/// Saves the ticket an entry renewed in its response headers.
fn keep_ticket(state: &ProxyState, route: &Route, headers: &HeaderMap) -> Result<(), String> {
    let Some(ticket) = headers.get(TICKET_HEADER) else {
        return Ok(());
    };
    let ticket = ticket.to_str().map_err(|e| format!("续期票据无效：{e}"))?;
    state
        .rt
        .hubs
        .set_hub_auth(&route.hub_id, ticket.to_string(), None)
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct HelloRes {
    public_key: String,
    timestamp: String,
    signature: String,
}

/// Has the entry at base sign a fresh nonce and checks the answer: signed
/// with `pinned` when a key is pinned, at most five minutes off this clock.
/// Returns the entry's key, base64 SPKI.
async fn hello(http: &reqwest::Client, base: &str, pinned: Option<&str>) -> Result<String, String> {
    let mut nonce = [0u8; 32];
    OsRng.fill_bytes(&mut nonce);
    let body = serde_json::json!({ "nonce": STANDARD.encode(nonce) });
    let resp = http
        .post(format!("{base}/molchuan.hub.v1.AuthService/Hello"))
        .header(CONTENT_TYPE, "application/json")
        .body(body.to_string())
        .send()
        .await
        .map_err(|e| e.to_string())?;
    let res: HelloRes = read_json(resp).await?;
    if pinned.is_some_and(|key| key != res.public_key) {
        return Err("这个地址上的入口不是配对时的那一台".to_string());
    }
    let timestamp: i64 = res
        .timestamp
        .parse()
        .map_err(|e| format!("Hello 的时间戳无效：{e}"))?;
    let now = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .expect("clock after 1970")
        .as_millis() as i64;
    if (now - timestamp).abs() > HELLO_MAX_SKEW_MS {
        return Err("入口的时钟与本机相差超过 5 分钟".to_string());
    }
    let key = STANDARD
        .decode(&res.public_key)
        .map_err(|e| format!("Hello 的公钥无效：{e}"))?;
    let signature = STANDARD
        .decode(&res.signature)
        .map_err(|e| format!("Hello 的签名无效：{e}"))?;
    let message = format!(
        "molchuan-hello-v1\n{}\n{}",
        URL_SAFE_NO_PAD.encode(nonce),
        res.timestamp
    );
    verify_asn1_der(&key, message.as_bytes(), &signature)
        .map_err(|e| format!("Hello 的签名不对：{e}"))?;
    Ok(res.public_key)
}

/// Reads the JSON answer of a Connect unary call.
async fn read_json<T: DeserializeOwned>(resp: reqwest::Response) -> Result<T, String> {
    let status = resp.status();
    let bytes = resp.bytes().await.map_err(|e| e.to_string())?;
    if !status.is_success() {
        return Err(format!("{status}：{}", String::from_utf8_lossy(&bytes)));
    }
    serde_json::from_slice(&bytes).map_err(|e| e.to_string())
}

#[derive(Deserialize)]
struct ListEntriesRes {
    // proto3 JSON leaves out an empty list.
    #[serde(default)]
    entries: Vec<EntryRes>,
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct EntryRes {
    name: String,
    #[serde(default)]
    title: String,
    origin: String,
    public_key: String,
}

/// Reloads the other entries of the hub's group from the roster. It runs on
/// its own, so the log is the only place a failure can go.
async fn refresh_entries(state: ProxyState, hub_id: String) {
    if let Err(e) = list_entries(&state, &hub_id).await {
        eprintln!("刷新 Hub {hub_id} 的入口列表失败：{e}");
    }
}

async fn list_entries(state: &ProxyState, hub_id: &str) -> Result<(), String> {
    let route = state
        .rt
        .hubs
        .hub_route(hub_id)
        .ok_or_else(|| "指定的 Hub 不存在".to_string())?;
    let mut headers = HeaderMap::new();
    headers.insert(CONTENT_TYPE, HeaderValue::from_static("application/json"));
    let (resp, _) = send_upstream(
        state,
        &route,
        reqwest::Method::POST,
        "/molchuan.hub.v1.DeviceService/ListEntries",
        &headers,
        false,
        Bytes::from_static(b"{}"),
    )
    .await?;
    let listed: ListEntriesRes = read_json(resp).await?;
    let entries = listed
        .entries
        .into_iter()
        .map(|e| EntryRef {
            id: e.name.trim_start_matches("entries/").to_string(),
            title: e.title,
            origin: e.origin,
            key: e.public_key,
        })
        .collect();
    state.rt.hubs.set_entries(hub_id, entries)
}

/// Passes a Watch stream on as it comes, calling on_roster for each
/// RosterChanged event in it. The page reads the stream as Connect JSON:
/// envelopes of a flags byte, a big-endian u32 length and a message.
fn tap_roster_changes<S, E>(
    stream: S,
    on_roster: impl Fn() + Send + 'static,
) -> impl Stream<Item = Result<Bytes, E>>
where
    S: Stream<Item = Result<Bytes, E>>,
{
    let mut pending = Vec::new();
    stream.inspect(move |chunk| {
        let Ok(bytes) = chunk else { return };
        pending.extend_from_slice(bytes);
        while pending.len() >= 5 {
            let len = u32::from_be_bytes([pending[1], pending[2], pending[3], pending[4]]) as usize;
            if pending.len() < 5 + len {
                break;
            }
            // Flag 0x02 marks the end-of-stream message, which carries no event.
            if pending[0] & 0x02 == 0 && is_roster_changed(&pending[5..5 + len]) {
                on_roster();
            }
            pending.drain(..5 + len);
        }
    })
}

fn is_roster_changed(message: &[u8]) -> bool {
    #[derive(Deserialize)]
    struct WatchRes {
        event: Event,
    }
    #[derive(Deserialize)]
    struct Event {
        roster: Option<IgnoredAny>,
    }
    serde_json::from_slice::<WatchRes>(message).is_ok_and(|res| res.event.roster.is_some())
}

async fn proxy_websocket(state: ProxyState, ws: WebSocketUpgrade, parts: Parts) -> Response {
    let Some(route) = state.rt.hubs.active_route() else {
        return (StatusCode::SERVICE_UNAVAILABLE, "请先选择启动模式或配置 Hub 地址").into_response();
    };

    let path_and_query = parts
        .uri
        .path_and_query()
        .map(|pq| pq.as_str())
        .unwrap_or("/")
        .to_string();

    ws.on_upgrade(move |client_socket| async move {
        let _ = bridge_ws(state, route, client_socket, path_and_query).await;
    })
}

async fn dial_upstream_ws(
    state: &ProxyState,
    route: &Route,
    path_and_query: &str,
) -> Result<WsStream, String> {
    let (dialed, checked) = via_group(state, route, |base| {
        let ws_base = if let Some(rest) = base.strip_prefix("https://") {
            format!("wss://{rest}")
        } else if let Some(rest) = base.strip_prefix("http://") {
            format!("ws://{rest}")
        } else {
            base.clone()
        };
        let request = format!("{ws_base}{path_and_query}").into_client_request();
        let token = route.token.clone();
        async move {
            let mut request = match request {
                Ok(request) => request,
                Err(e) => return Attempt::Done(Err(format!("invalid ws url: {e}"))),
            };
            if let Some(tok) = token {
                if let Ok(hv) = format!("Bearer {tok}").parse() {
                    request.headers_mut().insert("Authorization", hv);
                }
            }
            if let Some(orig) = origin_of(&base) {
                if let Ok(hv) = orig.parse() {
                    request.headers_mut().insert("Origin", hv);
                }
            }
            match tokio_tungstenite::connect_async(request).await {
                Ok(dialed) => Attempt::Done(Ok(dialed)),
                Err(TungError::Io(e)) => Attempt::Unreachable(e.to_string()),
                Err(TungError::Http(resp))
                    if is_gateway_error(resp.status().as_u16(), resp.headers()) =>
                {
                    Attempt::Unreachable(resp.status().to_string())
                }
                Err(e) => Attempt::Done(Err(format!("upstream ws dial failed: {e}"))),
            }
        }
    })
    .await?;
    let (upstream_ws, upstream_resp) = dialed?;
    keep_ticket(state, route, upstream_resp.headers())?;
    if checked {
        tokio::spawn(refresh_entries(state.clone(), route.hub_id.clone()));
    }
    Ok(upstream_ws)
}

async fn bridge_ws(
    state: ProxyState,
    route: Route,
    client_ws: WebSocket,
    path_and_query: String,
) -> Result<(), String> {
    let upstream_ws = dial_upstream_ws(&state, &route, &path_and_query).await?;

    let (mut client_tx, mut client_rx) = client_ws.split();
    let (mut upstream_tx, mut upstream_rx) = upstream_ws.split();

    let c2u = async {
        while let Some(Ok(msg)) = client_rx.next().await {
            let out = match msg {
                AxumWsMsg::Text(t) => TungWsMsg::Text(t.as_str().to_string().into()),
                AxumWsMsg::Binary(b) => TungWsMsg::Binary(b),
                AxumWsMsg::Ping(p) => TungWsMsg::Ping(p),
                AxumWsMsg::Pong(p) => TungWsMsg::Pong(p),
                AxumWsMsg::Close(_) => {
                    let _ = upstream_tx.send(TungWsMsg::Close(None)).await;
                    break;
                }
            };
            if upstream_tx.send(out).await.is_err() {
                break;
            }
        }
    };

    let u2c = async {
        while let Some(Ok(msg)) = upstream_rx.next().await {
            let out = match msg {
                TungWsMsg::Text(t) => AxumWsMsg::Text(t.as_str().to_string().into()),
                TungWsMsg::Binary(b) => AxumWsMsg::Binary(b),
                TungWsMsg::Ping(p) => AxumWsMsg::Ping(p),
                TungWsMsg::Pong(p) => AxumWsMsg::Pong(p),
                TungWsMsg::Close(_) => {
                    let _ = client_tx.send(AxumWsMsg::Close(None)).await;
                    break;
                }
                TungWsMsg::Frame(_) => continue,
            };
            if client_tx.send(out).await.is_err() {
                break;
            }
        }
    };

    tokio::select! {
        _ = c2u => {},
        _ = u2c => {},
    }
    Ok(())
}

fn origin_of(raw_url: &str) -> Option<String> {
    let parsed = Url::parse(raw_url).ok()?;
    let host = parsed.host_str()?;
    let scheme = parsed.scheme();
    let port_part = parsed.port().map(|p| format!(":{p}")).unwrap_or_default();
    Some(format!("{scheme}://{host}{port_part}"))
}

fn is_hop_by_hop(name: &HeaderName) -> bool {
    name == CONNECTION
        || name == TRANSFER_ENCODING
        || name == UPGRADE
        || name.as_str().eq_ignore_ascii_case("keep-alive")
        || name.as_str().eq_ignore_ascii_case("proxy-authenticate")
        || name.as_str().eq_ignore_ascii_case("proxy-authorization")
        || name.as_str().eq_ignore_ascii_case("te")
        || name.as_str().eq_ignore_ascii_case("proxy-connection")
}

#[cfg(test)]
mod tests {
    use super::*;

    /// An entry's answer to Hello, signed with its identity key.
    fn signed_hello(key: &DeviceKey, body: &[u8]) -> Json<serde_json::Value> {
        let req: serde_json::Value = serde_json::from_slice(body).unwrap();
        let nonce = STANDARD.decode(req["nonce"].as_str().unwrap()).unwrap();
        let ts = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .unwrap()
            .as_millis()
            .to_string();
        let msg = format!("molchuan-hello-v1\n{}\n{ts}", URL_SAFE_NO_PAD.encode(nonce));
        Json(serde_json::json!({
            "publicKey": key.public_key_spki_b64(),
            "timestamp": ts,
            "signature": STANDARD.encode(key.sign_asn1_der(msg.as_bytes())),
        }))
    }

    #[test]
    fn failover_tries_the_current_entry_then_the_next() {
        assert_eq!(failover_order(0, 3).collect::<Vec<_>>(), [0, 1, 2]);
        assert_eq!(failover_order(1, 3).collect::<Vec<_>>(), [1, 2, 0]);
        assert_eq!(failover_order(0, 1).collect::<Vec<_>>(), [0]);
    }

    #[tokio::test]
    async fn race_hello_picks_next_when_current_is_slow() {
        let start = std::time::Instant::now();
        let winner = race_hello(&["a", "b"], 0, |entry| async move {
            if *entry == "a" {
                tokio::time::sleep(Duration::from_secs(5)).await;
                Ok("key-a".to_string())
            } else {
                Ok("key-b".to_string())
            }
        })
        .await
        .unwrap();
        assert_eq!(winner, (1, "key-b".to_string()));
        assert!(start.elapsed() < Duration::from_secs(2));
    }

    #[tokio::test]
    async fn race_hello_starts_next_immediately_when_current_fails() {
        let start = std::time::Instant::now();
        let winner = race_hello(&["a", "b"], 0, |entry| async move {
            if *entry == "a" {
                Err("down".to_string())
            } else {
                Ok("key-b".to_string())
            }
        })
        .await
        .unwrap();
        assert_eq!(winner, (1, "key-b".to_string()));
        assert!(start.elapsed() < Duration::from_millis(150));
    }

    #[tokio::test]
    async fn race_hello_returns_error_when_both_fail() {
        let err = race_hello(&["a", "b"], 0, |entry| async move {
            Err(format!("{entry} down"))
        })
        .await
        .unwrap_err();
        assert!(err.contains("a down") && err.contains("b down"));
    }

    #[tokio::test]
    async fn desktop_control_api_and_proxy_work_end_to_end() {
        let dir = std::env::temp_dir().join(format!("molchuan-proxy-test-{}", uuid::Uuid::new_v4()));
        let entry_key = Arc::new(DeviceKey::load_or_create(&dir.join("entry_key.pem")).unwrap());
        let upstream = Router::new()
            .route(
                "/molchuan.hub.v1.AuthService/Hello",
                any(move |body: Bytes| async move { signed_hello(&entry_key, &body) }),
            )
            .route(
                "/molchuan.hub.v1.AuthService/Me",
                any(|req: Request| async move {
                    let auth = req
                        .headers()
                        .get(AUTHORIZATION)
                        .and_then(|v| v.to_str().ok())
                        .unwrap_or("")
                        .to_string();
                    (StatusCode::OK, auth)
                }),
            )
            .route(
                "/molchuan.hub.v1.DeviceService/ListDevices",
                any(|| async { ([(TICKET_HEADER, "mt1.renewed")], "{}") }),
            );
        let up_listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let up_port = up_listener.local_addr().unwrap().port();
        tokio::spawn(async move {
            let _ = axum::serve(up_listener, upstream).await;
        });

        let hubs = Arc::new(HubStore::load(dir.join("hubs.json")));
        let device_key = Arc::new(DeviceKey::load_or_create(&dir.join("device_key.pem")).unwrap());
        let standalone = Arc::new(StandaloneManager::new(dir.clone(), None));

        let rt = DesktopRuntime {
            hubs: hubs.clone(),
            device_key,
            standalone,
            forwards: Arc::new(ForwardManager::new()),
            hostname: "TestMac".into(),
            device_title: "TestMac · Desktop".into(),
            secret: "test-secret-123".into(),
            native: None,
        };
        let proxy_port = start(rt).await.unwrap();
        let client = reqwest::Client::new();

        // 1. Secret check blocks unauthorized calls to /_desktop/state.
        let unauth = client
            .get(format!("http://127.0.0.1:{proxy_port}/_desktop/state"))
            .send()
            .await
            .unwrap();
        assert_eq!(unauth.status(), 403);

        // 2. Authorized /_desktop/hubs/save switches to remote Hub cleanly.
        let saved = client
            .post(format!("http://127.0.0.1:{proxy_port}/_desktop/hubs/save"))
            .header(DESKTOP_SECRET_HEADER, "test-secret-123")
            .header(CONTENT_TYPE, "application/json")
            .body(
                serde_json::to_vec(&serde_json::json!({
                    "title": "Mock Hub",
                    "url": format!("http://127.0.0.1:{up_port}"),
                }))
                .unwrap(),
            )
            .send()
            .await
            .unwrap();
        assert_eq!(saved.status(), 200);
        let state_json: serde_json::Value =
            serde_json::from_slice(&saved.bytes().await.unwrap()).unwrap();
        assert_eq!(state_json["mode"], "remote");
        assert_eq!(state_json["deviceTitle"], "TestMac · Desktop");
        let active_id = state_json["activeId"].as_str().unwrap().to_string();

        // 3. Save auth token via /_desktop/hubs/auth and verify Bearer forwarding.
        let authed = client
            .post(format!("http://127.0.0.1:{proxy_port}/_desktop/hubs/auth"))
            .header(DESKTOP_SECRET_HEADER, "test-secret-123")
            .header(CONTENT_TYPE, "application/json")
            .body(
                serde_json::to_vec(&serde_json::json!({
                    "hubId": active_id,
                    "token": "secret-token",
                    "deviceName": "devices/d1",
                }))
                .unwrap(),
            )
            .send()
            .await
            .unwrap();
        assert_eq!(authed.status(), 200);

        let res = client
            .post(format!(
                "http://127.0.0.1:{proxy_port}/molchuan.hub.v1.AuthService/Me"
            ))
            .send()
            .await
            .unwrap();
        assert_eq!(res.status(), 200);
        assert_eq!(res.text().await.unwrap(), "Bearer secret-token");

        // The token is added only for the window's own page: not for a request
        // addressed to another host name, nor for one another origin sent.
        let me = format!("http://127.0.0.1:{proxy_port}/molchuan.hub.v1.AuthService/Me");
        let rebound = client
            .post(&me)
            .header(HOST, format!("evil.example:{proxy_port}"))
            .send()
            .await
            .unwrap();
        assert_eq!(rebound.status(), 403);
        let cross_site = client
            .post(&me)
            .header(ORIGIN, "https://evil.example")
            .send()
            .await
            .unwrap();
        assert_eq!(cross_site.status(), 403);
        let own_page = client
            .post(&me)
            .header(ORIGIN, format!("http://127.0.0.1:{proxy_port}"))
            .send()
            .await
            .unwrap();
        assert_eq!(own_page.text().await.unwrap(), "Bearer secret-token");

        // A ticket the entry renews replaces the saved one and stays out of
        // what the page gets.
        let renewed = client
            .post(format!(
                "http://127.0.0.1:{proxy_port}/molchuan.hub.v1.DeviceService/ListDevices"
            ))
            .send()
            .await
            .unwrap();
        assert_eq!(renewed.status(), 200);
        assert!(renewed.headers().get(TICKET_HEADER).is_none());
        assert_eq!(
            hubs.active_route().unwrap().token.as_deref(),
            Some("mt1.renewed")
        );
        let res = client.post(&me).send().await.unwrap();
        assert_eq!(res.text().await.unwrap(), "Bearer mt1.renewed");

        // 4. Sign via /_desktop/device-key/sign returns valid base64 signature.
        let sign_resp = client
            .post(format!("http://127.0.0.1:{proxy_port}/_desktop/device-key/sign"))
            .header(DESKTOP_SECRET_HEADER, "test-secret-123")
            .header(CONTENT_TYPE, "application/json")
            .body(
                serde_json::to_vec(&serde_json::json!({ "messageB64": STANDARD.encode(b"hello") }))
                    .unwrap(),
            )
            .send()
            .await
            .unwrap();
        assert_eq!(sign_resp.status(), 200);
        let sign_json: serde_json::Value =
            serde_json::from_slice(&sign_resp.bytes().await.unwrap()).unwrap();
        assert!(!sign_json["signatureB64"].as_str().unwrap().is_empty());

        // 5. Notification permission and notify endpoints respond cleanly when authorized.
        let perm_resp = client
            .get(format!(
                "http://127.0.0.1:{proxy_port}/_desktop/notify/permission"
            ))
            .header(DESKTOP_SECRET_HEADER, "test-secret-123")
            .send()
            .await
            .unwrap();
        assert_eq!(perm_resp.status(), 200);
        let perm_json: serde_json::Value =
            serde_json::from_slice(&perm_resp.bytes().await.unwrap()).unwrap();
        assert_eq!(perm_json["permission"], "granted");

        let req_perm_resp = client
            .post(format!(
                "http://127.0.0.1:{proxy_port}/_desktop/notify/request-permission"
            ))
            .header(DESKTOP_SECRET_HEADER, "test-secret-123")
            .send()
            .await
            .unwrap();
        assert_eq!(req_perm_resp.status(), 200);
        let req_perm_json: serde_json::Value =
            serde_json::from_slice(&req_perm_resp.bytes().await.unwrap()).unwrap();
        assert_eq!(req_perm_json["permission"], "granted");

        let notify_resp = client
            .post(format!("http://127.0.0.1:{proxy_port}/_desktop/notify"))
            .header(DESKTOP_SECRET_HEADER, "test-secret-123")
            .header(CONTENT_TYPE, "application/json")
            .body(
                serde_json::to_vec(&serde_json::json!({
                    "title": "Test",
                    "body": "Notification body",
                }))
                .unwrap(),
            )
            .send()
            .await
            .unwrap();
        assert_eq!(notify_resp.status(), 200);

        let _ = std::fs::remove_dir_all(&dir);
    }
}
