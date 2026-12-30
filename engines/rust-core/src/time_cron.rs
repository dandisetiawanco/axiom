use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct TimestampInfo {
    pub unix_seconds: i64,
    pub unix_millis: i64,
    pub iso8601_utc: String,
    pub weekday: String,
}

/// Converts Unix seconds to UTC date/time using Howard Hinnant's civil-from-days algorithm.
pub fn unix_to_info(unix_seconds: i64) -> TimestampInfo {
    let days = unix_seconds.div_euclid(86_400);
    let secs_of_day = unix_seconds.rem_euclid(86_400);
    let hour = secs_of_day / 3600;
    let minute = (secs_of_day % 3600) / 60;
    let second = secs_of_day % 60;
    let (year, month, day) = civil_from_days(days);
    let weekday = match (days + 4).rem_euclid(7) {
        0 => "Sunday",
        1 => "Monday",
        2 => "Tuesday",
        3 => "Wednesday",
        4 => "Thursday",
        5 => "Friday",
        _ => "Saturday",
    };

    TimestampInfo {
        unix_seconds,
        unix_millis: unix_seconds.saturating_mul(1000),
        iso8601_utc: format!("{year:04}-{month:02}-{day:02}T{hour:02}:{minute:02}:{second:02}Z"),
        weekday: weekday.into(),
    }
}

/// Parses an ISO-8601 UTC timestamp (`YYYY-MM-DDTHH:MM:SSZ` or `YYYY-MM-DD HH:MM:SS`) or numeric epoch.
pub fn parse_timestamp_input(input: &str) -> Result<TimestampInfo, String> {
    let s = input.trim();
    if let Ok(num) = s.parse::<i64>() {
        let secs = if num.abs() >= 100_000_000_000 {
            num / 1000
        } else {
            num
        };
        return Ok(unix_to_info(secs));
    }
    let normalized = s.trim_end_matches('Z').replace(' ', "T");
    let (date_part, time_part) = normalized
        .split_once('T')
        .unwrap_or((normalized.as_str(), "00:00:00"));
    let d: Vec<&str> = date_part.split('-').collect();
    let t: Vec<&str> = time_part.split(':').collect();
    if d.len() != 3 || t.len() < 2 {
        return Err("Expected Unix timestamp or ISO-8601 UTC (YYYY-MM-DDTHH:MM:SSZ)".into());
    }
    let year: i64 = d[0].parse().map_err(|_| "Invalid year")?;
    let month: u32 = d[1].parse().map_err(|_| "Invalid month")?;
    let day: u32 = d[2].parse().map_err(|_| "Invalid day")?;
    let hour: i64 = t[0].parse().map_err(|_| "Invalid hour")?;
    let minute: i64 = t[1].parse().map_err(|_| "Invalid minute")?;
    let second: i64 = t
        .get(2)
        .and_then(|s| s.split('.').next())
        .unwrap_or("0")
        .parse()
        .map_err(|_| "Invalid second")?;
    if !(1..=12).contains(&month)
        || !(1..=31).contains(&day)
        || !(0..=23).contains(&hour)
        || !(0..=59).contains(&minute)
        || !(0..=59).contains(&second)
    {
        return Err("Date/time field out of valid range".into());
    }
    let days = days_from_civil(year, month, day);
    let secs = days * 86_400 + hour * 3600 + minute * 60 + second;
    Ok(unix_to_info(secs))
}

fn civil_from_days(z: i64) -> (i64, u32, u32) {
    let z = z + 719_468;
    let era = if z >= 0 { z } else { z - 146_096 } / 146_097;
    let doe = (z - era * 146_097) as u64;
    let yoe = (doe - doe / 1460 + doe / 36_524 - doe / 146_096) / 365;
    let y = yoe as i64 + era * 400;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let d = doy - (153 * mp + 2) / 5 + 1;
    let m = if mp < 10 { mp + 3 } else { mp - 9 };
    let year = y + if m <= 2 { 1 } else { 0 };
    (year, m as u32, d as u32)
}

