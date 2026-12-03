use std::collections::BTreeMap;
use std::future::Future;
use std::net::SocketAddr;
use std::pin::Pin;
use std::sync::{Arc, Mutex};

use futures_util::{SinkExt, StreamExt};
use serde::{Deserialize, Serialize};
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::{TcpListener, TcpStream};
use tokio::sync::watch;
use tokio_tungstenite::tungstenite::Message as TungWsMsg;
use tokio_tungstenite::{MaybeTlsStream, WebSocketStream};

pub type WsStream = WebSocketStream<MaybeTlsStream<TcpStream>>;

/// Opens a PreviewService.Dial WebSocket tunnel to the hub for a given node ID.
pub trait TunnelDialer: Send + Sync + 'static {
    fn dial(&self, node: String) -> Pin<Box<dyn Future<Output = Result<WsStream, String>> + Send>>;
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ForwardEntry {
    pub node: String,
    pub port: u16,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum DialRequest {
    Open { port: u32, annotate: bool },
    Data(Vec<u8>),
    CloseWrite,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum DialResponse {
    Data(Vec<u8>),
    CloseWrite,
}

fn push_varint(out: &mut Vec<u8>, mut v: u64) {
    loop {
        let mut byte = (v & 0x7f) as u8;
        v >>= 7;
        if v != 0 {
            byte |= 0x80;
            out.push(byte);
        } else {
            out.push(byte);
            break;
        }
    }
}

fn read_varint(buf: &[u8], pos: &mut usize) -> Result<u64, String> {
    let mut result: u64 = 0;
    let mut shift = 0u32;
    loop {
        if *pos >= buf.len() {
            return Err("truncated varint".to_string());
        }
        let b = buf[*pos];
        *pos += 1;
        if shift >= 64 || (shift == 63 && b > 1) {
            return Err("varint overflow".to_string());
        }
        result |= ((b & 0x7f) as u64) << shift;
        if b & 0x80 == 0 {
            return Ok(result);
        }
        shift += 7;
    }
}

fn read_len_delimited<'a>(buf: &'a [u8], pos: &mut usize) -> Result<&'a [u8], String> {
    let len = read_varint(buf, pos)? as usize;
    let end = pos
        .checked_add(len)
        .filter(|&e| e <= buf.len())
        .ok_or_else(|| "truncated length-delimited field".to_string())?;
    let slice = &buf[*pos..end];
    *pos = end;
    Ok(slice)
}

fn skip_field(buf: &[u8], pos: &mut usize, wire_type: u64) -> Result<(), String> {
    match wire_type {
        0 => {
            read_varint(buf, pos)?;
            Ok(())
        }
        1 => {
            let end = pos
                .checked_add(8)
                .filter(|&e| e <= buf.len())
                .ok_or_else(|| "truncated 64-bit field".to_string())?;
            *pos = end;
            Ok(())
        }
        2 => {
            read_len_delimited(buf, pos)?;
            Ok(())
        }
        5 => {
            let end = pos
                .checked_add(4)
                .filter(|&e| e <= buf.len())
                .ok_or_else(|| "truncated 32-bit field".to_string())?;
            *pos = end;
            Ok(())
        }
        other => Err(format!("unsupported protobuf wire type {other}")),
    }
}

pub fn encode_dial_request(req: &DialRequest) -> Vec<u8> {
    let mut out = Vec::new();
    match req {
        DialRequest::Open { port, annotate } => {
            let mut inner = Vec::new();
            if *port != 0 {
                inner.push((1 << 3) | 0);
                push_varint(&mut inner, *port as u64);
            }
            if *annotate {
                inner.push((2 << 3) | 0);
                inner.push(1);
            }
            out.push((1 << 3) | 2);
            push_varint(&mut out, inner.len() as u64);
            out.extend_from_slice(&inner);
        }
        DialRequest::Data(data) => {
            out.push((2 << 3) | 2);
            push_varint(&mut out, data.len() as u64);
            out.extend_from_slice(data);
        }
        DialRequest::CloseWrite => {
            out.push((3 << 3) | 2);
            out.push(0);
        }
    }
    out
}

