use regex::RegexBuilder;
use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct RegexMatchItem {
    pub start: usize,
    pub end: usize,
    pub matched: String,
    pub groups: Vec<String>,
}

pub fn test_regex(
    pattern: &str,
    haystack: &str,
    case_insensitive: bool,
    multiline: bool,
) -> Result<Vec<RegexMatchItem>, String> {
    let re = RegexBuilder::new(pattern)
        .case_insensitive(case_insensitive)
        .multi_line(multiline)
        .size_limit(2_000_000)
        .build()
        .map_err(|e| format!("Invalid regex: {e}"))?;

    let mut items = Vec::new();
    for caps in re.captures_iter(haystack).take(200) {
        if let Some(m) = caps.get(0) {
            let groups = (1..caps.len())
                .map(|i| {
                    caps.get(i)
                        .map(|g| g.as_str().to_string())
                        .unwrap_or_default()
                })
                .collect();
            items.push(RegexMatchItem {
                start: m.start(),
                end: m.end(),
                matched: m.as_str().to_string(),
                groups,
            });
        }
    }
    Ok(items)
}

/// Safe Markdown-to-HTML converter with strict HTML escaping (prevents XSS).
pub fn render_safe_markdown(input: &str) -> String {
    let mut out = String::new();
    let mut in_code = false;
    let mut in_list = false;

    for line in input.lines() {
        let trimmed = line.trim_end();
        if trimmed.starts_with("```") {
            if in_list {
                out.push_str("</ul>");
                in_list = false;
            }
            if in_code {
                out.push_str("</code></pre>");
                in_code = false;
            } else {
                out.push_str("<pre class=\"md-code\"><code>");
                in_code = true;
            }
            continue;
        }
        if in_code {
            out.push_str(&escape_html(trimmed));
            out.push('\n');
            continue;
        }
        if trimmed.is_empty() {
            if in_list {
                out.push_str("</ul>");
                in_list = false;
            }
            continue;
        }
        if let Some(rest) = trimmed.strip_prefix("### ") {
            close_list(&mut in_list, &mut out);
            out.push_str(&format!("<h4>{}</h4>", format_inline(rest)));
        } else if let Some(rest) = trimmed.strip_prefix("## ") {
            close_list(&mut in_list, &mut out);
            out.push_str(&format!("<h3>{}</h3>", format_inline(rest)));
        } else if let Some(rest) = trimmed.strip_prefix("# ") {
            close_list(&mut in_list, &mut out);
            out.push_str(&format!("<h2>{}</h2>", format_inline(rest)));
        } else if let Some(rest) = trimmed
            .strip_prefix("- ")
            .or_else(|| trimmed.strip_prefix("* "))
        {
            if !in_list {
                out.push_str("<ul>");
                in_list = true;
            }
            out.push_str(&format!("<li>{}</li>", format_inline(rest)));
        } else if let Some(rest) = trimmed.strip_prefix("> ") {
            close_list(&mut in_list, &mut out);
            out.push_str(&format!("<blockquote>{}</blockquote>", format_inline(rest)));
        } else {
            close_list(&mut in_list, &mut out);
            out.push_str(&format!("<p>{}</p>", format_inline(trimmed)));
        }
    }
    if in_code {
        out.push_str("</code></pre>");
    }
    if in_list {
        out.push_str("</ul>");
    }
    out
}

fn close_list(in_list: &mut bool, out: &mut String) {
    if *in_list {
        out.push_str("</ul>");
        *in_list = false;
    }
}

fn escape_html(s: &str) -> String {
    s.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;")
}