fn days_from_civil(y: i64, m: u32, d: u32) -> i64 {
    let y = y - if m <= 2 { 1 } else { 0 };
    let era = if y >= 0 { y } else { y - 399 } / 400;
    let yoe = (y - era * 400) as u64;
    let mp = if m > 2 { m - 3 } else { m + 9 } as u64;
    let doy = (153 * mp + 2) / 5 + d as u64 - 1;
    let doe = yoe * 365 + yoe / 4 - yoe / 100 + doy;
    era * 146_097 + doe as i64 - 719_468
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct CronSummary {
    pub expression: String,
    pub description: String,
    pub next_runs_utc: Vec<String>,
}

/// Parses a standard 5-field cron expression (`min hour dom month dow`) and computes the next 5 UTC runs.
pub fn explain_cron(expr: &str, start_unix_secs: i64) -> Result<CronSummary, String> {
    let parts: Vec<&str> = expr.split_whitespace().collect();
    if parts.len() != 5 {
        return Err("Cron expression must have exactly 5 fields: minute hour day-of-month month day-of-week".into());
    }
    let mins = parse_cron_field(parts[0], 0, 59)?;
    let hours = parse_cron_field(parts[1], 0, 23)?;
    let doms = parse_cron_field(parts[2], 1, 31)?;
    let months = parse_cron_field(parts[3], 1, 12)?;
    let dows = parse_cron_field(parts[4], 0, 6)?;

    let description = format!(
        "Minute ({}), Hour ({}), Day ({}), Month ({}), Weekday ({})",
        parts[0], parts[1], parts[2], parts[3], parts[4]
    );

    let mut next_runs = Vec::with_capacity(5);
    // Start at the next minute boundary
    let mut t = ((start_unix_secs / 60) + 1) * 60;
    let max_steps = 525_600; // up to 1 year minute search
    for _ in 0..max_steps {
        let days = t.div_euclid(86_400);
        let secs = t.rem_euclid(86_400);
        let hour = (secs / 3600) as u32;
        let min = ((secs % 3600) / 60) as u32;
        let (year, month, day) = civil_from_days(days);
        let dow = (days + 4).rem_euclid(7) as u32;

        if months[month as usize]
            && doms[day as usize]
            && dows[dow as usize]
            && hours[hour as usize]
            && mins[min as usize]
        {
            next_runs.push(format!(
                "{year:04}-{month:02}-{day:02}T{hour:02}:{min:02}:00Z"
            ));
            if next_runs.len() == 5 {
                break;
            }
        }
        t += 60;
    }

    Ok(CronSummary {
        expression: expr.trim().into(),
        description,
        next_runs_utc: next_runs,
    })
}

fn parse_cron_field(field: &str, min: u32, max: u32) -> Result<Vec<bool>, String> {
    let mut allowed = vec![false; (max + 1) as usize];
    for part in field.split(',') {
        let (range_part, step) = if let Some((l, r)) = part.split_once('/') {
            let s: u32 = r
                .parse()
                .map_err(|_| format!("Invalid step '{r}' in '{field}'"))?;
            if s == 0 {
                return Err("Cron step cannot be 0".into());
            }
            (l, s)
        } else {
            (part, 1)
        };

        let (start, end) = if range_part == "*" {
            (min, max)
        } else if let Some((a, b)) = range_part.split_once('-') {
            let sa: u32 = a.parse().map_err(|_| format!("Invalid value '{a}'"))?;
            let sb: u32 = b.parse().map_err(|_| format!("Invalid value '{b}'"))?;
            (sa, sb)
        } else {
            let v: u32 = range_part
                .parse()
                .map_err(|_| format!("Invalid value '{range_part}'"))?;
            let v = if max == 6 && v == 7 { 0 } else { v };
            (v, v)
        };

        if start < min || end > max || start > end {
            return Err(format!("Value out of bounds [{min}..{max}] in '{field}'"));
        }
        let mut cur = start;
        while cur <= end {
            allowed[cur as usize] = true;
            cur = cur.saturating_add(step);
            if cur == end && step > 0 {
                allowed[cur as usize] = true;
                break;
            }
        }
    }
    Ok(allowed)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn converts_epoch_and_cron() {
        let info = unix_to_info(1_735_689_600);
        assert_eq!(info.iso8601_utc, "2025-01-01T00:00:00Z");
        let parsed = parse_timestamp_input("2025-01-01T00:00:00Z").unwrap();
        assert_eq!(parsed.unix_seconds, 1_735_689_600);

        let cron = explain_cron("*/15 * * * *", 1_735_689_600).unwrap();
        assert_eq!(cron.next_runs_utc.len(), 5);
        assert_eq!(cron.next_runs_utc[0], "2025-01-01T00:15:00Z");
    }
}