#[cfg(test)]
pub fn decode_dial_request(buf: &[u8]) -> Result<DialRequest, String> {
    let mut pos = 0;
    let mut out = None;
    while pos < buf.len() {
        let tag = read_varint(buf, &mut pos)?;
        let field = tag >> 3;
        let wire = tag & 0x07;
        match (field, wire) {
            (1, 2) => {
                let inner = read_len_delimited(buf, &mut pos)?;
                let mut ipos = 0;
                let mut port = 0u32;
                let mut annotate = false;
                while ipos < inner.len() {
                    let itag = read_varint(inner, &mut ipos)?;
                    let ifield = itag >> 3;
                    let iwire = itag & 0x07;
                    match (ifield, iwire) {
                        (1, 0) => port = read_varint(inner, &mut ipos)? as u32,
                        (2, 0) => annotate = read_varint(inner, &mut ipos)? != 0,
                        _ => skip_field(inner, &mut ipos, iwire)?,
                    }
                }
                out = Some(DialRequest::Open { port, annotate });
            }
            (2, 2) => {
                let bytes = read_len_delimited(buf, &mut pos)?;
                out = Some(DialRequest::Data(bytes.to_vec()));
            }
            (3, 2) => {
                let _ = read_len_delimited(buf, &mut pos)?;
                out = Some(DialRequest::CloseWrite);
            }
            _ => skip_field(buf, &mut pos, wire)?,
        }
    }
    out.ok_or_else(|| "empty DialRequest".to_string())
}

#[cfg(test)]
pub fn encode_dial_response(res: &DialResponse) -> Vec<u8> {
    let mut out = Vec::new();
    match res {
        DialResponse::Data(data) => {
            out.push((1 << 3) | 2);
            push_varint(&mut out, data.len() as u64);
            out.extend_from_slice(data);
        }
        DialResponse::CloseWrite => {
            out.push((2 << 3) | 2);
            out.push(0);
        }
    }
    out
}

pub fn decode_dial_response(buf: &[u8]) -> Result<DialResponse, String> {
    let mut pos = 0;
    let mut out = None;
    while pos < buf.len() {
        let tag = read_varint(buf, &mut pos)?;
        let field = tag >> 3;
        let wire = tag & 0x07;
        match (field, wire) {
            (1, 2) => {
                let bytes = read_len_delimited(buf, &mut pos)?;
                out = Some(DialResponse::Data(bytes.to_vec()));
            }
            (2, 2) => {
                let _ = read_len_delimited(buf, &mut pos)?;
                out = Some(DialResponse::CloseWrite);
            }
            _ => skip_field(buf, &mut pos, wire)?,
        }
    }
    out.ok_or_else(|| "empty DialResponse".to_string())
}

struct ActiveForward {
    node: String,
    cancel: watch::Sender<bool>,
}

/// Manages loopback TCP listeners that forward 127.0.0.1:<port> through the
/// hub's PreviewService.Dial WebSocket tunnel with annotation injection enabled.
#[derive(Default)]
pub struct ForwardManager {
    entries: Mutex<BTreeMap<u16, ActiveForward>>,
}

impl ForwardManager {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn list(&self) -> Vec<ForwardEntry> {
        let guard = self.entries.lock().expect("forwards lock");
        guard
            .iter()
            .map(|(&port, active)| ForwardEntry {
                node: active.node.clone(),
                port,
            })
            .collect()
    }

