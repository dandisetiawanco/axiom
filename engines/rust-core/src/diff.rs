use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct DiffLine {
    pub kind: String, // "context" | "added" | "removed"
    pub old_line: Option<usize>,
    pub new_line: Option<usize>,
    pub text: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct TextDiffResult {
    pub lines: Vec<DiffLine>,
    pub additions: usize,
    pub deletions: usize,
    pub unchanged: usize,
}

/// Computes a deterministic line-level diff via LCS DP (bounded cleanly for large inputs).
pub fn compute_text_diff(before: &str, after: &str) -> TextDiffResult {
    let a: Vec<&str> = before.lines().collect();
    let b: Vec<&str> = after.lines().collect();

    // Trim common prefix and suffix to keep DP compact and fast in WASM
    let mut prefix = 0;
    while prefix < a.len() && prefix < b.len() && a[prefix] == b[prefix] {
        prefix += 1;
    }
    let mut suffix = 0;
    while suffix < (a.len() - prefix)
        && suffix < (b.len() - prefix)
        && a[a.len() - 1 - suffix] == b[b.len() - 1 - suffix]
    {
        suffix += 1;
    }

    let mid_a = &a[prefix..a.len() - suffix];
    let mid_b = &b[prefix..b.len() - suffix];

    let mut out = Vec::with_capacity(a.len().max(b.len()));
    let mut additions = 0usize;
    let mut deletions = 0usize;
    let mut unchanged = 0usize;

    for (i, line) in a.iter().enumerate().take(prefix) {
        out.push(DiffLine {
            kind: "context".into(),
            old_line: Some(i + 1),
            new_line: Some(i + 1),
            text: (*line).to_string(),
        });
        unchanged += 1;
    }

    // Fallback to simple sequential diff if middle section exceeds 1200x1200 cells (protects 8 GB RAM/WASM heap)
    if mid_a.len() * mid_b.len() > 1_440_000 {
        for (idx, line) in mid_a.iter().enumerate() {
            out.push(DiffLine {
                kind: "removed".into(),
                old_line: Some(prefix + idx + 1),
                new_line: None,
                text: (*line).to_string(),
            });
            deletions += 1;
        }
        for (idx, line) in mid_b.iter().enumerate() {
            out.push(DiffLine {
                kind: "added".into(),
                old_line: None,
                new_line: Some(prefix + idx + 1),
                text: (*line).to_string(),
            });
            additions += 1;
        }
    } else {
        let m = mid_a.len();
        let n = mid_b.len();
        let mut dp = vec![vec![0u32; n + 1]; m + 1];
        for i in (0..m).rev() {
            for j in (0..n).rev() {
                dp[i][j] = if mid_a[i] == mid_b[j] {
                    dp[i + 1][j + 1] + 1
                } else {
                    dp[i + 1][j].max(dp[i][j + 1])
                };
            }
        }
        let mut i = 0;
        let mut j = 0;
        while i < m && j < n {
            if mid_a[i] == mid_b[j] {
                out.push(DiffLine {
                    kind: "context".into(),
                    old_line: Some(prefix + i + 1),
                    new_line: Some(prefix + j + 1),
                    text: mid_a[i].to_string(),
                });
                unchanged += 1;
                i += 1;
                j += 1;
            } else if dp[i + 1][j] >= dp[i][j + 1] {
                out.push(DiffLine {
                    kind: "removed".into(),
                    old_line: Some(prefix + i + 1),
                    new_line: None,
                    text: mid_a[i].to_string(),
                });
                deletions += 1;
                i += 1;
            } else {
                out.push(DiffLine {
                    kind: "added".into(),
                    old_line: None,
                    new_line: Some(prefix + j + 1),
                    text: mid_b[j].to_string(),
                });
                additions += 1;
                j += 1;
            }
        }
        while i < m {
            out.push(DiffLine {
                kind: "removed".into(),
                old_line: Some(prefix + i + 1),
                new_line: None,
                text: mid_a[i].to_string(),
            });
            deletions += 1;
            i += 1;
        }
        while j < n {
            out.push(DiffLine {
                kind: "added".into(),
                old_line: None,
                new_line: Some(prefix + j + 1),
                text: mid_b[j].to_string(),
            });
            additions += 1;
            j += 1;
        }
    }

    for k in 0..suffix {
        let oi = a.len() - suffix + k;
        let ni = b.len() - suffix + k;
        out.push(DiffLine {
            kind: "context".into(),
            old_line: Some(oi + 1),
            new_line: Some(ni + 1),
            text: a[oi].to_string(),
        });
        unchanged += 1;
    }

    TextDiffResult {
        lines: out,
        additions,
        deletions,
        unchanged,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn computes_line_diff_accurately() {
        let res = compute_text_diff("alpha\nbeta\ngamma\n", "alpha\nbeta2\ngamma\ndelta\n");
        assert_eq!(res.additions, 2);
        assert_eq!(res.deletions, 1);
        assert_eq!(res.unchanged, 2);
    }
}
