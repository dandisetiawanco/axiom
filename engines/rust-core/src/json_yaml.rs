use serde::{Deserialize, Serialize};
use serde_json::{Map, Value};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct JsonDiffEntry {
    pub path: String,
    pub kind: String, // "added" | "removed" | "changed"
    pub before: Option<String>,
    pub after: Option<String>,
}

pub fn format_json(input: &str, indent: usize) -> Result<String, String> {
    let val: Value = serde_json::from_str(input).map_err(|e| format!("Invalid JSON: {e}"))?;
    if indent == 0 {
        serde_json::to_string(&val).map_err(|e| e.to_string())
    } else {
        let mut buf = Vec::new();
        let pad = " ".repeat(indent.min(8));
        let formatter = serde_json::ser::PrettyFormatter::with_indent(pad.as_bytes());
        let mut ser = serde_json::Serializer::with_formatter(&mut buf, formatter);
        val.serialize(&mut ser).map_err(|e| e.to_string())?;
        String::from_utf8(buf).map_err(|e| e.to_string())
    }
}

pub fn minify_json(input: &str) -> Result<String, String> {
    format_json(input, 0)
}

pub fn diff_json(left_str: &str, right_str: &str) -> Result<Vec<JsonDiffEntry>, String> {
    let left: Value =
        serde_json::from_str(left_str).map_err(|e| format!("Invalid left JSON: {e}"))?;
    let right: Value =
        serde_json::from_str(right_str).map_err(|e| format!("Invalid right JSON: {e}"))?;
    let mut out = Vec::new();
    diff_value("$", &left, &right, &mut out);
    Ok(out)
}

fn diff_value(path: &str, left: &Value, right: &Value, out: &mut Vec<JsonDiffEntry>) {
    if left == right {
        return;
    }
    match (left, right) {
        (Value::Object(l), Value::Object(r)) => {
            let mut keys: Vec<&String> = l.keys().chain(r.keys()).collect();
            keys.sort();
            keys.dedup();
            for k in keys {
                let child = format!("{path}.{k}");
                match (l.get(k), r.get(k)) {
                    (Some(lv), Some(rv)) => diff_value(&child, lv, rv, out),
                    (Some(lv), None) => out.push(JsonDiffEntry {
                        path: child,
                        kind: "removed".into(),
                        before: Some(lv.to_string()),
                        after: None,
                    }),
                    (None, Some(rv)) => out.push(JsonDiffEntry {
                        path: child,
                        kind: "added".into(),
                        before: None,
                        after: Some(rv.to_string()),
                    }),
                    (None, None) => {}
                }
            }
        }
        (Value::Array(l), Value::Array(r)) => {
            let max_len = l.len().max(r.len());
            for i in 0..max_len {
                let child = format!("{path}[{i}]");
                match (l.get(i), r.get(i)) {
                    (Some(lv), Some(rv)) => diff_value(&child, lv, rv, out),
                    (Some(lv), None) => out.push(JsonDiffEntry {
                        path: child,
                        kind: "removed".into(),
                        before: Some(lv.to_string()),
                        after: None,
                    }),
                    (None, Some(rv)) => out.push(JsonDiffEntry {
                        path: child,
                        kind: "added".into(),
                        before: None,
                        after: Some(rv.to_string()),
                    }),
                    (None, None) => {}
                }
            }
        }
        _ => out.push(JsonDiffEntry {
            path: path.into(),
            kind: "changed".into(),
            before: Some(left.to_string()),
            after: Some(right.to_string()),
        }),
    }
}

/// Converts a JSON value to clean canonical YAML.
pub fn json_to_yaml(input: &str) -> Result<String, String> {
    let val: Value = serde_json::from_str(input).map_err(|e| format!("Invalid JSON: {e}"))?;
    let mut out = String::new();
    emit_yaml(&val, 0, &mut out);
    Ok(out.trim_end().to_string())
}

fn emit_yaml(val: &Value, indent: usize, out: &mut String) {
    let pad = " ".repeat(indent);
    match val {
        Value::Null => out.push_str("null\n"),
        Value::Bool(b) => out.push_str(if *b { "true\n" } else { "false\n" }),
        Value::Number(n) => {
            out.push_str(&n.to_string());
            out.push('\n');
        }
        Value::String(s) => {
            out.push_str(&yaml_escape_scalar(s));
            out.push('\n');
        }
        Value::Array(arr) => {
            if arr.is_empty() {
                out.push_str("[]\n");
                return;
            }
            for item in arr {
                out.push_str(&pad);
                match item {
                    Value::Object(m) if !m.is_empty() => {
                        out.push_str("-\n");
                        emit_yaml(item, indent + 2, out);
                    }
                    Value::Array(a) if !a.is_empty() => {
                        out.push_str("-\n");
                        emit_yaml(item, indent + 2, out);
                    }
                    _ => {
                        out.push_str("- ");
                        emit_yaml(item, indent + 2, out);
                    }
                }
            }
        }
        Value::Object(map) => {
            if map.is_empty() {
                out.push_str("{}\n");
                return;
            }
            for (k, v) in map {
                out.push_str(&pad);
                out.push_str(k);
                match v {
                    Value::Object(m) if !m.is_empty() => {
                        out.push_str(":\n");
                        emit_yaml(v, indent + 2, out);
                    }
                    Value::Array(a) if !a.is_empty() => {
                        out.push_str(":\n");
                        emit_yaml(v, indent + 2, out);
                    }
                    _ => {
                        out.push_str(": ");
                        emit_yaml(v, indent + 2, out);
                    }
                }
            }
        }
    }
}