    /// Starts forwarding `127.0.0.1:<port>` to `<node>`'s same loopback port.
    /// Fails if another process or another node already holds `<port>`.
    pub async fn start(
        &self,
        node: String,
        port: u16,
        dialer: Arc<dyn TunnelDialer>,
    ) -> Result<ForwardEntry, String> {
        if port == 0 {
            return Err("端口号必须在 1–65535 之间".to_string());
        }
        if node.is_empty()
            || node.contains('/')
            || node.contains('\\')
            || node.contains("..")
            || node.chars().any(|c| c.is_whitespace())
        {
            return Err("无效的节点标识".to_string());
        }

        {
            let guard = self.entries.lock().expect("forwards lock");
            if let Some(existing) = guard.get(&port) {
                if existing.node == node {
                    return Ok(ForwardEntry { node, port });
                }
                return Err(format!("本机端口 {port} 已被占用"));
            }
        }

        let listener = TcpListener::bind(SocketAddr::from(([127, 0, 0, 1], port)))
            .await
            .map_err(|e| {
                if e.kind() == std::io::ErrorKind::AddrInUse {
                    format!("本机端口 {port} 已被占用")
                } else {
                    format!("监听本机端口 {port} 失败：{e}")
                }
            })?;

        let (cancel_tx, cancel_rx) = watch::channel(false);
        {
            let mut guard = self.entries.lock().expect("forwards lock");
            if let Some(existing) = guard.get(&port) {
                if existing.node == node {
                    return Ok(ForwardEntry { node, port });
                }
                return Err(format!("本机端口 {port} 已被占用"));
            }
            guard.insert(
                port,
                ActiveForward {
                    node: node.clone(),
                    cancel: cancel_tx,
                },
            );
        }

        let accept_node = node.clone();
        tokio::spawn(async move {
            accept_loop(listener, accept_node, port, dialer, cancel_rx).await;
        });

        Ok(ForwardEntry { node, port })
    }

    pub fn stop(&self, port: u16) {
        let removed = self.entries.lock().expect("forwards lock").remove(&port);
        if let Some(active) = removed {
            let _ = active.cancel.send(true);
        }
    }

    pub fn stop_all(&self) {
        let mut guard = self.entries.lock().expect("forwards lock");
        let drained: Vec<_> = std::mem::take(&mut *guard).into_values().collect();
        drop(guard);
        for active in drained {
            let _ = active.cancel.send(true);
        }
    }
}

async fn accept_loop(
    listener: TcpListener,
    node: String,
    port: u16,
    dialer: Arc<dyn TunnelDialer>,
    mut cancel: watch::Receiver<bool>,
) {
    loop {
        tokio::select! {
            _ = cancel.changed() => {
                if *cancel.borrow() {
                    break;
                }
            }
            accepted = listener.accept() => {
                match accepted {
                    Ok((tcp, _)) => {
                        let _ = tcp.set_nodelay(true);
                        let conn_node = node.clone();
                        let conn_dialer = dialer.clone();
                        let conn_cancel = cancel.clone();
                        tokio::spawn(async move {
                            relay_connection(tcp, conn_node, port, conn_dialer, conn_cancel).await;
                        });
                    }
                    Err(_) => break,
                }
            }
        }
    }
}

