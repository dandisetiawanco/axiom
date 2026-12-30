use axiom_core::graph::{compute_layered_layout, GraphEdgeInput, GraphNodeInput};
use axiom_core::text_tools::fuzzy_score;
use leptos::prelude::*;
use serde::{Deserialize, Serialize};

use crate::glass::update_glass_highlight;
use crate::state::{event_target_value, AppState, Route};

#[component]
pub fn AxiomLogo(#[prop(default = 28)] size: u32) -> impl IntoView {
    view! {
        <svg
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 64 64"
            width=size
            height=size
            aria-hidden="true"
            style="flex-shrink:0"
        >
            <defs>
                <linearGradient id="ax-mark-bg" x1="0" y1="0" x2="1" y2="1">
                    <stop offset="0%" stop-color="#FFFFFF"/>
                    <stop offset="100%" stop-color="#EAF3FF"/>
                </linearGradient>
                <linearGradient id="ax-mark-blue" x1="0" y1="0" x2="1" y2="1">
                    <stop offset="0%" stop-color="#0866FF"/>
                    <stop offset="100%" stop-color="#0054D1"/>
                </linearGradient>
            </defs>
            <rect x="2" y="2" width="60" height="60" rx="15" fill="url(#ax-mark-bg)" stroke="#BFDBFE" stroke-width="2"/>
            <path d="M32 12 L50 47 L42 47 L32 27.5 L22 47 L14 47 Z" fill="url(#ax-mark-blue)"/>
            <path d="M32 12 L41 29.5 L32 25 L23 29.5 Z" fill="#D9F7FF" opacity="0.86"/>
            <path d="M23.5 39 L40.5 39 L43 44 L21 44 Z" fill="#0054D1"/>
            <circle cx="32" cy="24" r="3" fill="#FFFFFF"/>
        </svg>
    }
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct TopoNodeData {
    pub id: String,
    pub label: String,
    pub kind: String,
    pub status: String,
    pub layer: usize,
    #[serde(default)]
    pub meta: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct TopoEdgeData {
    pub from: String,
    pub to: String,
    #[serde(default)]
    pub label: String,
}

#[component]
pub fn TopologyCanvas(
    nodes: Signal<Vec<TopoNodeData>>,
    edges: Signal<Vec<TopoEdgeData>>,
    title: &'static str,
) -> impl IntoView {
    let app = expect_context::<AppState>();
    let zoom = RwSignal::new(1.0_f64);
    let pan_x = RwSignal::new(0.0_f64);
    let pan_y = RwSignal::new(0.0_f64);
    let dragging = RwSignal::new(false);
    let last_pt = RwSignal::new((0.0_f64, 0.0_f64));
    let selected_id = RwSignal::new(Option::<String>::None);

    let layout = Memo::new(move |_| {
        let ns: Vec<GraphNodeInput> = nodes
            .get()
            .into_iter()
            .map(|n| GraphNodeInput {
                id: n.id,
                label: n.label,
                kind: n.kind,
                status: n.status,
                layer: n.layer,
            })
            .collect();
        let es: Vec<GraphEdgeInput> = edges
            .get()
            .into_iter()
            .map(|e| GraphEdgeInput {
                from: e.from,
                to: e.to,
                label: e.label,
            })
            .collect();
        compute_layered_layout(&ns, &es)
    });

    let reset_view = move |_| {
        zoom.set(1.0);
        pan_x.set(0.0);
        pan_y.set(0.0);
    };

    view! {
        <section class="topology-frame glass-canvas glass-reactive" on:pointermove=update_glass_highlight aria-label=title>
            <div class="topology-bar">
                <div class="row">
                    <strong style="font-size:0.88rem">{title}</strong>
                    <span class="tag tag-neutral tabular">
                        {move || format!("{} nodes · {} links", nodes.get().len(), edges.get().len())}
                    </span>
                </div>
                <div class="row">
                    <button type="button" class="btn btn-sm" aria-label="Zoom out topology" on:click=move |_| zoom.update(|z| *z = (*z - 0.15).max(0.55))>"-"</button>
                    <span class="mono" style="font-size:0.78rem;min-width:44px;text-align:center">
                        {move || format!("{:.0}%", zoom.get() * 100.0)}
                    </span>
                    <button type="button" class="btn btn-sm" aria-label="Zoom in topology" on:click=move |_| zoom.update(|z| *z = (*z + 0.15).min(1.8))>"+"</button>
                    <button type="button" class="btn btn-sm" on:click=reset_view>"Fit view"</button>
                </div>
            </div>
            <div
                class="topology-svg-wrap"
                on:pointerdown=move |ev| {
                    dragging.set(true);
                    last_pt.set((ev.client_x() as f64, ev.client_y() as f64));
                }
                on:pointermove=move |ev| {
                    if dragging.get() {
                        let (lx, ly) = last_pt.get();
                        let dx = ev.client_x() as f64 - lx;
                        let dy = ev.client_y() as f64 - ly;
                        pan_x.update(|x| *x += dx);
                        pan_y.update(|y| *y += dy);
                        last_pt.set((ev.client_x() as f64, ev.client_y() as f64));
                    }
                }
                on:pointerup=move |_| dragging.set(false)
                on:pointerleave=move |_| dragging.set(false)
            >
                {move || {
                    let lay = layout.get();
                    let sel = selected_id.get();
                    let all_nodes = nodes.get();
                    let vb = format!("0 0 {} {}", lay.width, lay.height);
                    let transform = format!(
                        "translate({:.1} {:.1}) scale({:.3})",
                        pan_x.get(),
                        pan_y.get(),
                        zoom.get()
                    );
                    view! {
                        <svg width="100%" height="100%" viewBox=vb role="graphics-document" aria-label=title>
                            <g transform=transform>
                                {lay.edges.iter().map(|e| {
                                    let is_rel = sel.as_deref().map(|s| s == e.from || s == e.to).unwrap_or(false);
                                    let stroke = if is_rel { "#0866FF" } else { "#CBD5E1" };
                                    let sw = if is_rel { "2.4" } else { "1.5" };
                                    let mx = (e.x1 + e.x2) / 2.0;
                                    let my = (e.y1 + e.y2) / 2.0;
                                    let d = format!(
                                        "M {:.1} {:.1} C {:.1} {:.1}, {:.1} {:.1}, {:.1} {:.1}",
                                        e.x1, e.y1, mx, e.y1, mx, e.y2, e.x2, e.y2
                                    );
                                    let lbl = e.label.clone();
                                    view! {
                                        <g>
                                            <path d=d fill="none" stroke=stroke stroke-width=sw />
                                            {if !lbl.is_empty() {
                                                let pill_w = (lbl.len() as f64 * 6.4 + 14.0).max(46.0);
                                                Some(view! {
                                                    <g>
                                                        <rect x=mx - pill_w / 2.0 y=my - 12.0 width=pill_w height="18" rx="6" fill="#FFFFFF" fill-opacity="0.92" stroke="#E2E8F0" stroke-width="0.8" />
                                                        <text x=mx y=my + 0.5 text-anchor="middle" font-size="9.5" fill="#475569" font-family="var(--font-mono)">{lbl}</text>
                                                    </g>
                                                })
                                            } else {
                                                None
                                            }}
                                        </g>
                                    }
                                }).collect_view()}

                                {lay.nodes.iter().map(|n| {
                                    let nid = n.id.clone();
                                    let nid_click = n.id.clone();
                                    let is_sel = sel.as_deref() == Some(n.id.as_str());
                                    let stroke = if is_sel { "#0866FF" } else { "#CBD5E1" };
                                    let fill = if is_sel { "#EAF3FF" } else { "#FFFFFF" };
                                    let dot_color = match n.status.as_str() {
                                        "healthy" | "connected" | "ready" => "#047857",
                                        "degraded" | "error" => "#B91C1C",
                                        _ => "#0866FF",
                                    };
                                    let meta = all_nodes.iter().find(|x| x.id == nid).map(|x| x.meta.clone()).unwrap_or_default();
                                    let title_for_insp = n.label.clone();
                                    let kind_for_insp = n.kind.clone();
                                    let status_for_insp = n.status.clone();
                                    let label_short: String = n.label.chars().take(21).collect();
                                    let kind_upper = n.kind.to_uppercase();
                                    view! {
                                        <g
                                            class="topo-node"
                                            style="cursor:pointer"
                                            tabindex="0"
                                            role="button"
                                            aria-label=format!("Inspect {} ({})", n.label, n.kind)
                                            on:click=move |_| {
                                                selected_id.set(Some(nid_click.clone()));
                                                app.inspect(
                                                    title_for_insp.clone(),
                                                    format!("Kind: {}\nStatus: {}\nDetail: {}", kind_for_insp, status_for_insp, meta),
                                                );
                                            }
                                        >
                                            <rect x=n.x y=n.y width=n.width height=n.height rx="11" fill=fill stroke=stroke stroke-width=if is_sel { "2" } else { "1.2" } />
                                            <circle cx=n.x + 15.0 cy=n.y + 21.0 r="4" fill=dot_color />
                                            <text x=n.x + 26.0 y=n.y + 25.0 font-size="11.5" font-weight="600" fill="#101828">{label_short}</text>
                                            <text x=n.x + 14.0 y=n.y + 46.0 font-size="10" fill="#475569" font-family="var(--font-mono)">{kind_upper}</text>
                                        </g>
                                    }
                                }).collect_view()}
                            </g>
                        </svg>
                    }
                }}
            </div>
        </section>
    }
}

#[component]
pub fn CommandPalette() -> impl IntoView {
    let app = expect_context::<AppState>();
    let query = RwSignal::new(String::new());

    let matches = Memo::new(move |_| {
        let q = query.get();
        let lang = app.lang.get();
        let mut items: Vec<(i32, Route)> = Route::all()
            .iter()
            .filter_map(|&r| {
                let candidate = format!("{} {} {}", r.label(lang), r.group(), r.slug());
                fuzzy_score(&q, &candidate).map(|score| (score, r))
            })
            .collect();
        items.sort_by_key(|a| std::cmp::Reverse(a.0));
        items
    });

    view! {
        <Show when=move || app.palette_open.get()>
            <div
                class="backdrop-scrim"
                role="dialog"
                aria-modal="true"
                aria-label="Global Command Palette"
                on:click=move |_| app.palette_open.set(false)
            >
                <div
                    class="palette-dialog glass-palette glass-reactive overlay-enter"
                    on:pointermove=update_glass_highlight
                    on:click=move |ev| ev.stop_propagation()
                >
                    <input
                        class="palette-input"
                        type="search"
                        placeholder="Jump to studio, tool, or action... (Esc to close)"
                        autofocus=true
                        prop:value=move || query.get()
                        on:input=move |ev| query.set(event_target_value(&ev))
                    />
                    <div class="palette-list">
                        {move || {
                            let list = matches.get();
                            let lang = app.lang.get();
                            if list.is_empty() {
                                view! {
                                    <div style="padding:16px;color:var(--ink-muted);font-size:0.86rem">
                                        "No matching studios found."
                                    </div>
                                }.into_any()
                            } else {
                                list.into_iter().map(|(_, r)| {
                                    view! {
                                        <button
                                            type="button"
                                            class="palette-item"
                                            on:click=move |_| {
                                                query.set(String::new());
                                                app.navigate(r);
                                            }
                                        >
                                            <span>
                                                <span class="mono" style="margin-right:8px;color:var(--accent-deep);font-weight:700">{r.short_code()}</span>
                                                {r.label(lang)}
                                            </span>
                                            <span class="tag tag-neutral">{r.group()}</span>
                                        </button>
                                    }
                                }).collect_view().into_any()
                            }
                        }}
                    </div>
                </div>
            </div>
        </Show>
    }
}
