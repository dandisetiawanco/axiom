use wasm_bindgen::JsCast;
use web_sys::{HtmlElement, PointerEvent};

/// Updates pointer-aware directional specular highlight coordinates (--gx, --gy)
/// on active AXIOM Liquid Glass chrome panels. Zero idle CPU loops.
pub fn update_glass_highlight(ev: PointerEvent) {
    let Some(target) = ev.current_target() else {
        return;
    };
    let Some(el) = target.dyn_ref::<HtmlElement>() else {
        return;
    };
    let rect = el.get_bounding_client_rect();
    if rect.width() <= 0.0 || rect.height() <= 0.0 {
        return;
    }
    let px = (((ev.client_x() as f64) - rect.left()) / rect.width() * 100.0).clamp(0.0, 100.0);
    let py = (((ev.client_y() as f64) - rect.top()) / rect.height() * 100.0).clamp(0.0, 100.0);
    let style = el.style();
    let _ = style.set_property("--gx", &format!("{px:.1}%"));
    let _ = style.set_property("--gy", &format!("{py:.1}%"));
}