async fn relay_connection(
    mut tcp: TcpStream,
    node: String,
    port: u16,
    dialer: Arc<dyn TunnelDialer>,
    mut cancel: watch::Receiver<bool>,
) {
    if *cancel.borrow() {
        return;
    }

    let ws = tokio::select! {
        _ = cancel.changed() => return,
        res = dialer.dial(node) => match res {
            Ok(ws) => ws,
            Err(err) => {
                write_dial_error_http(&mut tcp, &err).await;
                return;
            }
        },
    };

    let (mut ws_tx, mut ws_rx) = ws.split();
    let open = encode_dial_request(&DialRequest::Open {
        port: port as u32,
        annotate: true,
    });
    if ws_tx.send(TungWsMsg::Binary(open.into())).await.is_err() {
        return;
    }

    let (mut tcp_read, mut tcp_write) = tcp.into_split();
    let mut tcp_eof = false;
    let mut buf = vec![0u8; 32 * 1024];

    loop {
        tokio::select! {
            _ = cancel.changed() => {
                if *cancel.borrow() {
                    let _ = ws_tx.send(TungWsMsg::Close(None)).await;
                    break;
                }
            }
            read_res = tcp_read.read(&mut buf), if !tcp_eof => {
                match read_res {
                    Ok(0) => {
                        tcp_eof = true;
                        let frame = encode_dial_request(&DialRequest::CloseWrite);
                        if ws_tx.send(TungWsMsg::Binary(frame.into())).await.is_err() {
                            break;
                        }
                    }
                    Ok(n) => {
                        let frame = encode_dial_request(&DialRequest::Data(buf[..n].to_vec()));
                        if ws_tx.send(TungWsMsg::Binary(frame.into())).await.is_err() {
                            break;
                        }
                    }
                    Err(_) => {
                        let _ = ws_tx.send(TungWsMsg::Close(None)).await;
                        break;
                    }
                }
            }
            ws_msg = ws_rx.next() => {
                match ws_msg {
                    Some(Ok(TungWsMsg::Binary(bytes))) => {
                        match decode_dial_response(&bytes) {
                            Ok(DialResponse::Data(data)) => {
                                if tcp_write.write_all(&data).await.is_err() {
                                    let _ = ws_tx.send(TungWsMsg::Close(None)).await;
                                    break;
                                }
                            }
                            Ok(DialResponse::CloseWrite) => {
                                let _ = tcp_write.shutdown().await;
                            }
                            Err(_) => {
                                let _ = ws_tx.send(TungWsMsg::Close(None)).await;
                                break;
                            }
                        }
                    }
                    Some(Ok(TungWsMsg::Ping(p))) => {
                        if ws_tx.send(TungWsMsg::Pong(p)).await.is_err() {
                            break;
                        }
                    }
                    Some(Ok(TungWsMsg::Pong(_))) | Some(Ok(TungWsMsg::Frame(_))) => {}
                    Some(Ok(TungWsMsg::Close(_))) | Some(Ok(TungWsMsg::Text(_))) | Some(Err(_)) | None => {
                        let _ = tcp_write.shutdown().await;
                        break;
                    }
                }
            }
        }
    }
}

async fn write_dial_error_http(tcp: &mut TcpStream, msg: &str) {
    let escaped = msg
        .replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;");
    let body = format!(
        "<!doctype html><meta charset=\"utf-8\"><title>预览连接失败</title>\
         <body style=\"font-family:system-ui,sans-serif;padding:24px;color:#334155\">\
         <h3 style=\"margin:0 0 8px;font-size:15px\">无法连接预览服务</h3>\
         <p style=\"margin:0;font-size:13px\">{escaped}</p></body>"
    );
    let resp = format!(
        "HTTP/1.1 502 Bad Gateway\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",
        body.len(),
        body
    );
    let _ = tcp.write_all(resp.as_bytes()).await;
    let _ = tcp.shutdown().await;
}

#[cfg(test)]
mod tests {
    use super::*;
    use axum::extract::ws::{Message as AxumWsMsg, WebSocketUpgrade};
    use axum::routing::get;
    use axum::Router;
    use tokio_tungstenite::tungstenite::client::IntoClientRequest;

    #[test]
    fn dial_request_and_response_protobuf_roundtrip() {
        let open = DialRequest::Open {
            port: 5173,
            annotate: true,
        };
        let encoded_open = encode_dial_request(&open);
        assert_eq!(decode_dial_request(&encoded_open).unwrap(), open);

        let open_plain = DialRequest::Open {
            port: 8080,
            annotate: false,
        };
        assert_eq!(
            decode_dial_request(&encode_dial_request(&open_plain)).unwrap(),
            open_plain
        );

        let req_data = DialRequest::Data(b"GET / HTTP/1.1\r\n\r\n".to_vec());
        assert_eq!(
            decode_dial_request(&encode_dial_request(&req_data)).unwrap(),
            req_data
        );

        let req_close = DialRequest::CloseWrite;
        assert_eq!(
            decode_dial_request(&encode_dial_request(&req_close)).unwrap(),
            req_close
        );

        let res_data = DialResponse::Data(b"HTTP/1.1 200 OK\r\n\r\nhello".to_vec());
        assert_eq!(
            decode_dial_response(&encode_dial_response(&res_data)).unwrap(),
            res_data
        );

        let res_close = DialResponse::CloseWrite;
        assert_eq!(
            decode_dial_response(&encode_dial_response(&res_close)).unwrap(),
            res_close
        );
    }

