# Experimental Rattle Adapter Boundary

Status: **UNAVAILABLE ON CURRENT HOST (`darwin/amd64`, 8 GB RAM)**

This directory defines the isolated experimental adapter contract for `anthropics/rattle` (Apache-2.0, research preview).

## Why Rattle Is Not Enabled on This Machine
Verified directly from `https://github.com/anthropics/rattle` (`README.md` and `rattle/README.md`):
- Rattle exclusively targets **x86-64 Linux** (`no glibc`) and has no macOS (`darwin`) compiler or target.
- Bootstrapping requires **16 to 32 GiB RAM**, 12 CPU cores, 4 to 6 hours, Bazelisk, and `x86_64-unknown-linux-musl`.
- Anthropic marks Rattle as an unmaintained research preview without a security audit.

See `docs/RATTLE_VERIFICATION_REPORT.md` for the full 10-point primary-source audit.

## Contract Boundary (When Target Platform Matches Linux x86-64)
- Isolated subprocess execution only (never linked into core Go process).
- Strict context timeout (`<= 5s`) and process-group kill on cancellation.
- No filesystem write access, no network access, explicit JSON stdin/stdout schema validation.
- Policy and workflow evaluation in AXIOM currently runs on the verified **AXIOM Native Policy & Transform Engine** (`backend/internal/automation/`), which is never mislabeled as Rattle.
