use std::fs;
use std::path::Path;

use base64::engine::general_purpose::STANDARD;
use base64::Engine;
use p256::ecdsa::signature::{Signer, Verifier};
use p256::ecdsa::{DerSignature, SigningKey, VerifyingKey};
use p256::pkcs8::{DecodePrivateKey, DecodePublicKey, EncodePrivateKey, EncodePublicKey, LineEnding};
use rand::rngs::OsRng;

/// Persistent P-256 ECDSA device identity for authenticating against any
/// 1molchuan Hub (matching server/hub/auth/pairing.go and Android DeviceKey.kt).
pub struct DeviceKey {
    signing: SigningKey,
    spki_der: Vec<u8>,
}

impl DeviceKey {
    pub fn load_or_create(path: &Path) -> Result<Self, String> {
        let signing = if path.exists() {
            let pem = fs::read_to_string(path)
                .map_err(|e| format!("failed to read device key: {e}"))?;
            SigningKey::from_pkcs8_pem(&pem)
                .map_err(|e| format!("failed to parse device key PEM: {e}"))?
        } else {
            if let Some(parent) = path.parent() {
                fs::create_dir_all(parent)
                    .map_err(|e| format!("failed to create key directory: {e}"))?;
            }
            let key = SigningKey::random(&mut OsRng);
            let pem = key
                .to_pkcs8_pem(LineEnding::LF)
                .map_err(|e| format!("failed to encode device key PEM: {e}"))?;
            write_private_file(path, pem.as_bytes())?;
            key
        };

        let spki_der = signing
            .verifying_key()
            .to_public_key_der()
            .map_err(|e| format!("failed to encode SPKI public key: {e}"))?
            .as_bytes()
            .to_vec();

        Ok(Self { signing, spki_der })
    }

    #[cfg(test)]
    pub fn public_key_spki_der(&self) -> &[u8] {
        &self.spki_der
    }

    pub fn public_key_spki_b64(&self) -> String {
        STANDARD.encode(&self.spki_der)
    }

    /// Produces an ASN.1 DER ECDSA-SHA256 signature over `message`,
    /// directly matching Go's `ecdsa.VerifyASN1(pub, sha256(msg), sig)`.
    pub fn sign_asn1_der(&self, message: &[u8]) -> Vec<u8> {
        let sig: DerSignature = self.signing.sign(message);
        sig.as_bytes().to_vec()
    }
}

/// Checks an ASN.1 DER ECDSA-SHA256 signature over `message` by the P-256
/// key in `spki_der`, as Go's `ecdsa.VerifyASN1` would.
pub fn verify_asn1_der(spki_der: &[u8], message: &[u8], signature: &[u8]) -> Result<(), String> {
    let key = VerifyingKey::from_public_key_der(spki_der)
        .map_err(|e| format!("invalid SPKI public key: {e}"))?;
    let sig = DerSignature::from_bytes(signature)
        .map_err(|e| format!("invalid DER signature: {e}"))?;
    key.verify(message, &sig)
        .map_err(|_| "signature does not verify".to_string())
}

pub fn write_private_file(path: &Path, bytes: &[u8]) -> Result<(), String> {
    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent).map_err(|e| format!("failed to create dir: {e}"))?;
    }
    fs::write(path, bytes).map_err(|e| format!("failed to write {}: {e}", path.display()))?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        let _ = fs::set_permissions(path, fs::Permissions::from_mode(0o600));
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn roundtrip_device_key_and_asn1_signature() {
        let dir = std::env::temp_dir().join(format!("molchuan-key-test-{}", uuid::Uuid::new_v4()));
        let key_path = dir.join("device_key.pem");

        let k1 = DeviceKey::load_or_create(&key_path).expect("create key");
        let k2 = DeviceKey::load_or_create(&key_path).expect("reload key");
        assert_eq!(k1.public_key_spki_der(), k2.public_key_spki_der());

        let msg = b"molchuan-pair-v1\nabc123\nchallenge";
        let sig_bytes = k1.sign_asn1_der(msg);
        let sig = DerSignature::from_bytes(&sig_bytes).expect("valid DER signature");
        let pub_key = VerifyingKey::from_public_key_der(k2.public_key_spki_der()).expect("valid SPKI");
        pub_key.verify(msg, &sig).expect("signature verifies");

        let _ = fs::remove_dir_all(&dir);
    }
}
