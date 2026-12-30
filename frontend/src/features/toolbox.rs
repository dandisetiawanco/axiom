use axiom_core::{color, diff, encoding, json_yaml, text_tools, time_cron};
use leptos::prelude::*;

use crate::state::{copy_to_clipboard, event_target_value, AppState};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum ToolKind {
    JsonFormat,
    JsonDiff,
    Yaml,
    Base64,
    Url,
    Uuid,
    Hash,
    Timestamp,
    Regex,
    Jwt,
    Color,
    TextDiff,
    Markdown,
    HttpStatus,
    Cron,
    EnvValidate,
}

impl ToolKind {
    fn all() -> &'static [(ToolKind, &'static str)] {
        &[
            (ToolKind::JsonFormat, "JSON Format"),
            (ToolKind::JsonDiff, "JSON Diff"),
            (ToolKind::Yaml, "YAML"),
            (ToolKind::Base64, "Base64"),
            (ToolKind::Url, "URL Codec"),
            (ToolKind::Uuid, "UUID v4/v7"),
            (ToolKind::Hash, "Hashes"),
            (ToolKind::Timestamp, "Timestamp"),
            (ToolKind::Regex, "Regex Tester"),
            (ToolKind::Jwt, "JWT Inspector"),
            (ToolKind::Color, "Color & WCAG"),
            (ToolKind::TextDiff, "Text Diff"),
            (ToolKind::Markdown, "Markdown"),
            (ToolKind::HttpStatus, "HTTP Status"),
            (ToolKind::Cron, "Cron Helper"),
            (ToolKind::EnvValidate, ".env Validator"),
        ]
    }
}

fn pseudo_random_bytes<const N: usize>() -> [u8; N] {
    let mut out = [0u8; N];
    for b in &mut out {
        *b = (js_sys::Math::random() * 256.0) as u8;
    }
    out
}

