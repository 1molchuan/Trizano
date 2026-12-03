use std::fs;
use std::path::PathBuf;
use std::sync::RwLock;

use serde::{Deserialize, Serialize};
use url::Url;
use uuid::Uuid;

use crate::crypto::write_private_file;

pub const DEFAULT_STANDALONE_PORT: u16 = 47910;
const DEFAULT_REMOTE_HUB_ID: &str = "existing-local";
const DEFAULT_REMOTE_HUB_URL: &str = "http://127.0.0.1:47900";

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum DesktopMode {
    Unset,
    Standalone,
    Remote,
}

impl Default for DesktopMode {
    fn default() -> Self {
        DesktopMode::Unset
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct StandaloneConfig {
    #[serde(default = "default_standalone_port")]
    pub port: u16,
    #[serde(default)]
    pub listen_all: bool,
    #[serde(default)]
    pub device_name: Option<String>,
    #[serde(default)]
    pub token: Option<String>,
}

fn default_standalone_port() -> u16 {
    DEFAULT_STANDALONE_PORT
}

impl Default for StandaloneConfig {
    fn default() -> Self {
        Self {
            port: DEFAULT_STANDALONE_PORT,
            listen_all: false,
            device_name: None,
            token: None,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct StoredHub {
    pub id: String,
    pub title: String,
    pub url: String,
    #[serde(default)]
    pub device_name: Option<String>,
    /// The session ticket, which every entry of the group takes.
    #[serde(default)]
    pub token: Option<String>,
    /// Base64 SPKI of the identity key of the entry at `url`, pinned at
    /// pairing. Configs from before entries had keys pin it at the first
    /// Hello instead.
    #[serde(default)]
    pub key: Option<String>,
    /// The other entries of the group, as the roster lists them. Failover
    /// tries them in order after the entry at `url` (decentralization-spec S11.2).
    #[serde(default)]
    pub entries: Vec<EntryRef>,
    /// The entry the proxy reached last: 0 for the one at `url`, else 1 plus
    /// its index in `entries`.
    #[serde(default)]
    pub current: usize,
}

/// An entry of the roster that clients can reach (DeviceService.ListEntries).
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct EntryRef {
    pub id: String,
    pub title: String,
    pub origin: String,
    /// Base64 SPKI of the entry's identity key, which signs its Hello.
    pub key: String,
}

/// An entry the proxy may send the hub API to.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Entry {
    pub origin: String,
    /// The key its Hello has to be signed with; None while nothing is pinned.
    pub key: Option<String>,
}

/// Where the proxy sends the hub API: the entries of the active hub's group,
/// in the order failover tries them.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Route {
    /// The hub's id, "standalone" for the endpoint the desktop runs itself.
    pub hub_id: String,
    pub entries: Vec<Entry>,
    /// Index in `entries` of the entry to try first.
    pub current: usize,
    pub token: Option<String>,
}

impl Route {
    /// Whether the route leads to a remote hub rather than the standalone endpoint.
    pub fn is_remote(&self) -> bool {
        self.hub_id != "standalone"
    }
}

impl StoredHub {
    fn route(&self) -> Route {
        let first = Entry {
            origin: self.url.clone(),
            key: self.key.clone(),
        };
        let rest = self.entries.iter().map(|e| Entry {
            origin: e.origin.clone(),
            key: Some(e.key.clone()),
        });
        Route {
            hub_id: self.id.clone(),
            entries: std::iter::once(first).chain(rest).collect(),
            current: self.current,
            token: self.token.clone(),
        }
    }

    /// Index of the entry at origin in the order `route` lists them.
    fn position(&self, origin: &str) -> Option<usize> {
        if origin == self.url {
            return Some(0);
        }
        self.entries
            .iter()
            .position(|e| e.origin == origin)
            .map(|i| i + 1)
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
struct PersistedConfig {
    #[serde(default)]
    mode: DesktopMode,
    #[serde(default)]
    standalone: StandaloneConfig,
    #[serde(default = "default_active_id")]
    active_id: String,
    #[serde(default)]
    hubs: Vec<StoredHub>,
}

fn default_active_id() -> String {
    DEFAULT_REMOTE_HUB_ID.to_string()
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct PublicHub {
    pub id: String,
    pub title: String,
    pub url: String,
    pub current_origin: String,
    pub current_title: String,
    pub device_name: Option<String>,
    pub has_token: bool,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct StandaloneStatus {
    pub running: bool,
    pub port: u16,
    pub listen_all: bool,
    pub url: String,
    pub web_url: String,
    pub data_dir: String,
    pub bundled_available: bool,
    pub device_name: Option<String>,
    pub has_token: bool,
    pub last_error: Option<String>,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct DesktopStateSnapshot {
    pub mode: DesktopMode,
    pub active_id: String,
    pub hubs: Vec<PublicHub>,
    pub standalone: StandaloneStatus,
    pub device_public_key_b64: String,
    pub hostname: String,
    pub device_title: String,
}

/// Thread-safe desktop configuration (mode, standalone endpoint, and remote hubs).
pub struct HubStore {
    path: PathBuf,
    inner: RwLock<PersistedConfig>,
}

impl HubStore {
    pub fn load(path: PathBuf) -> Self {
        let mut initial = fs::read_to_string(&path)
            .ok()
            .and_then(|raw| serde_json::from_str::<PersistedConfig>(&raw).ok())
            .unwrap_or_else(default_config);

        if initial.hubs.is_empty() {
            initial.hubs = default_remote_hubs();
            initial.active_id = DEFAULT_REMOTE_HUB_ID.to_string();
        }
        // Migrate legacy v0.4.5 config: if mode is Unset and a remote hub already has a token, stay Remote.
        if initial.mode == DesktopMode::Unset
            && initial
                .hubs
                .iter()
                .any(|h| h.token.as_deref().is_some_and(|t| !t.is_empty()))
        {
            initial.mode = DesktopMode::Remote;
        }

        let store = Self {
            path,
            inner: RwLock::new(initial),
        };
        let _ = store.persist();
        store
    }

    pub fn mode(&self) -> DesktopMode {
        self.inner
            .read()
            .map(|g| g.mode)
            .unwrap_or(DesktopMode::Unset)
    }

    pub fn standalone_config(&self) -> StandaloneConfig {
        self.inner
            .read()
            .map(|g| g.standalone.clone())
            .unwrap_or_default()
    }

    pub fn set_mode(&self, mode: DesktopMode) -> Result<(), String> {
        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            guard.mode = mode;
        }
        self.persist()
    }

    pub fn update_standalone_settings(&self, port: u16, listen_all: bool) -> Result<(), String> {
        if port < 1024 {
            return Err("端口号需在 1024 - 65535 之间".to_string());
        }
        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            guard.standalone.port = port;
            guard.standalone.listen_all = listen_all;
            guard.mode = DesktopMode::Standalone;
        }
        self.persist()
    }

    pub fn active_route(&self) -> Option<Route> {
        let guard = self.inner.read().ok()?;
        match guard.mode {
            DesktopMode::Unset => None,
            DesktopMode::Standalone => Some(Route {
                hub_id: "standalone".to_string(),
                entries: vec![Entry {
                    origin: format!("http://127.0.0.1:{}", guard.standalone.port),
                    key: None,
                }],
                current: 0,
                token: guard.standalone.token.clone(),
            }),
            DesktopMode::Remote => {
                let hub = guard
                    .hubs
                    .iter()
                    .find(|h| h.id == guard.active_id)
                    .or_else(|| guard.hubs.first())?;
                Some(hub.route())
            }
        }
    }

    /// The route of a remote hub, active or not.
    pub fn hub_route(&self, hub_id: &str) -> Option<Route> {
        let guard = self.inner.read().ok()?;
        guard.hubs.iter().find(|h| h.id == hub_id).map(StoredHub::route)
    }

    /// Records the entry at origin as the one to try first, unless the list
    /// changed meanwhile and dropped it.
    pub fn set_current(&self, hub_id: &str, origin: &str) -> Result<(), String> {
        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            let hub = find_hub(&mut guard.hubs, hub_id)?;
            if let Some(i) = hub.position(origin) {
                hub.current = i;
            }
        }
        self.persist()
    }

    /// Pins the identity key of the hub's entry at origin.
    pub fn pin_key(&self, hub_id: &str, origin: &str, key: String) -> Result<(), String> {
        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            let hub = find_hub(&mut guard.hubs, hub_id)?;
            match hub.position(origin) {
                Some(0) => hub.key = Some(key),
                Some(i) => hub.entries[i - 1].key = key,
                None => return Err(format!("{origin} 不在这个 Hub 的入口列表里")),
            }
        }
        self.persist()
    }

    /// Replaces the other entries of the hub's group with the roster's list.
    /// The entry at `url` stays first: the roster may list it under another
    /// origin or none. The current entry stays current while it is listed.
    pub fn set_entries(&self, hub_id: &str, listed: Vec<EntryRef>) -> Result<(), String> {
        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            let hub = find_hub(&mut guard.hubs, hub_id)?;
            let current = match hub.current {
                0 => hub.url.clone(),
                i => hub.entries[i - 1].origin.clone(),
            };
            hub.entries = listed
                .into_iter()
                .filter(|e| hub.key.as_deref() != Some(e.key.as_str()))
                .collect();
            hub.current = hub.position(&current).unwrap_or(0);
        }
        self.persist()
    }

    pub fn snapshot(
        &self,
        standalone_runtime: StandaloneStatus,
        public_key_b64: String,
        hostname: String,
        device_title: String,
    ) -> DesktopStateSnapshot {
        let guard = self.inner.read().expect("hub store lock");
        let hubs = guard
            .hubs
            .iter()
            .map(|h| {
                let (current_origin, current_title) = match h.current {
                    0 => (h.url.clone(), h.title.clone()),
                    i => (
                        h.entries[i - 1].origin.clone(),
                        h.entries[i - 1].title.clone(),
                    ),
                };
                PublicHub {
                    id: h.id.clone(),
                    title: h.title.clone(),
                    url: h.url.clone(),
                    current_origin,
                    current_title,
                    device_name: h.device_name.clone(),
                    has_token: h.token.as_deref().is_some_and(|t| !t.is_empty()),
                }
            })
            .collect();
        DesktopStateSnapshot {
            mode: guard.mode,
            active_id: guard.active_id.clone(),
            hubs,
            standalone: standalone_runtime,
            device_public_key_b64: public_key_b64,
            hostname,
            device_title,
        }
    }

    pub fn save_hub(
        &self,
        id: Option<String>,
        title: String,
        raw_url: String,
    ) -> Result<(), String> {
        let clean_url = normalize_hub_url(&raw_url)?;
        let clean_title = if title.trim().is_empty() {
            clean_url
                .trim_start_matches("https://")
                .trim_start_matches("http://")
                .to_string()
        } else {
            title.trim().to_string()
        };

        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            if let Some(target_id) = id {
                if let Some(existing) = guard.hubs.iter_mut().find(|h| h.id == target_id) {
                    let url_changed = existing.url != clean_url;
                    existing.title = clean_title;
                    existing.url = clean_url;
                    if url_changed {
                        existing.token = None;
                        existing.device_name = None;
                        existing.key = None;
                        existing.entries.clear();
                        existing.current = 0;
                    }
                    guard.active_id = target_id;
                } else {
                    return Err("指定的 Hub 不存在".to_string());
                }
            } else if let Some(existing) = guard.hubs.iter_mut().find(|h| h.url == clean_url) {
                existing.title = clean_title;
                guard.active_id = existing.id.clone();
            } else {
                let new_id = Uuid::new_v4().to_string();
                guard.hubs.push(StoredHub {
                    id: new_id.clone(),
                    title: clean_title,
                    url: clean_url,
                    device_name: None,
                    token: None,
                    key: None,
                    entries: Vec::new(),
                    current: 0,
                });
                guard.active_id = new_id;
            }
            guard.mode = DesktopMode::Remote;
        }
        self.persist()
    }

    pub fn select_hub(&self, id: &str) -> Result<(), String> {
        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            if !guard.hubs.iter().any(|h| h.id == id) {
                return Err("指定的 Hub 不存在".to_string());
            }
            guard.active_id = id.to_string();
            guard.mode = DesktopMode::Remote;
        }
        self.persist()
    }

    pub fn remove_hub(&self, id: &str) -> Result<(), String> {
        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            if guard.hubs.len() <= 1 {
                return Err("至少需要保留一个远端 Hub 配置".to_string());
            }
            guard.hubs.retain(|h| h.id != id);
            if !guard.hubs.iter().any(|h| h.id == guard.active_id) {
                if let Some(first) = guard.hubs.first() {
                    guard.active_id = first.id.clone();
                }
            }
        }
        self.persist()
    }