    struct FakeHubDialer {
        ws_url: String,
    }

    impl TunnelDialer for FakeHubDialer {
        fn dial(
            &self,
            node: String,
        ) -> Pin<Box<dyn Future<Output = Result<WsStream, String>> + Send>> {
            let url = format!("{}/nodes/{node}/molchuan.node.v1.PreviewService/Dial", self.ws_url);
            Box::pin(async move {
                let req = url
                    .into_client_request()
                    .map_err(|e| format!("bad ws url: {e}"))?;
                let (ws, _) = tokio_tungstenite::connect_async(req)
                    .await
                    .map_err(|e| format!("dial failed: {e}"))?;
                Ok(ws)
            })
        }
    }

    #[tokio::test]
    async fn local_listener_roundtrips_through_fake_hub_ws() {
        // Fake hub WS: verifies DialOpen{port, annotate: true}, echoes data
        // framed in DialResponse::Data, and mirrors close_write half-close.
        let seen_open = Arc::new(Mutex::new(None::<(u32, bool)>));
        let seen_open_srv = seen_open.clone();
        let app = Router::new().route(
            "/nodes/{node}/molchuan.node.v1.PreviewService/Dial",
            get(move |ws: WebSocketUpgrade| {
                let seen_open = seen_open_srv.clone();
                async move {
                    ws.on_upgrade(move |mut socket| async move {
                        while let Some(Ok(msg)) = socket.next().await {
                            let AxumWsMsg::Binary(bytes) = msg else {
                                continue;
                            };
                            match decode_dial_request(&bytes).unwrap() {
                                DialRequest::Open { port, annotate } => {
                                    *seen_open.lock().unwrap() = Some((port, annotate));
                                }
                                DialRequest::Data(payload) => {
                                    let mut reply = b"echo:".to_vec();
                                    reply.extend_from_slice(&payload);
                                    let frame = encode_dial_response(&DialResponse::Data(reply));
                                    let _ = socket.send(AxumWsMsg::Binary(frame.into())).await;
                                }
                                DialRequest::CloseWrite => {
                                    let frame = encode_dial_response(&DialResponse::CloseWrite);
                                    let _ = socket.send(AxumWsMsg::Binary(frame.into())).await;
                                    let _ = socket.send(AxumWsMsg::Close(None)).await;
                                    break;
                                }
                            }
                        }
                    })
                }
            }),
        );

        let hub_ln = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let hub_port = hub_ln.local_addr().unwrap().port();
        tokio::spawn(async move {
            let _ = axum::serve(hub_ln, app).await;
        });

        // Reserve a free loopback port, then release it for ForwardManager::start.
        let probe = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let port = probe.local_addr().unwrap().port();
        drop(probe);

        let mgr = ForwardManager::new();
        let dialer = Arc::new(FakeHubDialer {
            ws_url: format!("ws://127.0.0.1:{hub_port}"),
        });
        let entry = mgr.start("vps-1".to_string(), port, dialer.clone()).await.unwrap();
        assert_eq!(entry, ForwardEntry { node: "vps-1".to_string(), port });
        assert_eq!(mgr.list(), vec![entry]);

        // Second node requesting the same port fails with a clear message.
        let conflict = mgr.start("vps-2".to_string(), port, dialer).await.unwrap_err();
        assert!(conflict.contains(&format!("本机端口 {port} 已被占用")));

        // Round-trip bytes + half-close through the forwarded local listener.
        let mut client = TcpStream::connect(SocketAddr::from(([127, 0, 0, 1], port)))
            .await
            .unwrap();
        client.write_all(b"ping-preview").await.unwrap();
        client.shutdown().await.unwrap();

        let mut received = Vec::new();
        client.read_to_end(&mut received).await.unwrap();
        assert_eq!(received, b"echo:ping-preview");
        assert_eq!(*seen_open.lock().unwrap(), Some((port as u32, true)));

        mgr.stop(port);
        assert!(mgr.list().is_empty());
    }
}
