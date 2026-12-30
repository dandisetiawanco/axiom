use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct ColorConversions {
    pub hex: String,
    pub rgb: String,
    pub hsl: String,
    pub oklch: String,
    pub r: u8,
    pub g: u8,
    pub b: u8,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct ContrastReport {
    pub ratio: f64,
    pub normal_aa: bool,
    pub large_aa: bool,
    pub normal_aaa: bool,
}

pub fn parse_hex_color(input: &str) -> Result<(u8, u8, u8), String> {
    let s = input.trim().trim_start_matches('#');
    let expanded = match s.len() {
        3 => {
            let mut out = String::with_capacity(6);
            for ch in s.chars() {
                out.push(ch);
                out.push(ch);
            }
            out
        }
        6 => s.to_string(),
        _ => return Err("Expected 3 or 6 hex digits (e.g. #0866FF)".into()),
    };
    let r = u8::from_str_radix(&expanded[0..2], 16).map_err(|_| "Invalid red hex")?;
    let g = u8::from_str_radix(&expanded[2..4], 16).map_err(|_| "Invalid green hex")?;
    let b = u8::from_str_radix(&expanded[4..6], 16).map_err(|_| "Invalid blue hex")?;
    Ok((r, g, b))
}

pub fn convert_hex_color(input: &str) -> Result<ColorConversions, String> {
    let (r, g, b) = parse_hex_color(input)?;
    let rf = r as f64 / 255.0;
    let gf = g as f64 / 255.0;
    let bf = b as f64 / 255.0;

    // HSL
    let max = rf.max(gf).max(bf);
    let min = rf.min(gf).min(bf);
    let l = (max + min) / 2.0;
    let d = max - min;
    let (h, s) = if d.abs() < 1e-9 {
        (0.0, 0.0)
    } else {
        let s = if l > 0.5 {
            d / (2.0 - max - min)
        } else {
            d / (max + min)
        };
        let mut h = if (max - rf).abs() < 1e-9 {
            (gf - bf) / d + if gf < bf { 6.0 } else { 0.0 }
        } else if (max - gf).abs() < 1e-9 {
            (bf - rf) / d + 2.0
        } else {
            (rf - gf) / d + 4.0
        };
        h *= 60.0;
        (h, s)
    };

    // sRGB -> Linear -> OKLab -> OKLCH (Bjorn Ottosson exact matrices)
    let lr = srgb_to_linear(rf);
    let lg = srgb_to_linear(gf);
    let lb = srgb_to_linear(bf);

    let l_ = (0.4122214708 * lr + 0.5363325363 * lg + 0.0514459929 * lb).cbrt();
    let m_ = (0.2119034982 * lr + 0.6806995451 * lg + 0.1073969566 * lb).cbrt();
    let s_ = (0.0883024619 * lr + 0.2817188376 * lg + 0.6299787005 * lb).cbrt();

    let ok_l = 0.2104542553 * l_ + 0.7936177850 * m_ - 0.0040720468 * s_;
    let ok_a = 1.9779984951 * l_ - 2.4285922050 * m_ + 0.4505937099 * s_;
    let ok_b = 0.0259040371 * l_ + 0.7827717662 * m_ - 0.8086757660 * s_;

    let c = (ok_a * ok_a + ok_b * ok_b).sqrt();
    let mut ok_h = ok_b.atan2(ok_a).to_degrees();
    if ok_h < 0.0 {
        ok_h += 360.0;
    }

    Ok(ColorConversions {
        hex: format!("#{r:02X}{g:02X}{b:02X}"),
        rgb: format!("rgb({r}, {g}, {b})"),
        hsl: format!("hsl({h:.0}, {:.0}%, {:.0}%)", s * 100.0, l * 100.0),
        oklch: format!("oklch({:.3} {:.3} {:.1})", ok_l, c, ok_h),
        r,
        g,
        b,
    })
}

pub fn wcag_contrast(fg_hex: &str, bg_hex: &str) -> Result<ContrastReport, String> {
    let fg = parse_hex_color(fg_hex)?;
    let bg = parse_hex_color(bg_hex)?;
    let l1 = relative_luminance(fg);
    let l2 = relative_luminance(bg);
    let (hi, lo) = if l1 >= l2 { (l1, l2) } else { (l2, l1) };
    let ratio = (hi + 0.05) / (lo + 0.05);
    Ok(ContrastReport {
        ratio,
        normal_aa: ratio >= 4.5,
        large_aa: ratio >= 3.0,
        normal_aaa: ratio >= 7.0,
    })
}

fn srgb_to_linear(c: f64) -> f64 {
    if c <= 0.03928 {
        c / 12.92
    } else {
        ((c + 0.055) / 1.055).powf(2.4)
    }
}

fn relative_luminance((r, g, b): (u8, u8, u8)) -> f64 {
    0.2126 * srgb_to_linear(r as f64 / 255.0)
        + 0.7152 * srgb_to_linear(g as f64 / 255.0)
        + 0.0722 * srgb_to_linear(b as f64 / 255.0)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn matches_wcag_math_for_meta_blue() {
        let c = wcag_contrast("#FFFFFF", "#0866FF").unwrap();
        assert!((c.ratio - 4.82).abs() < 0.05);
        assert!(c.normal_aa);

        let conv = convert_hex_color("#0866FF").unwrap();
        assert_eq!(conv.hex, "#0866FF");
        assert!(conv.oklch.starts_with("oklch("));
    }
}
