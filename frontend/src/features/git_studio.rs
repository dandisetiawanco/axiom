use leptos::prelude::*;
use serde_json::Value;
use wasm_bindgen_futures::spawn_local;

use crate::services::api::{api_get, api_post};
use crate::state::{event_target_value, AppState, Route};

#[component]
pub fn GitScreen() -> impl IntoView {
    let app = expect_context::<AppState>();
    let projects = RwSignal::new(Vec::<Value>::new());
    let active_project = RwSignal::new(String::new());
    let overview = RwSignal::new(Option::<Value>::None);
    let diff_text = RwSignal::new(String::new());
    let staged_mode = RwSignal::new(false);
    let commit_msg = RwSignal::new(String::new());
    let err_msg = RwSignal::new(Option::<String>::None);

    let load_repo = move |pid: String, staged: bool| {
        if pid.is_empty() {
            return;
        }
        err_msg.set(None);
        spawn_local(async move {
            match api_get::<Value>(&format!("/api/v1/git/{pid}/overview")).await {
                Ok(v) => overview.set(Some(v)),
                Err(e) => err_msg.set(Some(e)),
            }
            if let Ok(d) =
                api_get::<Value>(&format!("/api/v1/git/{pid}/diff?staged={staged}")).await
            {
                diff_text.set(
                    d.get("diff")
                        .and_then(|x| x.as_str())
                        .unwrap_or("")
                        .to_string(),
                );
            }
        });
    };

    spawn_local(async move {
        if let Ok(v) = api_get::<Value>("/api/v1/projects").await {
            let list = v
                .get("projects")
                .and_then(|x| x.as_array())
                .cloned()
                .unwrap_or_default();
            if let Some(first_id) = list
                .first()
                .and_then(|p| p.get("id"))
                .and_then(|v| v.as_str())
            {
                active_project.set(first_id.to_string());
            }
            projects.set(list);
        }
    });

    Effect::new(move |_| {
        load_repo(active_project.get(), staged_mode.get());
    });

    let do_commit = move |_| {
        let pid = active_project.get_untracked();
        let msg = commit_msg.get_untracked();
        let csrf = app.csrf_token.get_untracked();
        spawn_local(async move {
            match api_post::<Value, Value>(
                &format!("/api/v1/git/{pid}/commit"),
                &csrf,
                &serde_json::json!({"message": msg}),
            )
            .await
            {
                Ok(_) => {
                    commit_msg.set(String::new());
                    app.notify(
                        "ok",
                        "Created local Git commit (never pushed automatically).",
                    );
                    load_repo(pid, staged_mode.get_untracked());
                }
                Err(e) => app.notify("err", e),
            }
        });
    };

    view! {
        <div class="stack view-enter">
            <header class="screen-header">
                <div>
                    <h1 class="screen-title">"Git Workspace"</h1>
                    <p class="screen-subtitle">"Safe local Git inspection and staging via structured argument arrays (no shell interpolation, no destructive resets, no automatic pushes)."</p>
                </div>
                <div class="row">
                    <select class="select" style="min-width:200px" aria-label="Select Project Repository" prop:value=move || active_project.get() on:change=move |ev| active_project.set(event_target_value(&ev))>
                        {move || projects.get().into_iter().map(|p| {
                            let id = p.get("id").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            let nm = p.get("name").and_then(|v| v.as_str()).unwrap_or("").to_string();
                            view! { <option value=id>{nm}</option> }
                        }).collect_view()}
                    </select>
                    <button type="button" class="btn" on:click=move |_| load_repo(active_project.get_untracked(), staged_mode.get_untracked())>"Refresh"</button>
                </div>
            </header>

            {move || {
                if projects.get().is_empty() {
                    return view! {
                        <div class="panel state-box">
                            <strong>"No repositories registered yet"</strong>
                            <span style="color:var(--ink-secondary)">"Register an authorized local project folder in Project Intelligence first to inspect its Git repository here."</span>
                            <button type="button" class="btn btn-primary" on:click=move |_| app.navigate(Route::Projects)>"Open Project Intelligence"</button>
                        </div>
                    }.into_any();
                }
                if let Some(e) = err_msg.get() {
                    return view! { <div class="state-box error" role="alert"><strong>"Git error"</strong><span>{e}</span></div> }.into_any();
                }
                let Some(ov) = overview.get() else {
                    return view! { <div class="state-box">"Inspecting local repository..."</div> }.into_any();
                };
                if !ov.get("is_git_repo").and_then(|v| v.as_bool()).unwrap_or(false) {
                    return view! { <div class="panel state-box"><strong>"Not a Git repository"</strong><span>"The selected folder does not contain a .git worktree."</span></div> }.into_any();
                }

                let branch = ov.get("current_branch").and_then(|v| v.as_str()).unwrap_or("HEAD").to_string();
                let status_list = ov.get("status").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                let branches = ov.get("branches").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                let commits = ov.get("commits").and_then(|v| v.as_array()).cloned().unwrap_or_default();
                let remotes = ov.get("remotes").and_then(|v| v.as_array()).cloned().unwrap_or_default();

                view! {
                    <div class="stack">
                        <div class="telemetry-strip">
                            <div class="telemetry-cell"><span class="telemetry-label">"Current Branch"</span><span class="telemetry-value mono">{branch}</span></div>
                            <div class="telemetry-cell"><span class="telemetry-label">"Changed Files"</span><span class="telemetry-value">{status_list.len()}</span></div>
                            <div class="telemetry-cell"><span class="telemetry-label">"Local Branches"</span><span class="telemetry-value">{branches.len()}</span></div>
                            <div class="telemetry-cell"><span class="telemetry-label">"Remotes (Sanitized)"</span><span class="telemetry-value">{remotes.len()}</span></div>
                        </div>

                        <div class="split-pane">
                            <div class="stack">
                                <section class="panel stack">
                                    <h2 class="section-title" style="margin:0">"Working Tree & Staging"</h2>
                                    {if status_list.is_empty() {
                                        view! { <p style="font-size:0.84rem;color:var(--ink-muted);margin:0">"Working tree is clean."</p> }.into_any()
                                    } else {
                                        view! {
                                            <div class="stack" style="gap:6px;max-height:280px;overflow-y:auto">
                                                {status_list.into_iter().map(|s| {
                                                    let path = s.get("path").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                    let ix = s.get("index_status").and_then(|v| v.as_str()).unwrap_or(" ").to_string();
                                                    let wk = s.get("work_status").and_then(|v| v.as_str()).unwrap_or(" ").to_string();
                                                    let is_staged = ix != " " && ix != "?";
                                                    let path_act = path.clone();
                                                    view! {
                                                        <div class="row-between" style="padding:6px 8px;border:1px solid var(--border-subtle);border-radius:8px;font-size:0.8rem">
                                                            <span class="mono">{format!("[{ix}{wk}] {path}")}</span>
                                                            <button type="button" class="btn btn-sm" on:click=move |_| {
                                                                let pid = active_project.get_untracked();
                                                                let csrf = app.csrf_token.get_untracked();
                                                                let ep = if is_staged { "unstage" } else { "stage" };
                                                                let p = path_act.clone();
                                                                spawn_local(async move {
                                                                    if api_post::<Value, Value>(&format!("/api/v1/git/{pid}/{ep}"), &csrf, &serde_json::json!({"paths":[p]})).await.is_ok() {
                                                                        load_repo(pid, staged_mode.get_untracked());
                                                                    }
                                                                });
                                                            }>{if is_staged { "Unstage" } else { "Stage" }}</button>
                                                        </div>
                                                    }
                                                }).collect_view()}
                                            </div>
                                        }.into_any()
                                    }}
                                    <div class="row">
                                        <input class="input" style="flex:1 1 160px" type="text" placeholder="Commit message..." prop:value=move || commit_msg.get() on:input=move |ev| commit_msg.set(event_target_value(&ev)) />
                                        <button type="button" class="btn btn-primary" on:click=do_commit>"Commit Staged"</button>
                                    </div>
                                </section>

                                <section class="panel stack">
                                    <h3 class="section-title" style="margin:0">"Recent Commits"</h3>
                                    <div class="table-wrap" style="max-height:240px;overflow-y:auto">
                                        <table class="data-table">
                                            <thead><tr><th>"Hash"</th><th>"Subject"</th></tr></thead>
                                            <tbody>
                                                {commits.into_iter().take(12).map(|c| {
                                                    let h = c.get("hash").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                    let subj = c.get("subject").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                    view! { <tr><td class="mono">{h}</td><td>{subj}</td></tr> }
                                                }).collect_view()}
                                            </tbody>
                                        </table>
                                    </div>
                                </section>
                            </div>

                            <section class="panel stack">
                                <div class="row-between">
                                    <h2 class="section-title" style="margin:0">"Diff Inspector"</h2>
                                    <div class="row">
                                        <button type="button" class=move || if !staged_mode.get() { "btn btn-sm btn-primary" } else { "btn btn-sm" } on:click=move |_| staged_mode.set(false)>"Working Tree"</button>
                                        <button type="button" class=move || if staged_mode.get() { "btn btn-sm btn-primary" } else { "btn btn-sm" } on:click=move |_| staged_mode.set(true)>"Staged Diff"</button>
                                    </div>
                                </div>
                                <div class="code-viewer" style="min-height:360px">
                                    {move || {
                                        let d = diff_text.get();
                                        if d.trim().is_empty() {
                                            view! { <span style="color:var(--ink-muted)">"No diff output for the selected view."</span> }.into_any()
                                        } else {
                                            d.lines().map(|line| {
                                                let s = line.to_string();
                                                let cls = if s.starts_with('+') && !s.starts_with("+++") {
                                                    "diff-line-add"
                                                } else if s.starts_with('-') && !s.starts_with("---") {
                                                    "diff-line-del"
                                                } else {
                                                    "diff-line-ctx"
                                                };
                                                view! { <span class=cls>{s}</span> }
                                            }).collect_view().into_any()
                                        }
                                    }}
                                </div>
                            </section>
                        </div>
                    </div>
                }.into_any()
            }}
        </div>
    }
}
