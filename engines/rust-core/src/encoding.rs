use base64::engine::general_purpose::{STANDARD, URL_SAFE_NO_PAD};
use base64::Engine;
use hmac::{Hmac, Mac};
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256, Sha512};
use std::collections::HashSet;

type HmacSha256 = Hmac<Sha256>;

pub fn base64_encode(input: &str) -> String {
    STANDARD.encode(input.as_bytes())
}

pub fn base64_decode(input: &str) -> Result<String, String> {
    let cleaned: String = input.chars().filter(|c| !c.is_whitespace()).collect();
    let bytes = STANDARD
        .decode(&cleaned)
        .or_else(|_| URL_SAFE_NO_PAD.decode(&cleaned))
        .map_err(|e| format!("Invalid Base64: {e}"))?;
    String::from_utf8(bytes).map_err(|e| format!("Decoded bytes are not valid UTF-8: {e}"))
}

pub fn url_encode(input: &str) -> String {
    let mut out = String::with_capacity(input.len());
    for b in input.bytes() {
        if b.is_ascii_alphanumeric() || matches!(b, b'-' | b'_' | b'.' | b'~') {
            out.push(b as char);
        } else {
            out.push_str(&format!("%{b:02X}"));
        }
    }
    out
}

pub fn url_decode(input: &str) -> Result<String, String> {
    let bytes = input.as_bytes();
    let mut out = Vec::with_capacity(bytes.len());
    let mut i = 0;
    while i < bytes.len() {
        match bytes[i] {
            b'+' => {
                out.push(b' ');
                i += 1;
            }
            b'%' => {
                if i + 2 >= bytes.len() {
                    return Err("Truncated percent-encoding sequence".into());
                }
                let hex = std::str::from_utf8(&bytes[i + 1..i + 3])
                    .map_err(|_| "Invalid hex sequence".to_string())?;
                let val = u8::from_str_radix(hex, 16)
                    .map_err(|_| format!("Invalid percent-encoding '%{hex}'"))?;
                out.push(val);
                i += 3;
            }
            b => {
                out.push(b);
                i += 1;
            }
        }
    }
    String::from_utf8(out).map_err(|e| format!("Decoded URL is not UTF-8: {e}"))
}

/// Formats a UUID v4 from 16 caller-provided random bytes (RFC 9562).
pub fn format_uuid_v4(mut bytes: [u8; 16]) -> String {
    bytes[6] = (bytes[6] & 0x0f) | 0x40;
    bytes[8] = (bytes[8] & 0x3f) | 0x80;
    format_uuid_bytes(bytes)
}

/// Formats a UUID v7 from millisecond Unix timestamp + 10 random bytes (RFC 9562).
pub fn format_uuid_v7(unix_ms: u64, rand_bytes: [u8; 10]) -> String {
    let mut bytes = [0u8; 16];
    let ts = unix_ms & 0x0000_FFFF_FFFF_FFFF;
    bytes[0] = ((ts >> 40) & 0xff) as u8;
    bytes[1] = ((ts >> 32) & 0xff) as u8;
    bytes[2] = ((ts >> 24) & 0xff) as u8;
    bytes[3] = ((ts >> 16) & 0xff) as u8;
    bytes[4] = ((ts >> 8) & 0xff) as u8;
    bytes[5] = (ts & 0xff) as u8;
    bytes[6..16].copy_from_slice(&rand_bytes);
    bytes[6] = (bytes[6] & 0x0f) | 0x70;
    bytes[8] = (bytes[8] & 0x3f) | 0x80;
    format_uuid_bytes(bytes)
}