#[component]
pub fn ToolboxScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let active = RwSignal::new(ToolKind::JsonFormat);

    // Tool reactive inputs
    let input_a = RwSignal::new(
        "{\"service\":\"axiom\",\"port\":8787,\"engine\":[\"go\",\"rust-wasm\"]}".to_string(),
    );
    let input_b = RwSignal::new(
        "{\"service\":\"axiom\",\"port\":8787,\"engine\":[\"go\",\"rust-wasm\",\"sqlite\"]}"
            .to_string(),
    );
    let secondary = RwSignal::new(String::new());
    let uuids = RwSignal::new(Vec::<String>::new());
    let fg_hex = RwSignal::new("#FFFFFF".to_string());
    let bg_hex = RwSignal::new("#0866FF".to_string());
    let status_q = RwSignal::new(String::new());

    let select_tool = move |t: ToolKind| {
        active.set(t);
        match t {
            ToolKind::JsonFormat => input_a.set("{\"service\":\"axiom\",\"port\":8787,\"local_only\":true}".into()),
            ToolKind::JsonDiff => {
                input_a.set("{\"port\":8787,\"mode\":\"read-only\"}".into());
                input_b.set("{\"port\":8787,\"mode\":\"read-write\",\"timeout\":10}".into());
            }
            ToolKind::Yaml => input_a.set("service: axiom\nport: 8787\nstorage:\n  engine: sqlite\n  wal: true".into()),
            ToolKind::Base64 => input_a.set("AXIOM Engineering Intelligence Studio".into()),
            ToolKind::Url => input_a.set("https://127.0.0.1:8787/api/v1/projects?q=rust wasm&limit=20".into()),
            ToolKind::Uuid => {
                let now_ms = js_sys::Date::now() as u64;
                uuids.set(vec![
                    format!("v7: {}", encoding::format_uuid_v7(now_ms, pseudo_random_bytes::<10>())),
                    format!("v4: {}", encoding::format_uuid_v4(pseudo_random_bytes::<16>())),
                ]);
            }
            ToolKind::Hash => {
                input_a.set("axiom-local-payload".into());
                secondary.set("optional-hmac-secret".into());
            }
            ToolKind::Timestamp => input_a.set(((js_sys::Date::now() as i64) / 1000).to_string()),
            ToolKind::Regex => {
                secondary.set(r"(\w+)=([0-9]+)".into());
                input_a.set("port=8787 workers=2 timeout=15".into());
            }
            ToolKind::Jwt => input_a.set("eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJheGlvbS1sb2NhbCIsInJvbGUiOiJlbmdpbmVlciJ9.signature_placeholder".into()),
            ToolKind::Color => {
                fg_hex.set("#FFFFFF".into());
                bg_hex.set("#0866FF".into());
            }
            ToolKind::TextDiff => {
                input_a.set("host = 127.0.0.1\nport = 8080\ncache = false".into());
                input_b.set("host = 127.0.0.1\nport = 8787\ncache = true".into());
            }
            ToolKind::Markdown => input_a.set("# AXIOM Notes\n\n- Built with **Rust** and `Leptos CSR`\n- All 16 tools execute **100% locally** in WebAssembly.".into()),
            ToolKind::HttpStatus => status_q.set(String::new()),
            ToolKind::Cron => input_a.set("*/15 9-17 * * 1-5".into()),
            ToolKind::EnvValidate => input_a.set("AXIOM_HOST=127.0.0.1\nAXIOM_PORT=8787\nOPENAI_API_KEY={{vault:OPENAI_API_KEY}}".into()),
        }
    };

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"Developer Toolbox (Rust / WebAssembly)"</h1>
                    <p class="screen-subtitle">"16 fast engineering utilities executed 100% locally inside your browser WebAssembly runtime. Zero input data leaves this machine."</p>
                </div>
                <span class="tag tag-ok">"100% Client-Side WASM"</span>
            </header>

            <div class="row" role="tablist" aria-label="Developer Utilities">
                {ToolKind::all().iter().map(|&(tool, label)| {
                    view! {
                        <button
                            type="button"
                            role="tab"
                            aria-selected=move || active.get() == tool
                            class=move || if active.get() == tool { "btn btn-sm btn-primary" } else { "btn btn-sm" }
                            on:click=move |_| select_tool(tool)
                        >{label}</button>
                    }
                }).collect_view()}
            </div>

            <section class="panel stack">
                {move || match active.get() {
                    ToolKind::JsonFormat => {
                        let pretty = json_yaml::format_json(&input_a.get(), 2);
                        let min = json_yaml::minify_json(&input_a.get());
                        view! {
                            <div class="split-even">
                                <div class="field-group">
                                    <label class="field-label" for="tb-json-in">"Input JSON"</label>
                                    <textarea id="tb-json-in" class="textarea mono" rows="10" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev))></textarea>
                                </div>
                                <div class="stack">
                                    <div class="row-between">
                                        <span class="field-label">"Formatted Output"</span>
                                        {pretty.as_ref().ok().map(|s| {
                                            let cp = s.clone();
                                            view! { <button type="button" class="btn btn-sm" on:click=move |_| { copy_to_clipboard(&cp); app.notify("ok", "Copied formatted JSON."); }>"Copy"</button> }
                                        })}
                                    </div>
                                    {match pretty {
                                        Ok(p) => view! {
                                            <div class="stack">
                                                <pre class="code-viewer">{p}</pre>
                                                <div class="mono" style="font-size:0.76rem;color:var(--ink-muted)">{format!("Minified: {}", min.unwrap_or_default())}</div>
                                            </div>
                                        }.into_any(),
                                        Err(e) => view! { <div class="state-box error">{e}</div> }.into_any(),
                                    }}
                                </div>
                            </div>
                        }.into_any()
                    }
                    ToolKind::JsonDiff => {
                        let res = json_yaml::diff_json(&input_a.get(), &input_b.get());
                        view! {
                            <div class="stack">
                                <div class="split-even">
                                    <div class="field-group">
                                        <label class="field-label" for="tb-jd-a">"Before JSON"</label>
                                        <textarea id="tb-jd-a" class="textarea mono" rows="7" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev))></textarea>
                                    </div>
                                    <div class="field-group">
                                        <label class="field-label" for="tb-jd-b">"After JSON"</label>
                                        <textarea id="tb-jd-b" class="textarea mono" rows="7" prop:value=move || input_b.get() on:input=move |ev| input_b.set(event_target_value(&ev))></textarea>
                                    </div>
                                </div>
                                {match res {
                                    Ok(diffs) if diffs.is_empty() => view! { <div class="notice-banner">"JSON documents are structurally identical."</div> }.into_any(),
                                    Ok(diffs) => view! {
                                        <div class="table-wrap">
                                            <table class="data-table">
                                                <thead><tr><th>"Path"</th><th>"Change"</th><th>"Before"</th><th>"After"</th></tr></thead>
                                                <tbody>
                                                    {diffs.into_iter().map(|d| view! {
                                                        <tr>
                                                            <td class="mono">{d.path}</td>
                                                            <td><span class="tag tag-info">{d.kind}</span></td>
                                                            <td class="mono">{d.before.unwrap_or_default()}</td>
                                                            <td class="mono">{d.after.unwrap_or_default()}</td>
                                                        </tr>
                                                    }).collect_view()}
                                                </tbody>
                                            </table>
                                        </div>
                                    }.into_any(),
                                    Err(e) => view! { <div class="state-box error">{e}</div> }.into_any(),
                                }}
                            </div>
                        }.into_any()
                    }
                    ToolKind::Yaml => {
                        let as_json = json_yaml::yaml_to_json(&input_a.get());
                        let formatted = json_yaml::format_yaml(&input_a.get());
                        view! {
                            <div class="split-even">
                                <div class="field-group">
                                    <label class="field-label" for="tb-yaml">"YAML Input"</label>
                                    <textarea id="tb-yaml" class="textarea mono" rows="9" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev))></textarea>
                                </div>
                                <div class="stack">
                                    <span class="field-label">"Converted JSON & Canonical YAML"</span>
                                    {match (as_json, formatted) {
                                        (Ok(j), Ok(y)) => view! {
                                            <div class="stack">
                                                <pre class="code-viewer">{j}</pre>
                                                <pre class="code-viewer">{y}</pre>
                                            </div>
                                        }.into_any(),
                                        (Err(e), _) | (_, Err(e)) => view! { <div class="state-box error">{e}</div> }.into_any(),
                                    }}
                                </div>
                            </div>
                        }.into_any()
                    }
                    ToolKind::Base64 => {
                        let raw = input_a.get();
                        let encoded = encoding::base64_encode(&raw);
                        let decoded = encoding::base64_decode(&raw);
                        view! {
                            <div class="stack">
                                <textarea class="textarea mono" rows="4" aria-label="Base64 Input" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev))></textarea>
                                <div class="split-even">
                                    <div class="stack"><span class="field-label">"Encoded (Base64)"</span><pre class="code-viewer">{encoded}</pre></div>
                                    <div class="stack">
                                        <span class="field-label">"Decoded (UTF-8)"</span>
                                        <pre class="code-viewer">{decoded.unwrap_or_else(|e| format!("Not valid Base64: {e}"))}</pre>
                                    </div>
                                </div>
                            </div>
                        }.into_any()
                    }
                    ToolKind::Url => {
                        let raw = input_a.get();
                        view! {
                            <div class="stack">
                                <textarea class="textarea mono" rows="3" aria-label="URL Input" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev))></textarea>
                                <div class="split-even">
                                    <div class="stack"><span class="field-label">"Percent-Encoded"</span><pre class="code-viewer">{encoding::url_encode(&raw)}</pre></div>
                                    <div class="stack"><span class="field-label">"Decoded"</span><pre class="code-viewer">{encoding::url_decode(&raw).unwrap_or_else(|e| e)}</pre></div>
                                </div>
                            </div>
                        }.into_any()
                    }
                    ToolKind::Uuid => view! {
                        <div class="stack">
                            <div class="row">
                                <button type="button" class="btn btn-primary" on:click=move |_| {
                                    let now_ms = js_sys::Date::now() as u64;
                                    let mut batch = Vec::new();
                                    for i in 0..5u64 {
                                        batch.push(format!("v7: {}", encoding::format_uuid_v7(now_ms + i, pseudo_random_bytes::<10>())));
                                    }
                                    for _ in 0..5 {
                                        batch.push(format!("v4: {}", encoding::format_uuid_v4(pseudo_random_bytes::<16>())));
                                    }
                                    uuids.set(batch);
                                }>"Generate 10 UUIDs (v7 + v4)"</button>
                            </div>
                            <pre class="code-viewer">{move || uuids.get().join("\n")}</pre>
                        </div>
                    }.into_any(),
                    ToolKind::Hash => {
                        let key = secondary.get();
                        let h = encoding::compute_hashes(&input_a.get(), Some(key.as_str()));
                        view! {
                            <div class="stack">
                                <div class="split-even">
                                    <div class="field-group">
                                        <label class="field-label" for="tb-hash-in">"Input Text"</label>
                                        <textarea id="tb-hash-in" class="textarea mono" rows="4" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev))></textarea>
                                    </div>
                                    <div class="field-group">
                                        <label class="field-label" for="tb-hmac-k">"HMAC-SHA256 Key (optional)"</label>
                                        <input id="tb-hmac-k" class="input mono" type="text" prop:value=move || secondary.get() on:input=move |ev| secondary.set(event_target_value(&ev)) />
                                    </div>
                                </div>
                                <div class="table-wrap">
                                    <table class="data-table">
                                        <tbody>
                                            <tr><th>"SHA-256"</th><td class="mono">{h.sha256}</td></tr>
                                            <tr><th>"SHA-512"</th><td class="mono" style="word-break:break-all">{h.sha512}</td></tr>
                                            <tr><th>"HMAC-SHA256"</th><td class="mono">{h.hmac_sha256.unwrap_or_else(|| "Enter key above".into())}</td></tr>
                                        </tbody>
                                    </table>
                                </div>
                            </div>
                        }.into_any()
                    }
                    ToolKind::Timestamp => {
                        let res = time_cron::parse_timestamp_input(&input_a.get());
                        view! {
                            <div class="stack">
                                <div class="row">
                                    <input class="input mono" style="max-width:340px" aria-label="Unix or ISO-8601 timestamp" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev)) />
                                    <button type="button" class="btn" on:click=move |_| input_a.set(((js_sys::Date::now() as i64) / 1000).to_string())>"Use Current UTC"</button>
                                </div>
                                {match res {
                                    Ok(t) => view! {
                                        <div class="table-wrap">
                                            <table class="data-table">
                                                <tbody>
                                                    <tr><th>"ISO-8601 UTC"</th><td class="mono">{t.iso8601_utc}</td></tr>
                                                    <tr><th>"Unix Seconds"</th><td class="mono">{t.unix_seconds}</td></tr>
                                                    <tr><th>"Unix Milliseconds"</th><td class="mono">{t.unix_millis}</td></tr>
                                                    <tr><th>"Weekday"</th><td>{t.weekday}</td></tr>
                                                </tbody>
                                            </table>
                                        </div>
                                    }.into_any(),
                                    Err(e) => view! { <div class="state-box error">{e}</div> }.into_any(),
                                }}
                            </div>
                        }.into_any()
                    }
                    ToolKind::Regex => {
                        let res = text_tools::test_regex(&secondary.get(), &input_a.get(), false, true);
                        view! {
                            <div class="stack">
                                <div class="field-group">
                                    <label class="field-label" for="tb-re-pat">"Regular Expression Pattern"</label>
                                    <input id="tb-re-pat" class="input mono" prop:value=move || secondary.get() on:input=move |ev| secondary.set(event_target_value(&ev)) />
                                </div>
                                <div class="field-group">
                                    <label class="field-label" for="tb-re-txt">"Test String"</label>
                                    <textarea id="tb-re-txt" class="textarea mono" rows="4" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev))></textarea>
                                </div>
                                {match res {
                                    Ok(ms) => view! {
                                        <div class="table-wrap">
                                            <table class="data-table">
                                                <thead><tr><th>"Match"</th><th>"Range"</th><th>"Capture Groups"</th></tr></thead>
                                                <tbody>
                                                    {ms.into_iter().map(|m| view! {
                                                        <tr><td class="mono">{m.matched}</td><td class="tabular">{format!("{}..{}", m.start, m.end)}</td><td class="mono">{m.groups.join(" | ")}</td></tr>
                                                    }).collect_view()}
                                                </tbody>
                                            </table>
                                        </div>
                                    }.into_any(),
                                    Err(e) => view! { <div class="state-box error">{e}</div> }.into_any(),
                                }}
                            </div>
                        }.into_any()
                    }
                    ToolKind::Jwt => {
                        let res = encoding::inspect_jwt(&input_a.get());
                        view! {
                            <div class="stack">
                                <div class="notice-banner warn">
                                    <strong>"Security Notice: "</strong>"JWT Inspector decodes Base64URL segments locally only. Signature verification is NOT performed here."
                                </div>
                                <textarea class="textarea mono" rows="3" aria-label="JWT Token" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev))></textarea>
                                {match res {
                                    Ok(j) => view! {
                                        <div class="split-even">
                                            <div class="stack"><span class="field-label">{format!("Header (alg: {})", j.algorithm)}</span><pre class="code-viewer">{j.header_json}</pre></div>
                                            <div class="stack"><span class="field-label">"Payload Claims (Unverified)"</span><pre class="code-viewer">{j.payload_json}</pre></div>
                                        </div>
                                    }.into_any(),
                                    Err(e) => view! { <div class="state-box error">{e}</div> }.into_any(),
                                }}
                            </div>
                        }.into_any()
                    }
                    ToolKind::Color => {
                        let conv = color::convert_hex_color(&bg_hex.get());
                        let contrast = color::wcag_contrast(&fg_hex.get(), &bg_hex.get());
                        view! {
                            <div class="stack">
                                <div class="row">
                                    <div class="field-group"><label class="field-label" for="tb-fg">"Foreground HEX"</label><input id="tb-fg" class="input mono" prop:value=move || fg_hex.get() on:input=move |ev| fg_hex.set(event_target_value(&ev)) /></div>
                                    <div class="field-group"><label class="field-label" for="tb-bg">"Background HEX"</label><input id="tb-bg" class="input mono" prop:value=move || bg_hex.get() on:input=move |ev| bg_hex.set(event_target_value(&ev)) /></div>
                                </div>
                                <div style=format!("padding:18px;border-radius:12px;border:1px solid var(--border-subtle);color:{};background:{}", fg_hex.get(), bg_hex.get())>
                                    <strong>"Live WCAG Contrast Sample · AXIOM Precision Type"</strong>
                                </div>
                                {match (conv, contrast) {
                                    (Ok(c), Ok(cr)) => view! {
                                        <div class="table-wrap">
                                            <table class="data-table">
                                                <tbody>
                                                    <tr><th>"Contrast Ratio"</th><td class="mono"><strong>{format!("{:.2}:1", cr.ratio)}</strong>" · Normal AA: "{if cr.normal_aa { "PASS" } else { "FAIL" }}" · Large AA: "{if cr.large_aa { "PASS" } else { "FAIL" }}" · AAA: "{if cr.normal_aaa { "PASS" } else { "FAIL" }}</td></tr>
                                                    <tr><th>"RGB"</th><td class="mono">{c.rgb}</td></tr>
                                                    <tr><th>"HSL"</th><td class="mono">{c.hsl}</td></tr>
                                                    <tr><th>"OKLCH"</th><td class="mono">{c.oklch}</td></tr>
                                                </tbody>
                                            </table>
                                        </div>
                                    }.into_any(),
                                    (Err(e), _) | (_, Err(e)) => view! { <div class="state-box error">{e}</div> }.into_any(),
                                }}
                            </div>
                        }.into_any()
                    }
                    ToolKind::TextDiff => {
                        let d = diff::compute_text_diff(&input_a.get(), &input_b.get());
                        view! {
                            <div class="stack">
                                <div class="split-even">
                                    <textarea class="textarea mono" rows="6" aria-label="Before Text" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev))></textarea>
                                    <textarea class="textarea mono" rows="6" aria-label="After Text" prop:value=move || input_b.get() on:input=move |ev| input_b.set(event_target_value(&ev))></textarea>
                                </div>
                                <div class="row">
                                    <span class="tag tag-ok">{format!("+{} added", d.additions)}</span>
                                    <span class="tag tag-err">{format!("-{} removed", d.deletions)}</span>
                                    <span class="tag tag-neutral">{format!("{} unchanged", d.unchanged)}</span>
                                </div>
                                <div class="code-viewer">
                                    {d.lines.into_iter().map(|l| {
                                        let (cls, pfx) = match l.kind.as_str() {
                                            "added" => ("diff-line-add", "+ "),
                                            "removed" => ("diff-line-del", "- "),
                                            _ => ("diff-line-ctx", "  "),
                                        };
                                        view! { <span class=cls>{format!("{pfx}{}", l.text)}</span> }
                                    }).collect_view()}
                                </div>
                            </div>
                        }.into_any()
                    }
                    ToolKind::Markdown => {
                        let rendered = text_tools::render_safe_markdown(&input_a.get());
                        view! {
                            <div class="split-even">
                                <textarea class="textarea mono" rows="10" aria-label="Markdown Source" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev))></textarea>
                                <div class="reading-surface" style="padding:14px" inner_html=rendered></div>
                            </div>
                        }.into_any()
                    }
                    ToolKind::HttpStatus => {
                        let q = status_q.get().to_ascii_lowercase();
                        let list: Vec<_> = text_tools::http_status_catalog()
                            .into_iter()
                            .filter(|s| q.is_empty() || s.code.to_string().contains(&q) || s.label.to_ascii_lowercase().contains(&q) || s.summary.to_ascii_lowercase().contains(&q))
                            .collect();
                        view! {
                            <div class="stack">
                                <input class="input" type="search" placeholder="Filter by status code (e.g. 429, timeout, redirect)..." prop:value=move || status_q.get() on:input=move |ev| status_q.set(event_target_value(&ev)) />
                                <div class="table-wrap" style="max-height:360px;overflow-y:auto">
                                    <table class="data-table">
                                        <thead><tr><th>"Code"</th><th>"Name"</th><th>"Category"</th><th>"Meaning"</th></tr></thead>
                                        <tbody>
                                            {list.into_iter().map(|s| view! {
                                                <tr><td class="mono"><strong>{s.code}</strong></td><td>{s.label}</td><td><span class="tag tag-neutral">{s.category}</span></td><td>{s.summary}</td></tr>
                                            }).collect_view()}
                                        </tbody>
                                    </table>
                                </div>
                            </div>
                        }.into_any()
                    }
                    ToolKind::Cron => {
                        let now_sec = (js_sys::Date::now() as i64) / 1000;
                        let res = time_cron::explain_cron(&input_a.get(), now_sec);
                        view! {
                            <div class="stack">
                                <input class="input mono" style="max-width:320px" aria-label="5-field Cron Expression" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev)) />
                                {match res {
                                    Ok(c) => view! {
                                        <div class="stack">
                                            <div class="notice-banner">{c.description}</div>
                                            <pre class="code-viewer">{format!("Next 5 scheduled UTC runs:\n{}", c.next_runs_utc.join("\n"))}</pre>
                                        </div>
                                    }.into_any(),
                                    Err(e) => view! { <div class="state-box error">{e}</div> }.into_any(),
                                }}
                            </div>
                        }.into_any()
                    }
                    ToolKind::EnvValidate => {
                        let res = encoding::validate_env_file(&input_a.get());
                        view! {
                            <div class="stack">
                                <textarea class="textarea mono" rows="7" aria-label=".env Content" prop:value=move || input_a.get() on:input=move |ev| input_a.set(event_target_value(&ev))></textarea>
                                <div class="row">
                                    <span class="tag tag-info">{format!("{} keys parsed", res.valid_count)}</span>
                                    <span class=if res.issues.is_empty() { "tag tag-ok" } else { "tag tag-warn" }>{format!("{} issues", res.issues.len())}</span>
                                </div>
                                {if !res.issues.is_empty() {
                                    Some(view! {
                                        <div class="table-wrap">
                                            <table class="data-table">
                                                <thead><tr><th>"Line"</th><th>"Severity"</th><th>"Key"</th><th>"Message"</th></tr></thead>
                                                <tbody>
                                                    {res.issues.into_iter().map(|i| {
                                                        let sev_cls = if i.severity == "error" { "tag tag-err" } else { "tag tag-warn" };
                                                        view! {
                                                            <tr><td class="tabular">{i.line}</td><td><span class=sev_cls>{i.severity}</span></td><td class="mono">{i.key}</td><td>{i.message}</td></tr>
                                                        }
                                                    }).collect_view()}
                                                </tbody>
                                            </table>
                                        </div>
                                    })
                                } else {
                                    None
                                }}
                            </div>
                        }.into_any()
                    }
                }}
            </section>
        </div>
    }
}
