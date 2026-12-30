# Rattle Experimental Language Verification Report

Date: 2026-12-30
Target Host: MacBook Pro 13-inch 2019 (Intel Core i5 x86_64, 8 GB RAM, macOS Sequoia 15.8.5)
Verification Status: **VERIFIED IDENTITY / INCOMPATIBLE WITH TARGET HOST (UNAVAILABLE)**

## 10-Point Primary Source Verification

| # | Check | Result | Primary-Source Evidence |
|---|---|---|---|
| 1 | Official Project Identity | Verified | **Rattle**: Rust-like, dependently-typed systems programming language for end-to-end formal verification down to x86-64 machine code, paired with **AnTT** (`antt/`, Cartesian cubical proof assistant) and **x86-model** (`x86-model/`). |
| 2 | Official Repository & Docs | Verified | `https://github.com/anthropics/rattle` (README, `rattle/README.md`, `antt/README.md`, `x86-model/README.md`). |
| 3 | Publisher & Ownership | Verified | GitHub organization `anthropics`; Copyright 2026 Anthropic PBC; repository created `2026-12-17T15:10:54Z` (34,404 stars at verification time). |
| 4 | Compiler / Interpreter Availability | Source-only (no prebuilt binaries) | No prebuilt release binaries. Compiler (`rattle`) is self-hosted and must be bootstrapped from AnTT via `./bootstrap.sh` and Bazelisk (`bazel`). |
| 5 | License & Distribution Terms | Verified | Apache License 2.0 (`SPDX: Apache-2.0`), with third-party notices in `NOTICE`. Explicitly marked: *"Research preview. Not maintained and not accepting contributions."* and *"Rattle is not security audited, so it should not be used for deployment or verification of untrusted or malicious code."* |
| 6 | macOS Intel Compatibility | **INCOMPATIBLE** | Official `rattle/README.md` states: **"Rattle only supports x86-64 Linux."** Root `README.md` states: **"We currently only support x86-64 Linux with no glibc."** No `x86_64-apple-darwin` backend or Mach-O executable support exists. |
| 7 | Hardware & Resource Integrity | **INCOMPATIBLE** | Official `rattle/README.md` requires **x86-64 Linux with AVX2, 16 GiB RAM** to run and **32 GiB RAM + 12 cores + 4 to 6 hours** (+ Bash 4.4+, GNU coreutils 8.31+, Bazelisk, `x86_64-unknown-linux-musl`) to bootstrap. Target host has **8 GB RAM** and runs **macOS 15.8.5**. |
| 8 | Supported Language Capabilities | Verified (Linux x86-64 only) | Rust-like syntax (`requires`/`ensures` contracts in AnTT), verified MIR-to-x86-64 Linux lowering; incomplete standard library; Bazel monorepo workflow; no package registry. |
| 9 | Go / Rust Interoperability | Limited / Unverified FFI | Root README notes: *"Calls to C take their declared contract as an axiom, and no theorem covers the resulting executable."* No macOS dynamic/static library interop exists. |
| 10 | Minimal Example Compilation | Blocked by OS & RAM | Cannot compile or execute x86-64 Linux ELF binaries natively on macOS Sequoia without a Linux VM exceeding the 8 GB RAM constraint. |

## Engineering Disposition in AXIOM

Per Phase 04 rules:
1. No unofficial `rattle` packages or third-party forks were installed.
2. No fake syntax, compiler wrappers, or simulated Rattle runtimes were created.
3. An isolated adapter boundary exists in `engines/experimental/rattle-adapter/` defining the exact sandbox contract (timeout, restricted filesystem, restricted network, explicit capability check, error isolation) and returning an explicit `unavailable` capability diagnostic on macOS (`darwin/amd64`).
4. Functional policy evaluation and workflow data transformations are implemented cleanly in the **AXIOM Native Policy & Transform Engine** (`backend/internal/automation/` and `engines/rust-core/`), clearly labeled as Go/Rust native implementations and never mislabeled as Rattle.
