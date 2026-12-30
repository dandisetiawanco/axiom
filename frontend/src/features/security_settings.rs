use leptos::prelude::*;
use serde_json::Value;
use wasm_bindgen_futures::spawn_local;

use crate::services::api::{api_delete, api_get, api_post, api_put};
use crate::state::{copy_to_clipboard, event_target_value, AppState, Lang};

#[component]
pub fn SecurityScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let overview = RwSignal::new(Option::<Value>::None);
    let sec_name = RwSignal::new(String::new());
    let sec_scope = RwSignal::new("ai".to_string());
    let sec_val = RwSignal::new(String::new());
    let allow_input = RwSignal::new("127.0.0.1:8787, 127.0.0.1:11434, localhost:8787".to_string());

    let load_sec = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/security/overview").await {
                if let Some(arr) = v.get("allowed_local_endpoints").and_then(|a| a.as_array()) {
                    let joined: Vec<String> = arr
                        .iter()
                        .filter_map(|x| x.as_str().map(String::from))
                        .collect();
                    allow_input.set(joined.join(", "));
                }
                overview.set(Some(v));
            }
        });
    };
    load_sec();

    let save_secret = move |ev: web_sys::SubmitEvent| {
        ev.prevent_default();
        let csrf = app.csrf_token.get_untracked();
        let payload = serde_json::json!({
            "name": sec_name.get_untracked(),
            "scope": sec_scope.get_untracked(),
            "value": sec_val.get_untracked()
        });
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/vault/secrets", &csrf, &payload).await {
                Ok(_) => {
                    sec_name.set(String::new());
                    sec_val.set(String::new());
                    app.notify(
                        "ok",
                        "Secret encrypted with AES-256-GCM and stored in Developer Vault.",
                    );
                    load_sec();
                }
                Err(e) => app.notify("err", e),
            }
        });
    };

    let save_allowlist = move |_| {
        let csrf = app.csrf_token.get_untracked();
        let list: Vec<String> = allow_input
            .get_untracked()
            .split(',')
            .map(|s| s.trim().to_string())
            .filter(|s| !s.is_empty())
            .collect();
        spawn_local(async move {
            if api_put::<Value, Value>(
                "/api/v1/preferences",
                &csrf,
                &serde_json::json!({"key": "allowed_local_endpoints", "value": list}),
            )
            .await
            .is_ok()
            {
                app.notify("ok", "Updated Approved Local Dev Endpoints for SSRF guard.");
                load_sec();
            }
        });
    };

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"Security Center & Developer Vault"</h1>
                    <p class="screen-subtitle">"Inspect posture controls, secret scanner findings, audit trails, and AES-256-GCM encrypted credentials. Raw secret values are never returned to the browser."</p>
                </div>
            </header>

            {move || {
                let data = overview.get().unwrap_or(Value::Null);
                let checks = data.get("posture_checks").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                let secrets = data.get("vault_secrets").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                let findings = data.get("findings").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                let audits = data.get("recent_audit").and_then(|v| v.as_array()).cloned().unwrap_or_default();

                view! {
                    <div class="stack">
                        <div class="split-even">
                            <section class="panel stack">
                                <h2 class="section-title" style="margin:0">"Encrypted Developer Vault (AES-256-GCM)"</h2>
                                <form class="stack" on:submit=save_secret>
                                    <div class="row">
                                        <input class="input mono" style="flex:1 1 150px" required=true placeholder="SECRET_NAME" prop:value=move || sec_name.get() on:input=move |ev| sec_name.set(event_target_value(&ev)) />
                                        <select class="select" style="width:120px" aria-label="Secret Scope" prop:value=move || sec_scope.get() on:change=move |ev| sec_scope.set(event_target_value(&ev))>
                                            <option value="ai">"AI Key"</option>
                                            <option value="api">"API Token"</option>
                                            <option value="database">"Database"</option>
                                            <option value="general">"General"</option>
                                        </select>
                                    </div>
                                    <input class="input mono" type="password" required=true placeholder="Secret value (encrypted server-side, never returned)" prop:value=move || sec_val.get() on:input=move |ev| sec_val.set(event_target_value(&ev)) />
                                    <button type="submit" class="btn btn-primary">"Encrypt & Store Secret"</button>
                                </form>

                                <div class="table-wrap">
                                    <table class="data-table">
                                        <thead><tr><th>"Reference"</th><th>"Masked Hint"</th><th>"Actions"</th></tr></thead>
                                        <tbody>
                                            {if secrets.is_empty() {
                                                view! { <tr><td colspan="3" style="color:var(--ink-muted)">"No credentials stored yet."</td></tr> }.into_any()
                                            } else {
                                                secrets.into_iter().map(|s| {
                                                    let nm = s.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                    let rf = s.get("reference").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                    let rf_cp = rf.clone();
                                                    let hint = s.get("masked_hint").and_then(|v| v.as_str()).unwrap_or("••••").to_string();
                                                    view! {
                                                        <tr>
                                                            <td class="mono">{rf}</td>
                                                            <td class="mono">{hint}</td>
                                                            <td>
                                                                <div class="row">
                                                                    <button type="button" class="btn btn-sm" on:click=move |_| { copy_to_clipboard(&rf_cp); app.notify("ok", "Copied vault reference."); }>"Copy Ref"</button>
                                                                    <button type="button" class="btn btn-danger btn-sm" on:click=move |_| {
                                                                        let csrf = app.csrf_token.get_untracked();
                                                                        let del_n = nm.clone();
                                                                        spawn_local(async move {
                                                                            if api_delete::<Value>(&format!("/api/v1/vault/secrets/{del_n}"), &csrf).await.is_ok() { load_sec(); }
                                                                        });
                                                                    }>"Delete"</button>
                                                                </div>
                                                            </td>
                                                        </tr>
                                                    }
                                                }).collect_view().into_any()
                                            }}
                                        </tbody>
                                    </table>
                                </div>
                            </section>

                            <section class="panel stack">
                                <h2 class="section-title" style="margin:0">"Security Posture & SSRF Allowlist"</h2>
                                <div class="stack" style="gap:8px">
                                    {checks.into_iter().map(|c| {
                                        let nm = c.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                        let det = c.get("detail").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                        let ok = c.get("status").and_then(|v| v.as_bool()).unwrap_or(false);
                                        view! {
                                            <div class="row-between" style="padding:8px;border:1px solid var(--border-subtle);border-radius:8px">
                                                <div><strong style="font-size:0.84rem">{nm}</strong><div style="font-size:0.76rem;color:var(--ink-muted)">{det}</div></div>
                                                <span class=if ok { "tag tag-ok" } else { "tag tag-warn" }>{if ok { "Active" } else { "Review" }}</span>
                                            </div>
                                        }
                                    }).collect_view()}
                                </div>
                                <div class="field-group">
                                    <label class="field-label" for="ssrf-allow">"Approved Local Dev Endpoints (comma-separated host:port)"</label>
                                    <div class="row">
                                        <input id="ssrf-allow" class="input mono" style="flex:1 1 200px" prop:value=move || allow_input.get() on:input=move |ev| allow_input.set(event_target_value(&ev)) />
                                        <button type="button" class="btn" on:click=save_allowlist>"Save Allowlist"</button>
                                    </div>
                                </div>
                            </section>
                        </div>

                        <section class="panel stack">
                            <h2 class="section-title" style="margin:0">{format!("Project Secret Scanner Findings ({})", findings.len())}</h2>
                            {if findings.is_empty() {
                                view! { <div class="notice-banner">"Zero exposed secret findings in indexed project folders."</div> }.into_any()
                            } else {
                                view! {
                                    <div class="table-wrap">
                                        <table class="data-table">
                                            <thead><tr><th>"Severity"</th><th>"Rule"</th><th>"Location"</th><th>"Redacted Match"</th><th>"Remediation"</th></tr></thead>
                                            <tbody>
                                                {findings.into_iter().map(|f| view! {
                                                    <tr>
                                                        <td><span class="tag tag-err">{f.get("severity").and_then(|v| v.as_str()).unwrap_or("").to_string()}</span></td>
                                                        <td><strong>{f.get("title").and_then(|v| v.as_str()).unwrap_or("").to_string()}</strong></td>
                                                        <td class="mono">{f.get("location").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td>
                                                        <td class="mono">{f.get("detail").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td>
                                                        <td>{f.get("remediation").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td>
                                                    </tr>
                                                }).collect_view()}
                                            </tbody>
                                        </table>
                                    </div>
                                }.into_any()
                            }}
                        </section>

                        <section class="panel stack">
                            <h2 class="section-title" style="margin:0">"Audit Event Log"</h2>
                            <div class="table-wrap" style="max-height:240px;overflow-y:auto">
                                <table class="data-table">
                                    <thead><tr><th>"Time (UTC)"</th><th>"Action"</th><th>"Summary"</th><th>"Status"</th></tr></thead>
                                    <tbody>
                                        {audits.into_iter().map(|a| view! {
                                            <tr>
                                                <td class="mono" style="font-size:0.75rem">{a.get("created_at").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td>
                                                <td class="mono">{a.get("action").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td>
                                                <td>{a.get("summary").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td>
                                                <td><span class="tag tag-ok">{a.get("status").and_then(|v| v.as_str()).unwrap_or("").to_string()}</span></td>
                                            </tr>
                                        }).collect_view()}
                                    </tbody>
                                </table>
                            </div>
                        </section>
                    </div>
                }
            }}
        </div>
    }
}

#[component]
pub fn SettingsScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let health = RwSignal::new(Option::<Value>::None);
    let providers = RwSignal::new(Vec::<Value>::new());
    let backup_msg = RwSignal::new(Option::<String>::None);
    let restore_path = RwSignal::new(String::new());

    let load_settings = move || {
        spawn_local(async move {
            if let Ok(v) = api_get::<Value>("/api/v1/health").await {
                health.set(Some(v));
            }
            if let Ok(v) = api_get::<Value>("/api/v1/ai/providers").await {
                providers.set(
                    v.get("providers")
                        .and_then(|x| x.as_array())
                        .cloned()
                        .unwrap_or_default(),
                );
            }
        });
    };
    load_settings();

    let run_backup = move |_| {
        let csrf = app.csrf_token.get_untracked();
        spawn_local(async move {
            match api_post::<Value, Value>("/api/v1/system/backup", &csrf, &serde_json::json!({}))
                .await
            {
                Ok(v) => {
                    let fname = v
                        .get("filename")
                        .and_then(|x| x.as_str())
                        .unwrap_or("")
                        .to_string();
                    let sz = v.get("size_bytes").and_then(|x| x.as_i64()).unwrap_or(0);
                    restore_path.set(fname.clone());
                    backup_msg.set(Some(format!("Verified SQLite backup created: {fname} ({sz} bytes, PRAGMA integrity_check: ok)")));
                    app.notify("ok", "Local SQLite backup created and integrity-verified.");
                }
                Err(e) => app.notify("err", e),
            }
        });
    };

    let run_restore = move |_| {
        let csrf = app.csrf_token.get_untracked();
        let bp = restore_path.get_untracked();
        if bp.trim().is_empty() {
            app.notify(
                "err",
                "Specify a backup filename inside AXIOM's backups folder.",
            );
            return;
        }
        spawn_local(async move {
            match api_post::<Value, Value>(
                "/api/v1/system/restore",
                &csrf,
                &serde_json::json!({"backup_path": bp}),
            )
            .await
            {
                Ok(v) => {
                    let snap = v
                        .get("recovery_snapshot")
                        .and_then(|x| x.as_str())
                        .unwrap_or("")
                        .to_string();
                    backup_msg.set(Some(format!(
                        "Backup restored cleanly. Pre-restore recovery snapshot saved at {snap}"
                    )));
                    app.notify("ok", "Database restored safely with recovery snapshot.");
                }
                Err(e) => app.notify("err", e),
            }
        });
    };

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"Settings, Localization & Backup"</h1>
                    <p class="screen-subtitle">"Switch workspace language (English / Bahasa Indonesia), configure optional AI provider bindings, verify SQLite integrity, and run verified backups."</p>
                </div>
            </header>

            <div class="split-even">
                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Interface Language (EN / ID)"</h2>
                    <div class="row">
                        <button type="button" class=move || if app.lang.get() == Lang::En { "btn btn-primary" } else { "btn" } on:click=move |_| app.set_lang(Lang::En)>"English (Default)"</button>
                        <button type="button" class=move || if app.lang.get() == Lang::Id { "btn btn-primary" } else { "btn" } on:click=move |_| app.set_lang(Lang::Id)>"Bahasa Indonesia"</button>
                    </div>

                    <h2 class="section-title" style="margin:8px 0 0">"Local SQLite Backup & Validated Restore"</h2>
                    <div class="row">
                        <button type="button" class="btn btn-primary" on:click=run_backup>"Create Verified Backup"</button>
                    </div>
                    <div class="row">
                        <input class="input mono" style="flex:1 1 200px" placeholder="axiom-backup-YYYYMMDDTHHMMSSZ.db" prop:value=move || restore_path.get() on:input=move |ev| restore_path.set(event_target_value(&ev)) />
                        <button type="button" class="btn" on:click=run_restore>"Restore (with Pre-Restore Snapshot)"</button>
                    </div>
                    {move || backup_msg.get().map(|m| view! { <div class="notice-banner">{m}</div> })}
                </section>

                <section class="panel stack">
                    <h2 class="section-title" style="margin:0">"Runtime Diagnostics"</h2>
                    {move || health.get().map(|h| view! {
                        <div class="table-wrap">
                            <table class="data-table">
                                <tbody>
                                    <tr><th>"Bind Address"</th><td class="mono">{h.get("bind_addr").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td></tr>
                                    <tr><th>"Host OS / Arch"</th><td class="mono">{h.get("host_os_arch").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td></tr>
                                    <tr><th>"Go Runtime"</th><td class="mono">{h.get("go_version").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td></tr>
                                    <tr><th>"SQLite Integrity"</th><td><span class="tag tag-ok">{h.get("sqlite_status").and_then(|v| v.as_str()).unwrap_or("").to_string()}</span></td></tr>
                                    <tr><th>"Vault Key Source"</th><td class="mono">{h.get("vault_backend").and_then(|v| v.as_str()).unwrap_or("").to_string()}</td></tr>
                                </tbody>
                            </table>
                        </div>
                    })}
                </section>
            </div>

            <section class="panel stack">
                <h2 class="section-title" style="margin:0">"AI Provider Configuration (Bind to Developer Vault Secrets)"</h2>
                <div class="table-wrap">
                    <table class="data-table">
                        <thead><tr><th>"Provider"</th><th>"Base URL"</th><th>"Default Model"</th><th>"Vault Key Name"</th><th>"Save"</th></tr></thead>
                        <tbody>
                            {move || providers.get().into_iter().map(|p| {
                                let pid = p.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                let nm = p.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                let url_sig = RwSignal::new(p.get("base_url").and_then(|v| v.as_str()).unwrap_or("").to_string());
                                let mod_sig = RwSignal::new(p.get("default_model").and_then(|v| v.as_str()).unwrap_or("").to_string());
                                let vk_sig = RwSignal::new(p.get("vault_key_name").and_then(|v| v.as_str()).unwrap_or("").to_string());
                                let models_arr = p.get("models").cloned().unwrap_or(serde_json::json!([]));
                                let pricing_obj = p.get("pricing").cloned().unwrap_or(serde_json::json!({}));
                                view! {
                                    <tr>
                                        <td><strong>{nm}</strong></td>
                                        <td><input class="input mono" prop:value=move || url_sig.get() on:input=move |ev| url_sig.set(event_target_value(&ev)) /></td>
                                        <td><input class="input mono" prop:value=move || mod_sig.get() on:input=move |ev| mod_sig.set(event_target_value(&ev)) /></td>
                                        <td><input class="input mono" placeholder="OPENAI_API_KEY" prop:value=move || vk_sig.get() on:input=move |ev| vk_sig.set(event_target_value(&ev)) /></td>
                                        <td>
                                            <button type="button" class="btn btn-sm" on:click=move |_| {
                                                let csrf = app.csrf_token.get_untracked();
                                                let id = pid.clone();
                                                let body = serde_json::json!({
                                                    "base_url": url_sig.get_untracked(),
                                                    "default_model": mod_sig.get_untracked(),
                                                    "vault_key_name": vk_sig.get_untracked(),
                                                    "models": models_arr.clone(),
                                                    "pricing": pricing_obj.clone(),
                                                    "enabled": true
                                                });
                                                spawn_local(async move {
                                                    match api_put::<Value, Value>(&format!("/api/v1/ai/providers/{id}"), &csrf, &body).await {
                                                        Ok(_) => { app.notify("ok", "AI provider configuration updated."); load_settings(); }
                                                        Err(e) => app.notify("err", e),
                                                    }
                                                });
                                            }>"Update"</button>
                                        </td>
                                    </tr>
                                }
                            }).collect_view()}
                        </tbody>
                    </table>
                </div>
            </section>
        </div>
    }
}