fn format_uuid_bytes(b: [u8; 16]) -> String {
    format!(
        "{:02x}{:02x}{:02x}{:02x}-{:02x}{:02x}-{:02x}{:02x}-{:02x}{:02x}-{:02x}{:02x}{:02x}{:02x}{:02x}{:02x}",
        b[0], b[1], b[2], b[3], b[4], b[5], b[6], b[7], b[8], b[9], b[10], b[11], b[12], b[13], b[14], b[15]
    )
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct HashBundle {
    pub sha256: String,
    pub sha512: String,
    pub hmac_sha256: Option<String>,
}

pub fn compute_hashes(input: &str, hmac_key: Option<&str>) -> HashBundle {
    let sha256 = hex_encode(&Sha256::digest(input.as_bytes()));
    let sha512 = hex_encode(&Sha512::digest(input.as_bytes()));
    let hmac_sha256 = hmac_key.filter(|k| !k.is_empty()).and_then(|key| {
        let mut mac = HmacSha256::new_from_slice(key.as_bytes()).ok()?;
        mac.update(input.as_bytes());
        Some(hex_encode(&mac.finalize().into_bytes()))
    });
    HashBundle {
        sha256,
        sha512,
        hmac_sha256,
    }
}

fn hex_encode(bytes: &[u8]) -> String {
    let mut s = String::with_capacity(bytes.len() * 2);
    for b in bytes {
        s.push_str(&format!("{b:02x}"));
    }
    s
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct JwtInspection {
    pub header_json: String,
    pub payload_json: String,
    pub signature_b64: String,
    pub algorithm: String,
    pub signature_verified: bool,
    pub notice: String,
}

/// Decodes a JWT locally for inspection. Explicitly marks signature_verified = false
/// because cryptographic verification against a trusted key is not performed here.
pub fn inspect_jwt(token: &str) -> Result<JwtInspection, String> {
    let parts: Vec<&str> = token.trim().split('.').collect();
    if parts.len() != 3 {
        return Err(
            "JWT must contain exactly 3 dot-separated segments (header.payload.signature)".into(),
        );
    }
    let header_raw = URL_SAFE_NO_PAD
        .decode(parts[0])
        .map_err(|e| format!("Invalid JWT header base64url: {e}"))?;
    let payload_raw = URL_SAFE_NO_PAD
        .decode(parts[1])
        .map_err(|e| format!("Invalid JWT payload base64url: {e}"))?;
    let header_val: serde_json::Value =
        serde_json::from_slice(&header_raw).map_err(|e| format!("Invalid JWT header JSON: {e}"))?;
    let payload_val: serde_json::Value = serde_json::from_slice(&payload_raw)
        .map_err(|e| format!("Invalid JWT payload JSON: {e}"))?;
    let alg = header_val
        .get("alg")
        .and_then(|v| v.as_str())
        .unwrap_or("unknown")
        .to_string();

    Ok(JwtInspection {
        header_json: serde_json::to_string_pretty(&header_val).unwrap_or_default(),
        payload_json: serde_json::to_string_pretty(&payload_val).unwrap_or_default(),
        signature_b64: parts[2].to_string(),
        algorithm: alg,
        signature_verified: false,
        notice: "Local decode only: cryptographic signature was NOT verified. Do not trust claims until verified against the issuer key.".into(),
    })
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct EnvIssue {
    pub line: usize,
    pub severity: String, // "error" | "warning"
    pub key: String,
    pub message: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct EnvValidationResult {
    pub valid_count: usize,
    pub issues: Vec<EnvIssue>,
}

pub fn validate_env_file(content: &str) -> EnvValidationResult {
    let mut seen = HashSet::new();
    let mut issues = Vec::new();
    let mut valid_count = 0;

    for (idx, raw) in content.lines().enumerate() {
        let line_no = idx + 1;
        let line = raw.trim();
        if line.is_empty() || line.starts_with('#') {
            continue;
        }
        let line = line.strip_prefix("export ").unwrap_or(line).trim();
        let Some((key, val)) = line.split_once('=') else {
            issues.push(EnvIssue {
                line: line_no,
                severity: "error".into(),
                key: String::new(),
                message: "Missing '=' assignment operator".into(),
            });
            continue;
        };
        let key = key.trim();
        let val = val.trim();
        if key.is_empty()
            || !key
                .chars()
                .all(|c| c.is_ascii_uppercase() || c.is_ascii_digit() || c == '_')
        {
            issues.push(EnvIssue {
                line: line_no,
                severity: "warning".into(),
                key: key.into(),
                message: "Key should use UPPER_SNAKE_CASE ASCII characters".into(),
            });
        }
        if !seen.insert(key.to_string()) {
            issues.push(EnvIssue {
                line: line_no,
                severity: "error".into(),
                key: key.into(),
                message: "Duplicate environment variable key".into(),
            });
        }
        if val.is_empty() {
            issues.push(EnvIssue {
                line: line_no,
                severity: "warning".into(),
                key: key.into(),
                message: "Empty value assigned".into(),
            });
        } else {
            let lower = key.to_ascii_lowercase();
            let looks_sensitive = lower.contains("secret")
                || lower.contains("key")
                || lower.contains("token")
                || lower.contains("password");
            if looks_sensitive && !val.starts_with("{{vault:") && val.len() >= 12 {
                issues.push(EnvIssue {
                    line: line_no,
                    severity: "warning".into(),
                    key: key.into(),
                    message: "Plaintext secret detected. Keep this file out of Git and prefer AXIOM Vault references.".into(),
                });
            }
        }
        valid_count += 1;
    }

    EnvValidationResult {
        valid_count,
        issues,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn encoding_hashes_jwt_and_env() {
        let enc = base64_encode("axiom-studio");
        assert_eq!(base64_decode(&enc).unwrap(), "axiom-studio");
        assert_eq!(url_decode(&url_encode("a b+c/d")).unwrap(), "a b+c/d");

        let h = compute_hashes("hello", Some("secret"));
        assert_eq!(
            h.sha256,
            "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
        );
        assert!(h.hmac_sha256.is_some());

        let u4 = format_uuid_v4([1u8; 16]);
        assert_eq!(u4.len(), 36);
        assert_eq!(&u4[14..15], "4");

        let u7 = format_uuid_v7(1_735_689_600_000, [2u8; 10]);
        assert_eq!(&u7[14..15], "7");

        let jwt = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJheGlvbSJ9.sig";
        let insp = inspect_jwt(jwt).unwrap();
        assert!(!insp.signature_verified);
        assert_eq!(insp.algorithm, "HS256");

        let env = validate_env_file("PORT=8787\nPORT=8788\nAPI_KEY=sk-test-1234567890\n");
        assert_eq!(env.valid_count, 3);
        assert_eq!(env.issues.len(), 2);
    }
}
