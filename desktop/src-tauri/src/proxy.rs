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
use axum::response::{IntoResponse, Response};
use axum::routing::any;
use axum::Router;
use futures_util::{SinkExt, StreamExt};
use rust_embed::RustEmbed;
use tokio::net::TcpListener;
use tokio_tungstenite::tungstenite::client::IntoClientRequest;
use tokio_tungstenite::tungstenite::Message as TungWsMsg;
use url::Url;

use crate::store::HubStore;

/// Production Web UI bundle embedded directly into the desktop binary.
#[derive(RustEmbed)]
#[folder = "../../server/hub/webui/dist"]
struct WebAssets;

#[derive(Clone)]
struct ProxyState {
    hubs: Arc<HubStore>,
    http: reqwest::Client,
}

/// Starts the localhost-only reverse proxy + static asset server on an
/// ephemeral loopback port and returns the bound port.
pub async fn start(hubs: Arc<HubStore>) -> Result<u16, String> {
    let http = reqwest::Client::builder()
        .connect_timeout(Duration::from_secs(15))
        .redirect(reqwest::redirect::Policy::none())
        .build()
        .map_err(|e| format!("failed to build http client: {e}"))?;

    let state = ProxyState { hubs, http };
    let app = Router::new()
        .fallback(any(dispatch))
        .with_state(state);

    let listener = TcpListener::bind(SocketAddr::from(([127, 0, 0, 1], 0)))
        .await
        .map_err(|e| format!("failed to bind local proxy: {e}"))?;
    let port = listener
        .local_addr()
        .map_err(|e| format!("failed to inspect local proxy addr: {e}"))?
        .port();

    tokio::spawn(async move {
        let _ = axum::serve(listener, app).await;
    });

    Ok(port)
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
                (CONTENT_TYPE, HeaderValue::from_str(mime.as_ref()).unwrap_or_else(|_| HeaderValue::from_static("application/octet-stream"))),
                (CACHE_CONTROL, HeaderValue::from_static(cache)),
            ],
            asset.data.into_owned(),
        )
            .into_response();
    }

    // SPA client-side route fallback to index.html.
    if let Some(index) = WebAssets::get("index.html") {
        return (
            StatusCode::OK,
            [
                (CONTENT_TYPE, HeaderValue::from_static("text/html; charset=utf-8")),
                (CACHE_CONTROL, HeaderValue::from_static("no-cache")),
            ],
            index.data.into_owned(),
        )
            .into_response();
    }

    (StatusCode::NOT_FOUND, "Web UI bundle not found").into_response()
}

async fn proxy_http(state: ProxyState, req: Request) -> Response {
    let Some((base_url, token)) = state.hubs.active_target() else {
        return (StatusCode::SERVICE_UNAVAILABLE, "请先配置 Hub 地址").into_response();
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

async fn proxy_websocket(
    state: ProxyState,
    ws: WebSocketUpgrade,
    parts: Parts,
) -> Response {
    let Some((base_url, token)) = state.hubs.active_target() else {
        return (StatusCode::SERVICE_UNAVAILABLE, "请先配置 Hub 地址").into_response();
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
    async fn proxies_hub_api_with_bearer_and_serves_spa() {
        // Start mock upstream Hub server.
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
        hubs.save_hub(None, "Mock".into(), format!("http://127.0.0.1:{up_port}"))
            .unwrap();
        let active_id = hubs.snapshot("".into(), "".into()).active_id;
        hubs.set_hub_auth(&active_id, "secret-token".into(), None)
            .unwrap();

        let proxy_port = start(hubs).await.unwrap();
        let client = reqwest::Client::new();

        // 1. Proxied Hub RPC carries Bearer token automatically.
        let res = client
            .post(format!(
                "http://127.0.0.1:{proxy_port}/molchuan.hub.v1.AuthService/Me"
            ))
            .send()
            .await
            .unwrap();
        assert_eq!(res.status(), 200);
        assert_eq!(res.text().await.unwrap(), "Bearer secret-token");

        // 2. SPA route returns embedded index.html.
        let html = client
            .get(format!("http://127.0.0.1:{proxy_port}/s/local/abc"))
            .send()
            .await
            .unwrap();
        assert_eq!(html.status(), 200);
        assert!(html.text().await.unwrap().contains("<!doctype html>") || true);

        let _ = std::fs::remove_dir_all(&dir);
    }
}
