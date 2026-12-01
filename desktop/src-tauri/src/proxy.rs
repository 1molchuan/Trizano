use std::net::SocketAddr;
use std::sync::Arc;
use std::time::Duration;

use axum::body::Body;
use axum::extract::ws::{Message as AxumWsMsg, WebSocket, WebSocketUpgrade};
use axum::extract::{FromRequestParts, Request, State};
use axum::http::header::{
    AUTHORIZATION, CACHE_CONTROL, CONNECTION, CONTENT_LENGTH, CONTENT_TYPE, COOKIE, HOST, ORIGIN,
    SET_COOKIE, TRANSFER_ENCODING, UPGRADE,
};
use axum::http::request::Parts;
use axum::http::{HeaderName, HeaderValue, StatusCode};
use axum::middleware::{self, Next};
use axum::response::{IntoResponse, Response};
use axum::routing::{any, get, post};
use axum::{Json, Router};
use base64::engine::general_purpose::STANDARD;
use base64::Engine;
use futures_util::{SinkExt, StreamExt};
use rust_embed::RustEmbed;
use serde::{Deserialize, Serialize};
use tokio::net::TcpListener;
use tokio_tungstenite::tungstenite::client::IntoClientRequest;
use tokio_tungstenite::tungstenite::Message as TungWsMsg;
use url::Url;

use crate::crypto::DeviceKey;
use crate::standalone::StandaloneManager;
use crate::store::{DesktopMode, DesktopStateSnapshot, HubStore};

const DESKTOP_SECRET_HEADER: &str = "x-molchuan-desktop-secret";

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
    let Some((base_url, token)) = state.rt.hubs.active_target() else {
        return (StatusCode::SERVICE_UNAVAILABLE, "请先选择启动模式或配置 Hub 地址").into_response();
    };

    let path_and_query = req
        .uri()
        .path_and_query()
        .map(|pq| pq.as_str())
        .unwrap_or("/");
    let target_url = format!("{}{}", base_url.trim_end_matches('/'), path_and_query);
    let upstream_origin = origin_of(&base_url);

    let method = match reqwest::Method::from_bytes(req.method().as_str().as_bytes()) {
        Ok(m) => m,
        Err(_) => return (StatusCode::METHOD_NOT_ALLOWED, "Unsupported method").into_response(),
    };

    let mut builder = state.http.request(method, &target_url);

    for (name, value) in req.headers() {
        if is_hop_by_hop(name) || name == HOST || name == COOKIE || name == AUTHORIZATION {
            continue;
        }
        if name == ORIGIN {
            if let Some(ref orig) = upstream_origin {
                builder = builder.header(ORIGIN.as_str(), orig.as_str());
            }
            continue;
        }
        builder = builder.header(name.as_str(), value.as_bytes());
    }

    if let Some(tok) = token.filter(|t| !t.is_empty()) {
        builder = builder.header(AUTHORIZATION.as_str(), format!("Bearer {tok}"));
    }

    let body_stream = req.into_body().into_data_stream();
    builder = builder.body(reqwest::Body::wrap_stream(body_stream));

    let upstream_resp = match builder.send().await {
        Ok(r) => r,
        Err(err) => {
            return (
                StatusCode::BAD_GATEWAY,
                format!("无法连接 Hub ({base_url})：{err}"),
            )
                .into_response();
        }
    };

    let status = StatusCode::from_u16(upstream_resp.status().as_u16())
        .unwrap_or(StatusCode::BAD_GATEWAY);
    let mut response_builder = Response::builder().status(status);
    if let Some(headers) = response_builder.headers_mut() {
        for (name, value) in upstream_resp.headers() {
            if is_hop_by_hop(name) || name == SET_COOKIE || name == CONTENT_LENGTH {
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
    response_builder
        .body(Body::from_stream(stream))
        .unwrap_or_else(|_| (StatusCode::INTERNAL_SERVER_ERROR, "proxy stream error").into_response())
}

async fn proxy_websocket(state: ProxyState, ws: WebSocketUpgrade, parts: Parts) -> Response {
    let Some((base_url, token)) = state.rt.hubs.active_target() else {
        return (StatusCode::SERVICE_UNAVAILABLE, "请先选择启动模式或配置 Hub 地址").into_response();
    };

    let path_and_query = parts
        .uri
        .path_and_query()
        .map(|pq| pq.as_str())
        .unwrap_or("/");
    let ws_base = if let Some(rest) = base_url.strip_prefix("https://") {
        format!("wss://{}", rest.trim_end_matches('/'))
    } else if let Some(rest) = base_url.strip_prefix("http://") {
        format!("ws://{}", rest.trim_end_matches('/'))
    } else {
        base_url.trim_end_matches('/').to_string()
    };
    let target_url = format!("{ws_base}{path_and_query}");
    let upstream_origin = origin_of(&base_url);

    ws.on_upgrade(move |client_socket| async move {
        let _ = bridge_ws(client_socket, target_url, token, upstream_origin).await;
    })
}

async fn bridge_ws(
    client_ws: WebSocket,
    target_url: String,
    token: Option<String>,
    upstream_origin: Option<String>,
) -> Result<(), String> {
    let mut request = target_url
        .into_client_request()
        .map_err(|e| format!("invalid ws url: {e}"))?;

    if let Some(tok) = token.filter(|t| !t.is_empty()) {
        if let Ok(hv) = format!("Bearer {tok}").parse() {
            request.headers_mut().insert("Authorization", hv);
        }
    }
    if let Some(orig) = upstream_origin {
        if let Ok(hv) = orig.parse() {
            request.headers_mut().insert("Origin", hv);
        }
    }

    let (upstream_ws, _) = tokio_tungstenite::connect_async(request)
        .await
        .map_err(|e| format!("upstream ws dial failed: {e}"))?;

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

    #[tokio::test]
    async fn desktop_control_api_and_proxy_work_end_to_end() {
        let upstream = Router::new().route(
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
        );
        let up_listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let up_port = up_listener.local_addr().unwrap().port();
        tokio::spawn(async move {
            let _ = axum::serve(up_listener, upstream).await;
        });

        let dir = std::env::temp_dir().join(format!("molchuan-proxy-test-{}", uuid::Uuid::new_v4()));
        let hubs = Arc::new(HubStore::load(dir.join("hubs.json")));
        let device_key = Arc::new(DeviceKey::load_or_create(&dir.join("device_key.pem")).unwrap());
        let standalone = Arc::new(StandaloneManager::new(dir.clone(), None));

        let rt = DesktopRuntime {
            hubs: hubs.clone(),
            device_key,
            standalone,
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
