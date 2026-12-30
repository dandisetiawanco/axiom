use serde::de::DeserializeOwned;
use serde::Serialize;
use serde_json::Value;
use wasm_bindgen::JsCast;
use wasm_bindgen_futures::JsFuture;
use web_sys::{Headers, Request, RequestCredentials, RequestInit, Response};

pub async fn api_request<T: DeserializeOwned, B: Serialize>(
    method: &str,
    path: &str,
    csrf: &str,
    body: Option<&B>,
) -> Result<T, String> {
    let opts = RequestInit::new();
    opts.set_method(method);
    opts.set_credentials(RequestCredentials::SameOrigin);

    let headers = Headers::new().map_err(|_| "Failed to create HTTP headers".to_string())?;
    let _ = headers.set("Accept", "application/json");
    if !csrf.is_empty() {
        let _ = headers.set("X-AXIOM-CSRF", csrf);
    }
    if let Some(payload) = body {
        let json_str = serde_json::to_string(payload).map_err(|e| e.to_string())?;
        let _ = headers.set("Content-Type", "application/json");
        opts.set_body(&wasm_bindgen::JsValue::from_str(&json_str));
    }
    opts.set_headers(&headers);

    let req = Request::new_with_str_and_init(path, &opts)
        .map_err(|e| format!("Request creation failed: {e:?}"))?;
    let window = web_sys::window().ok_or_else(|| "No browser window".to_string())?;
    let resp_val = JsFuture::from(window.fetch_with_request(&req))
        .await
        .map_err(|e| format!("Network request failed: {e:?}"))?;
    let resp: Response = resp_val
        .dyn_into()
        .map_err(|_| "Invalid fetch response object".to_string())?;

    let text_promise = resp
        .text()
        .map_err(|_| "Failed reading response body".to_string())?;
    let text_val = JsFuture::from(text_promise)
        .await
        .map_err(|_| "Failed awaiting response text".to_string())?;
    let raw = text_val.as_string().unwrap_or_default();

    if !resp.ok() {
        if let Ok(v) = serde_json::from_str::<Value>(&raw) {
            if let Some(msg) = v.get("error").and_then(|e| e.as_str()) {
                return Err(msg.to_string());
            }
        }
        return Err(format!("HTTP {} {}", resp.status(), raw));
    }

    serde_json::from_str::<T>(&raw).map_err(|e| format!("JSON decode error: {e}"))
}

pub async fn api_get<T: DeserializeOwned>(path: &str) -> Result<T, String> {
    api_request::<T, ()>("GET", path, "", None).await
}

pub async fn api_post<T: DeserializeOwned, B: Serialize>(
    path: &str,
    csrf: &str,
    body: &B,
) -> Result<T, String> {
    api_request("POST", path, csrf, Some(body)).await
}

pub async fn api_put<T: DeserializeOwned, B: Serialize>(
    path: &str,
    csrf: &str,
    body: &B,
) -> Result<T, String> {
    api_request("PUT", path, csrf, Some(body)).await
}

pub async fn api_patch<T: DeserializeOwned, B: Serialize>(
    path: &str,
    csrf: &str,
    body: &B,
) -> Result<T, String> {
    api_request("PATCH", path, csrf, Some(body)).await
}

pub async fn api_delete<T: DeserializeOwned>(path: &str, csrf: &str) -> Result<T, String> {
    api_request::<T, ()>("DELETE", path, csrf, None).await
}
