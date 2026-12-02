//! Omarchy accent, palette, and Hyprland window rounding.
//!
//! Theme watching follows Omacut (MIT, David Heinemeier Hansson): read
//! `accent` from the live theme file and fall back to `#FFD60A`.

use std::collections::HashMap;
use std::fs;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::thread;
use std::time::{Duration, Instant};

pub const FALLBACK_ACCENT: u32 = 0xFFD6_0A;

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Palette {
    pub accent: u32,
    pub accent_foreground: u32,
    pub background: u32,
    pub dark_background: u32,
    pub lighter_background: u32,
    pub foreground: u32,
    pub muted: u32,
    pub green: u32,
    pub yellow: u32,
    pub red: u32,
    pub selection: u32,
    pub radius: i32,
}

impl Default for Palette {
    fn default() -> Self {
        Self {
            accent: FALLBACK_ACCENT,
            accent_foreground: accent_foreground(FALLBACK_ACCENT),
            background: 0x0A0A_0A,
            dark_background: 0x0606_06,
            lighter_background: 0x1716_14,
            foreground: 0xEDE8_DC,
            muted: 0x6F6A_61,
            green: 0x2FA9_68,
            yellow: 0xD9A4_41,
            red: 0xD828_1C,
            selection: 0x2A15_12,
            radius: 0,
        }
    }
}

impl Palette {
    pub fn from_toml(text: &str, radius: i32) -> Self {
        let colors = parse_colors(text);
        let mut palette = Self::default();
        palette.accent = colors.get("accent").copied().unwrap_or(FALLBACK_ACCENT);
        palette.accent_foreground = accent_foreground(palette.accent);
        copy(&mut palette.background, &colors, "background");
        copy(&mut palette.dark_background, &colors, "dark_background");
        copy(&mut palette.lighter_background, &colors, "lighter_background");
        copy(&mut palette.foreground, &colors, "foreground");
        copy(&mut palette.muted, &colors, "muted");
        copy(&mut palette.green, &colors, "green");
        copy(&mut palette.yellow, &colors, "yellow");
        copy(&mut palette.red, &colors, "red");
        copy(&mut palette.selection, &colors, "selection");
        palette.radius = radius.max(0);
        palette
    }

    pub fn load(path: &Path, radius: Option<i32>) -> Self {
        let text = fs::read_to_string(path).unwrap_or_default();
        Self::from_toml(&text, radius.unwrap_or(0))
    }
}

fn copy(slot: &mut u32, colors: &HashMap<String, u32>, key: &str) {
    if let Some(value) = colors.get(key) {
        *slot = *value;
    }
}

pub fn accent_foreground(hex: u32) -> u32 {
    let linear = |channel: u32| {
        let value = channel as f64 / 255.0;
        if value <= 0.04045 {
            value / 12.92
        } else {
            ((value + 0.055) / 1.055).powf(2.4)
        }
    };
    let red = linear((hex >> 16) & 0xff);
    let green = linear((hex >> 8) & 0xff);
    let blue = linear(hex & 0xff);
    let luminance = 0.2126 * red + 0.7152 * green + 0.0722 * blue;
    if luminance > 0.179 {
        0x0000_00
    } else {
        0xFFFF_FF
    }
}

pub fn parse_colors(text: &str) -> HashMap<String, u32> {
    let mut colors = HashMap::new();
    for line in text.lines() {
        let line = line.trim();
        if line.is_empty() || line.starts_with('#') {
            continue;
        }
        let Some((key, value)) = line.split_once('=') else {
            continue;
        };
        let value = value.trim().trim_matches(|ch| ch == '"' || ch == '\'');
        if let Some(hex) = parse_hex(value) {
            colors.insert(key.trim().to_string(), hex);
        }
    }
    colors
}

pub fn parse_hex(text: &str) -> Option<u32> {
    let text = text.trim().strip_prefix('#')?;
    if text.len() != 6 || !text.chars().all(|ch| ch.is_ascii_hexdigit()) {
        return None;
    }
    u32::from_str_radix(text, 16).ok()
}

pub fn read_rounding(text: &str) -> Option<i32> {
    let value: serde_json::Value = serde_json::from_str(text).ok()?;
    let rounding = value.get("int")?.as_i64()?;
    if !(0..=4096).contains(&rounding) {
        return None;
    }
    i32::try_from(rounding).ok()
}

pub fn theme_path() -> PathBuf {
    let home = std::env::var_os("HOME").map(PathBuf::from).unwrap_or_default();
    home.join(".local/state/omarchy/current/theme/colors.toml")
}

/// Asks Hyprland for the effective corner radius. Without Hyprland the
/// corners stay sharp, which is Omarchy's default.
pub fn query_rounding() -> Option<i32> {
    if std::env::var_os("HYPRLAND_INSTANCE_SIGNATURE").is_none() {
        return None;
    }
    let mut child = Command::new("hyprctl")
        .args(["-j", "getoption", "decoration:rounding"])
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    let started = Instant::now();
    loop {
        match child.try_wait() {
            Ok(Some(status)) => {
                if !status.success() {
                    return None;
                }
                let mut output = String::new();
                if let Some(stdout) = child.stdout.as_mut() {
                    use std::io::Read;
                    stdout.read_to_string(&mut output).ok()?;
                }
                return read_rounding(&output);
            }
            Ok(None) if started.elapsed() > Duration::from_millis(500) => {
                let _ = child.kill();
                let _ = child.wait();
                return None;
            }
            Ok(None) => thread::sleep(Duration::from_millis(20)),
            Err(_) => return None,
        }
    }
}

pub fn load_live() -> Palette {
    Palette::load(&theme_path(), query_rounding())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn missing_theme_uses_the_fallback_accent() {
        let palette = Palette::from_toml("", 0);
        assert_eq!(palette.accent, FALLBACK_ACCENT);
        assert_eq!(palette.accent_foreground, 0x0000_00);
        assert_eq!(palette.radius, 0);
    }

    #[test]
    fn reads_accent_and_picks_a_readable_foreground() {
        let palette = Palette::from_toml("accent = \"#112233\"\nbackground = \"#010101\"\n", 0);
        assert_eq!(palette.accent, 0x1122_33);
        assert_eq!(palette.accent_foreground, 0xFFFF_FF);
        assert_eq!(palette.background, 0x0101_01);
    }

    #[test]
    fn yellow_accent_uses_black_text() {
        assert_eq!(accent_foreground(0xFFD6_0A), 0x0000_00);
        assert_eq!(accent_foreground(0x1122_33), 0xFFFF_FF);
    }

    #[test]
    fn reads_hyprland_rounding() {
        assert_eq!(read_rounding("{\"int\":6}"), Some(6));
        assert_eq!(read_rounding("{\"int\":0}"), Some(0));
        assert_eq!(read_rounding("{\"int\":-1}"), None);
        assert_eq!(read_rounding("nope"), None);
    }
}
