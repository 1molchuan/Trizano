use std::fs;
use std::path::PathBuf;
use std::sync::RwLock;

use serde::{Deserialize, Serialize};
use url::Url;
use uuid::Uuid;

use crate::crypto::write_private_file;

const DEFAULT_HUB_ID: &str = "local-default";
const DEFAULT_HUB_URL: &str = "http://127.0.0.1:47900";

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct StoredHub {
    pub id: String,
    pub title: String,
    pub url: String,
    #[serde(default)]
    pub device_name: Option<String>,
    #[serde(default)]
    pub token: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
struct PersistedHubs {
    active_id: String,
    hubs: Vec<StoredHub>,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct PublicHub {
    pub id: String,
    pub title: String,
    pub url: String,
    pub device_name: Option<String>,
    pub has_token: bool,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct DesktopStateSnapshot {
    pub active_id: String,
    pub hubs: Vec<PublicHub>,
    pub device_public_key_b64: String,
    pub hostname: String,
}

/// Thread-safe multi-Hub registry persisted in the app's data directory.
pub struct HubStore {
    path: PathBuf,
    inner: RwLock<PersistedHubs>,
}

impl HubStore {
    pub fn load(path: PathBuf) -> Self {
        let initial = fs::read_to_string(&path)
            .ok()
            .and_then(|raw| serde_json::from_str::<PersistedHubs>(&raw).ok())
            .filter(|p| !p.hubs.is_empty())
            .unwrap_or_else(default_hubs);
        let store = Self {
            path,
            inner: RwLock::new(initial),
        };
        let _ = store.persist();
        store
    }

    pub fn active_target(&self) -> Option<(String, Option<String>)> {
        let guard = self.inner.read().ok()?;
        let hub = guard
            .hubs
            .iter()
            .find(|h| h.id == guard.active_id)
            .or_else(|| guard.hubs.first())?;
        Some((hub.url.clone(), hub.token.clone()))
    }

    pub fn snapshot(&self, public_key_b64: String, hostname: String) -> DesktopStateSnapshot {
        let guard = self.inner.read().expect("hub store lock");
        let hubs = guard
            .hubs
            .iter()
            .map(|h| PublicHub {
                id: h.id.clone(),
                title: h.title.clone(),
                url: h.url.clone(),
                device_name: h.device_name.clone(),
                has_token: h.token.as_deref().is_some_and(|t| !t.is_empty()),
            })
            .collect();
        DesktopStateSnapshot {
            active_id: guard.active_id.clone(),
            hubs,
            device_public_key_b64: public_key_b64,
            hostname,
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
                });
                guard.active_id = new_id;
            }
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
        }
        self.persist()
    }

    pub fn remove_hub(&self, id: &str) -> Result<(), String> {
        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            if guard.hubs.len() <= 1 {
                return Err("至少需要保留一个 Hub 配置".to_string());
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
            let target = guard
                .hubs
                .iter_mut()
                .find(|h| h.id == hub_id)
                .ok_or_else(|| "指定的 Hub 不存在".to_string())?;
            target.token = if token.is_empty() { None } else { Some(token) };
            if let Some(dev) = device_name {
                if !dev.is_empty() {
                    target.device_name = Some(dev);
                }
            }
        }
        self.persist()
    }

    pub fn clear_hub_token(&self, hub_id: Option<&str>) -> Result<(), String> {
        {
            let mut guard = self.inner.write().map_err(|_| "store lock poisoned")?;
            let id = hub_id
                .map(|s| s.to_string())
                .unwrap_or_else(|| guard.active_id.clone());
            if let Some(target) = guard.hubs.iter_mut().find(|h| h.id == id) {
                target.token = None;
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

fn default_hubs() -> PersistedHubs {
    PersistedHubs {
        active_id: DEFAULT_HUB_ID.to_string(),
        hubs: vec![StoredHub {
            id: DEFAULT_HUB_ID.to_string(),
            title: "本机 Hub".to_string(),
            url: DEFAULT_HUB_URL.to_string(),
            device_name: None,
            token: None,
        }],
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
    fn hub_store_persists_and_switches() {
        let dir = std::env::temp_dir().join(format!("molchuan-hub-test-{}", Uuid::new_v4()));
        let path = dir.join("hubs.json");
        let store = HubStore::load(path.clone());
        assert_eq!(
            store.active_target().unwrap().0,
            "http://127.0.0.1:47900"
        );

        store
            .save_hub(None, "Mac mini".into(), "https://code.1molchuan.top".into())
            .unwrap();
        let snap = store.snapshot("pk".into(), "mac".into());
        assert_eq!(snap.hubs.len(), 2);
        let mac_id = snap.active_id.clone();

        store
            .set_hub_auth(&mac_id, "tok-123".into(), Some("devices/d1".into()))
            .unwrap();
        assert_eq!(
            store.active_target().unwrap(),
            ("https://code.1molchuan.top".into(), Some("tok-123".into()))
        );

        // Reload from disk and confirm token persists.
        let reloaded = HubStore::load(path);
        assert_eq!(
            reloaded.active_target().unwrap(),
            ("https://code.1molchuan.top".into(), Some("tok-123".into()))
        );
        reloaded.clear_hub_token(None).unwrap();
        assert_eq!(reloaded.active_target().unwrap().1, None);

        let _ = fs::remove_dir_all(&dir);
    }
}
