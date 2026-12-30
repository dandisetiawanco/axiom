# AXIOM Design System Direction

Product: AXIOM: Engineering Intelligence Studio
Organization: Ngoprek Digital
Dial: ENERGY 2 / RHYTHM 2 / MOTION 2

## Design Read
Reading this as: Local-first engineering intelligence IDE workspace for software and AI engineers, in an Apple White and Meta Blue Liquid Glass spatial precision language, dial ENERGY 2 / RHYTHM 2 / MOTION 2.

## Core Decisions (R-31 Rationale)
- **Palette (Light-first Apple White + Meta Blue)**: `#FFFFFF` and `#F8FAFC` reading canvases maximize code, SQL, and diff legibility during long engineering sessions; `#0866FF` (Meta Blue, 4.82:1 with white text) anchors primary actions; `#0054D1` (Deep Blue, 5.88:1 on `#EAF3FF`) ensures WCAG AA contrast on tinted interactive selections; `#007AFF` and `#D9F7FF` serve strictly as non-text optical edge highlights.
- **Typography**: Native SF Pro / system UI sans (`-apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", sans-serif`) for instant zero-CLS rendering on macOS paired with SF Mono / system monospace (`"SF Mono", ui-monospace, Menlo, monospace`) exclusively for code, SQL, diffs, hashes, and telemetry numerals (`tabular-nums`).
- **AXIOM Liquid Glass Engine**: Applied exclusively to floating chrome layers (navigation rail, command palette, contextual inspector, floating dock, modals, toasts, selection highlights) using calibrated 10-layer CSS optical depth with pointer-aware specular sheen and zero nested blurs. Dense work surfaces (editors, tables, logs, diffs) stay crisp and opaque (`#FFFFFF` / `#F8FAFC`) to preserve readability.
- **Layout Rhythm**: Asymmetric IDE spatial workspace (compact expandable rail + contextual toolbar + multi-tab workspace + resizable split panes + status bar) rather than repetitive SaaS card grids. Mobile (< 768px) reflows into a floating glass bottom navigation dock plus expandable glass navigation sheet with 44px minimum touch targets.
- **Motion**: Compositor-only (`transform`, `opacity`) calibrated springs (120ms micro-feedback, 220ms panel/tab transitions, 320ms spatial overlays), zero endless decorative loops, full `prefers-reduced-motion` and Page Visibility pausing.
- **Brand Emblem**: Original geometric interlocking prism-lattice monogram representing structural axioms and interconnected systems in `#0866FF` and `#0054D1` with `#D9F7FF` optical edge facet. Zero sparkles, robots, or brains.