fn yaml_escape_scalar(s: &str) -> String {
    let needs_quote = s.is_empty()
        || s.contains('\n')
        || s.contains(':')
        || s.contains('#')
        || s.starts_with(' ')
        || s.ends_with(' ')
        || matches!(
            s.to_ascii_lowercase().as_str(),
            "true" | "false" | "null" | "~" | "yes" | "no"
        )
        || s.parse::<f64>().is_ok();
    if needs_quote {
        serde_json::to_string(s).unwrap_or_else(|_| format!("\"{s}\""))
    } else {
        s.to_string()
    }
}

/// Parses clean subset YAML (mappings, sequences, nested indentation, scalars, comments)
/// into JSON and canonical formatted YAML.
pub fn yaml_to_json(input: &str) -> Result<String, String> {
    let val = parse_yaml(input)?;
    serde_json::to_string_pretty(&val).map_err(|e| e.to_string())
}

pub fn format_yaml(input: &str) -> Result<String, String> {
    let val = parse_yaml(input)?;
    let mut out = String::new();
    emit_yaml(&val, 0, &mut out);
    Ok(out.trim_end().to_string())
}

fn parse_yaml(input: &str) -> Result<Value, String> {
    let lines: Vec<(usize, usize, &str)> = input
        .lines()
        .enumerate()
        .filter_map(|(idx, raw)| {
            let trimmed = strip_yaml_comment(raw).trim_end();
            if trimmed.trim().is_empty() || trimmed.trim() == "---" || trimmed.trim() == "..." {
                return None;
            }
            let indent = raw.chars().take_while(|c| *c == ' ').count();
            if raw.starts_with('\t') {
                return Some((idx + 1, usize::MAX, trimmed));
            }
            Some((idx + 1, indent, trimmed.trim_start()))
        })
        .collect();

    for (line_no, indent, _) in &lines {
        if *indent == usize::MAX {
            return Err(format!(
                "Line {line_no}: tabs are not valid YAML indentation"
            ));
        }
    }
    if lines.is_empty() {
        return Ok(Value::Null);
    }
    let (val, _) = parse_yaml_block(&lines, 0, lines[0].1)?;
    Ok(val)
}

fn strip_yaml_comment(line: &str) -> &str {
    let mut in_single = false;
    let mut in_double = false;
    let bytes = line.as_bytes();
    for i in 0..bytes.len() {
        match bytes[i] {
            b'\'' if !in_double => in_single = !in_single,
            b'"' if !in_single && (i == 0 || bytes[i - 1] != b'\\') => in_double = !in_double,
            b'#' if !in_single && !in_double && (i == 0 || bytes[i - 1].is_ascii_whitespace()) => {
                return &line[..i];
            }
            _ => {}
        }
    }
    line
}