    pub fn set_hub_auth(
        &self,
        hub_id: &str,
        token: String,
        device_name: Option<String>,
    ) -> Result<(), String> {
        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            if hub_id == "standalone" {
                guard.standalone.token = if token.is_empty() { None } else { Some(token) };
                if let Some(dev) = device_name.filter(|d| !d.is_empty()) {
                    guard.standalone.device_name = Some(dev);
                }
            } else {
                let target = guard
                    .hubs
                    .iter_mut()
                    .find(|h| h.id == hub_id)
                    .ok_or_else(|| "指定的 Hub 不存在".to_string())?;
                target.token = if token.is_empty() { None } else { Some(token) };
                if let Some(dev) = device_name.filter(|d| !d.is_empty()) {
                    target.device_name = Some(dev);
                }
            }
        }
        self.persist()
    }

    pub fn clear_hub_token(&self, hub_id: Option<&str>) -> Result<(), String> {
        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            let is_standalone = hub_id == Some("standalone")
                || (hub_id.is_none() && guard.mode == DesktopMode::Standalone);
            if is_standalone {
                guard.standalone.token = None;
            } else {
                let id = hub_id
                    .map(|s| s.to_string())
                    .unwrap_or_else(|| guard.active_id.clone());
                if let Some(target) = guard.hubs.iter_mut().find(|h| h.id == id) {
                    target.token = None;
                }
            }
        }
        self.persist()
    }

    fn persist(&self) -> Result<(), String> {
        let guard = self.inner.read().map_err(|_| "store lock poisoned")?;
        let data = serde_json::to_vec_pretty(&*guard)
            .map_err(|e| format!("failed to serialize hub config: {e}"))?;
        write_private_file(&self.path, &data)
    }
}