fn format_inline(s: &str) -> String {
    let escaped = escape_html(s);
    // Inline code `...`
    let mut res = String::with_capacity(escaped.len());
    let mut chars = escaped.chars().peekable();
    while let Some(c) = chars.next() {
        if c == '`' {
            let mut code = String::new();
            for nc in chars.by_ref() {
                if nc == '`' {
                    break;
                }
                code.push(nc);
            }
            res.push_str("<code>");
            res.push_str(&code);
            res.push_str("</code>");
        } else if c == '*' && chars.peek() == Some(&'*') {
            chars.next();
            let mut strong = String::new();
            while let Some(nc) = chars.next() {
                if nc == '*' && chars.peek() == Some(&'*') {
                    chars.next();
                    break;
                }
                strong.push(nc);
            }
            res.push_str("<strong>");
            res.push_str(&strong);
            res.push_str("</strong>");
        } else {
            res.push(c);
        }
    }
    res
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct HttpStatusRef {
    pub code: u16,
    pub label: &'static str,
    pub category: &'static str,
    pub summary: &'static str,
}

pub fn http_status_catalog() -> Vec<HttpStatusRef> {
    vec![
        HttpStatusRef {
            code: 100,
            label: "Continue",
            category: "1xx Informational",
            summary: "Initial request headers received; client may send body.",
        },
        HttpStatusRef {
            code: 101,
            label: "Switching Protocols",
            category: "1xx Informational",
            summary: "Server agrees to upgrade protocol (e.g., WebSocket).",
        },
        HttpStatusRef {
            code: 200,
            label: "OK",
            category: "2xx Success",
            summary: "Request succeeded and response body contains result.",
        },
        HttpStatusRef {
            code: 201,
            label: "Created",
            category: "2xx Success",
            summary: "New resource created as a result of the request.",
        },
        HttpStatusRef {
            code: 202,
            label: "Accepted",
            category: "2xx Success",
            summary: "Request accepted for asynchronous processing.",
        },
        HttpStatusRef {
            code: 204,
            label: "No Content",
            category: "2xx Success",
            summary: "Request succeeded with intentionally empty body.",
        },
        HttpStatusRef {
            code: 301,
            label: "Moved Permanently",
            category: "3xx Redirection",
            summary: "Resource permanently assigned a new URI.",
        },
        HttpStatusRef {
            code: 302,
            label: "Found",
            category: "3xx Redirection",
            summary: "Resource temporarily located at a different URI.",
        },
        HttpStatusRef {
            code: 304,
            label: "Not Modified",
            category: "3xx Redirection",
            summary: "Cached representation remains valid.",
        },
        HttpStatusRef {
            code: 307,
            label: "Temporary Redirect",
            category: "3xx Redirection",
            summary: "Temporary redirect preserving HTTP method and body.",
        },
        HttpStatusRef {
            code: 400,
            label: "Bad Request",
            category: "4xx Client Error",
            summary: "Malformed syntax or invalid parameters.",
        },
        HttpStatusRef {
            code: 401,
            label: "Unauthorized",
            category: "4xx Client Error",
            summary: "Authentication credentials missing or invalid.",
        },
        HttpStatusRef {
            code: 403,
            label: "Forbidden",
            category: "4xx Client Error",
            summary: "Authenticated identity lacks permission for this action.",
        },
        HttpStatusRef {
            code: 404,
            label: "Not Found",
            category: "4xx Client Error",
            summary: "Target resource does not exist.",
        },
        HttpStatusRef {
            code: 405,
            label: "Method Not Allowed",
            category: "4xx Client Error",
            summary: "HTTP verb is unsupported on this endpoint.",
        },
        HttpStatusRef {
            code: 409,
            label: "Conflict",
            category: "4xx Client Error",
            summary: "Request conflicts with current resource state.",
        },
        HttpStatusRef {
            code: 413,
            label: "Content Too Large",
            category: "4xx Client Error",
            summary: "Payload exceeds configured server size limit.",
        },
        HttpStatusRef {
            code: 422,
            label: "Unprocessable Content",
            category: "4xx Client Error",
            summary: "Syntax valid, but domain validation failed.",
        },
        HttpStatusRef {
            code: 429,
            label: "Too Many Requests",
            category: "4xx Client Error",
            summary: "Rate limit exceeded; consult Retry-After.",
        },
        HttpStatusRef {
            code: 500,
            label: "Internal Server Error",
            category: "5xx Server Error",
            summary: "Unexpected server-side error occurred.",
        },
        HttpStatusRef {
            code: 502,
            label: "Bad Gateway",
            category: "5xx Server Error",
            summary: "Invalid response received from upstream service.",
        },
        HttpStatusRef {
            code: 503,
            label: "Service Unavailable",
            category: "5xx Server Error",
            summary: "Server temporarily overloaded or under maintenance.",
        },
        HttpStatusRef {
            code: 504,
            label: "Gateway Timeout",
            category: "5xx Server Error",
            summary: "Upstream service failed to respond within timeout.",
        },
    ]
}

/// Fast case-insensitive fuzzy search score (higher = stronger match; None = no match).
pub fn fuzzy_score(query: &str, candidate: &str) -> Option<i32> {
    let q = query.trim().to_ascii_lowercase();
    if q.is_empty() {
        return Some(0);
    }
    let c = candidate.to_ascii_lowercase();
    if c == q {
        return Some(1000);
    }
    if c.starts_with(&q) {
        return Some(750 - (c.len() as i32));
    }
    if let Some(idx) = c.find(&q) {
        return Some(500 - (idx as i32) * 2);
    }
    let mut score = 100i32;
    let mut q_chars = q.chars().peekable();
    let mut streak = 0i32;
    for (i, ch) in c.chars().enumerate() {
        if let Some(&target) = q_chars.peek() {
            if ch == target {
                q_chars.next();
                streak += 1;
                score += 12 + streak * 5 - (i as i32 / 4);
            } else {
                streak = 0;
            }
        }
    }
    if q_chars.peek().is_none() {
        Some(score)
    } else {
        None
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn regex_markdown_and_fuzzy_work() {
        let m = test_regex(r"(\w+)=(\d+)", "a=10 b=20", false, false).unwrap();
        assert_eq!(m.len(), 2);
        assert_eq!(m[0].groups, vec!["a", "10"]);

        let html = render_safe_markdown("# Title\n<script>alert(1)</script>\n- **Bold** `code`");
        assert!(!html.contains("<script>"));
        assert!(html.contains("&lt;script&gt;"));
        assert!(html.contains("<strong>Bold</strong>"));

        assert!(fuzzy_score("apst", "API Studio").is_some());
        assert!(fuzzy_score("zzz", "API Studio").is_none());
    }
}