fn parse_yaml_block(
    lines: &[(usize, usize, &str)],
    mut pos: usize,
    base_indent: usize,
) -> Result<(Value, usize), String> {
    if pos >= lines.len() {
        return Ok((Value::Null, pos));
    }
    if lines[pos].2.starts_with("- ") || lines[pos].2 == "-" {
        let mut arr = Vec::new();
        while pos < lines.len() {
            let (line_no, indent, content) = lines[pos];
            if indent < base_indent {
                break;
            }
            if indent != base_indent {
                return Err(format!(
                    "Line {line_no}: unexpected indentation in sequence"
                ));
            }
            if !(content.starts_with("- ") || content == "-") {
                break;
            }
            let rest = content.strip_prefix('-').unwrap_or("").trim();
            pos += 1;
            if rest.is_empty() {
                if pos < lines.len() && lines[pos].1 > base_indent {
                    let (v, next) = parse_yaml_block(lines, pos, lines[pos].1)?;
                    arr.push(v);
                    pos = next;
                } else {
                    arr.push(Value::Null);
                }
            } else if let Some((k, v)) = split_yaml_kv(rest) {
                let mut m = Map::new();
                if v.is_empty() && pos < lines.len() && lines[pos].1 > base_indent {
                    let (child, next) = parse_yaml_block(lines, pos, lines[pos].1)?;
                    m.insert(k.to_string(), child);
                    pos = next;
                } else {
                    m.insert(k.to_string(), parse_yaml_scalar(v));
                }
                while pos < lines.len() && lines[pos].1 > base_indent {
                    let sub_indent = lines[pos].1;
                    let (sub_line, _, sub_content) = lines[pos];
                    if let Some((sk, sv)) = split_yaml_kv(sub_content) {
                        pos += 1;
                        if sv.is_empty() && pos < lines.len() && lines[pos].1 > sub_indent {
                            let (child, next) = parse_yaml_block(lines, pos, lines[pos].1)?;
                            m.insert(sk.to_string(), child);
                            pos = next;
                        } else {
                            m.insert(sk.to_string(), parse_yaml_scalar(sv));
                        }
                    } else {
                        return Err(format!(
                            "Line {sub_line}: expected key: value in sequence item"
                        ));
                    }
                }
                arr.push(Value::Object(m));
            } else {
                arr.push(parse_yaml_scalar(rest));
            }
        }
        return Ok((Value::Array(arr), pos));
    }

    let mut map = Map::new();
    while pos < lines.len() {
        let (line_no, indent, content) = lines[pos];
        if indent < base_indent {
            break;
        }
        if indent != base_indent {
            return Err(format!("Line {line_no}: unexpected indentation"));
        }
        let Some((key, val_str)) = split_yaml_kv(content) else {
            return Err(format!("Line {line_no}: expected 'key: value' mapping"));
        };
        pos += 1;
        if val_str.is_empty() {
            if pos < lines.len() && lines[pos].1 > base_indent {
                let (child, next) = parse_yaml_block(lines, pos, lines[pos].1)?;
                map.insert(key.to_string(), child);
                pos = next;
            } else {
                map.insert(key.to_string(), Value::Null);
            }
        } else {
            map.insert(key.to_string(), parse_yaml_scalar(val_str));
        }
    }
    Ok((Value::Object(map), pos))
}

fn split_yaml_kv(s: &str) -> Option<(&str, &str)> {
    let mut in_single = false;
    let mut in_double = false;
    let bytes = s.as_bytes();
    for i in 0..bytes.len() {
        match bytes[i] {
            b'\'' if !in_double => in_single = !in_single,
            b'"' if !in_single => in_double = !in_double,
            b':' if !in_single && !in_double && (i + 1 == bytes.len() || bytes[i + 1] == b' ') => {
                let k = s[..i].trim().trim_matches('"').trim_matches('\'');
                let v = s[i + 1..].trim();
                if !k.is_empty() {
                    return Some((k, v));
                }
            }
            _ => {}
        }
    }
    None
}

fn parse_yaml_scalar(s: &str) -> Value {
    if s == "null" || s == "~" {
        return Value::Null;
    }
    if s == "true" {
        return Value::Bool(true);
    }
    if s == "false" {
        return Value::Bool(false);
    }
    if s == "[]" {
        return Value::Array(vec![]);
    }
    if s == "{}" {
        return Value::Object(Map::new());
    }
    if (s.starts_with('"') && s.ends_with('"'))
        || (s.starts_with('[') && s.ends_with(']'))
        || (s.starts_with('{') && s.ends_with('}'))
    {
        if let Ok(v) = serde_json::from_str::<Value>(s) {
            return v;
        }
    }
    if s.starts_with('\'') && s.ends_with('\'') && s.len() >= 2 {
        return Value::String(s[1..s.len() - 1].to_string());
    }
    if let Ok(i) = s.parse::<i64>() {
        return Value::Number(i.into());
    }
    if let Ok(f) = s.parse::<f64>() {
        if let Some(n) = serde_json::Number::from_f64(f) {
            return Value::Number(n);
        }
    }
    Value::String(s.to_string())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn json_format_and_diff_work() {
        let pretty = format_json(r#"{"b":2,"a":[1,2]}"#, 2).unwrap();
        assert!(pretty.contains('\n'));
        let diffs = diff_json(r#"{"a":1,"b":2}"#, r#"{"a":1,"b":3,"c":4}"#).unwrap();
        assert_eq!(diffs.len(), 2);
        assert_eq!(diffs[0].path, "$.b");
        assert_eq!(diffs[0].kind, "changed");
        assert_eq!(diffs[1].path, "$.c");
        assert_eq!(diffs[1].kind, "added");
    }

    #[test]
    fn yaml_roundtrip_works() {
        let y = "service: axiom\nport: 8787\nfeatures:\n  - api\n  - sql\n";
        let j = yaml_to_json(y).unwrap();
        assert!(j.contains("\"port\": 8787"));
        let back = json_to_yaml(&j).unwrap();
        assert!(back.contains("service: axiom"));
        assert!(back.contains("- api"));
    }
}