fn default_remote_hubs() -> Vec<StoredHub> {
    vec![StoredHub {
        id: DEFAULT_REMOTE_HUB_ID.to_string(),
        title: "已有本机服务 (47900)".to_string(),
        url: DEFAULT_REMOTE_HUB_URL.to_string(),
        device_name: None,
        token: None,
        key: None,
        entries: Vec::new(),
        current: 0,
    }]
}

fn find_hub<'a>(hubs: &'a mut [StoredHub], id: &str) -> Result<&'a mut StoredHub, String> {
    hubs.iter_mut()
        .find(|h| h.id == id)
        .ok_or_else(|| "指定的 Hub 不存在".to_string())
}

fn default_config() -> PersistedConfig {
    PersistedConfig {
        mode: DesktopMode::Unset,
        standalone: StandaloneConfig::default(),
        active_id: DEFAULT_REMOTE_HUB_ID.to_string(),
        hubs: default_remote_hubs(),
    }
}

pub fn normalize_hub_url(raw: &str) -> Result<String, String> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return Err("Hub 地址不能为空".to_string());
    }
    let candidate = if trimmed.contains("://") {
        trimmed.to_string()
    } else {
        format!("http://{trimmed}")
    };
    let parsed = Url::parse(&candidate).map_err(|e| format!("Hub 地址格式无效：{e}"))?;
    if parsed.scheme() != "http" && parsed.scheme() != "https" {
        return Err("Hub 地址必须以 http:// 或 https:// 开头".to_string());
    }
    if parsed.host_str().is_none() {
        return Err("Hub 地址缺少主机名".to_string());
    }
    Ok(parsed.as_str().trim_end_matches('/').to_string())
}

#[cfg(test)]
mod tests {
    use super::*;

    /// The entry the proxy tries first and the ticket it sends there.
    fn target(store: &HubStore) -> Option<(String, Option<String>)> {
        store
            .active_route()
            .map(|r| (r.entries[r.current].origin.clone(), r.token))
    }

    #[test]
    fn normalize_urls() {
        assert_eq!(
            normalize_hub_url("127.0.0.1:47900/").unwrap(),
            "http://127.0.0.1:47900"
        );
        assert_eq!(
            normalize_hub_url("https://code.1molchuan.top///").unwrap(),
            "https://code.1molchuan.top"
        );
        assert_eq!(
            normalize_hub_url("http://[2403:d400:1400:31fc::89]:47900/").unwrap(),
            "http://[2403:d400:1400:31fc::89]:47900"
        );
        assert!(normalize_hub_url("ftp://example.com").is_err());
    }

    #[test]
    fn dual_mode_store_switches_cleanly() {
        let dir = std::env::temp_dir().join(format!("molchuan-hub-test-{}", Uuid::new_v4()));
        let path = dir.join("hubs.json");
        let store = HubStore::load(path.clone());
        assert_eq!(store.mode(), DesktopMode::Unset);
        assert_eq!(target(&store), None);

        // Switch to standalone local endpoint mode.
        store.update_standalone_settings(47912, false).unwrap();
        assert_eq!(store.mode(), DesktopMode::Standalone);
        assert_eq!(
            target(&store).unwrap(),
            ("http://127.0.0.1:47912".into(), None)
        );
        store
            .set_hub_auth("standalone", "local-tok".into(), Some("devices/d0".into()))
            .unwrap();
        assert_eq!(
            target(&store).unwrap(),
            ("http://127.0.0.1:47912".into(), Some("local-tok".into()))
        );

        // Save a remote Hub -> switches to Remote mode.
        store
            .save_hub(None, "Mac mini".into(), "https://code.1molchuan.top".into())
            .unwrap();
        assert_eq!(store.mode(), DesktopMode::Remote);
        let active_id = store
            .inner
            .read()
            .unwrap()
            .active_id
            .clone();
        store
            .set_hub_auth(&active_id, "tok-123".into(), Some("devices/d1".into()))
            .unwrap();
        assert_eq!(
            target(&store).unwrap(),
            ("https://code.1molchuan.top".into(), Some("tok-123".into()))
        );

        // Reload preserves both standalone and remote auth cleanly.
        let reloaded = HubStore::load(path);
        assert_eq!(reloaded.mode(), DesktopMode::Remote);
        assert_eq!(
            target(&reloaded).unwrap(),
            ("https://code.1molchuan.top".into(), Some("tok-123".into()))
        );
        reloaded.set_mode(DesktopMode::Standalone).unwrap();
        assert_eq!(
            target(&reloaded).unwrap(),
            ("http://127.0.0.1:47912".into(), Some("local-tok".into()))
        );

        let _ = fs::remove_dir_all(&dir);
    }

    #[test]
    fn config_from_before_entries_routes_to_its_one_hub() {
        let dir = std::env::temp_dir().join(format!("molchuan-hub-test-{}", Uuid::new_v4()));
        let path = dir.join("hubs.json");
        write_private_file(
            &path,
            br#"{"mode":"remote","activeId":"h1","hubs":[{"id":"h1","title":"Mac mini","url":"https://code.1molchuan.top","deviceName":"devices/d1","token":"tok-old"}]}"#,
        )
        .unwrap();

        let store = HubStore::load(path);
        assert_eq!(
            store.active_route().unwrap(),
            Route {
                hub_id: "h1".into(),
                entries: vec![Entry {
                    origin: "https://code.1molchuan.top".into(),
                    key: None,
                }],
                current: 0,
                token: Some("tok-old".into()),
            }
        );

        let _ = fs::remove_dir_all(&dir);
    }
}
