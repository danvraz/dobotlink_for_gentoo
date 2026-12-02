//! Follows the language picked under Omarchy's Setup > Language.
//!
//! Catalogs are flat JSON objects from English source text to a translation.
//! A counted string maps to CLDR plural forms. The rules match Omarchy's
//! shell plural categories.

use std::collections::HashMap;
use std::fs;
use std::path::{Path, PathBuf};

use serde_json::Value;

const EN: &str = include_str!("../../i18n/en.json");
const DA: &str = include_str!("../../i18n/da.json");

#[derive(Clone, Debug)]
pub struct Strings {
    pub language: String,
    pub rtl: bool,
    decimal: char,
    values: HashMap<String, Value>,
}

impl Default for Strings {
    fn default() -> Self {
        Self::from_catalogs("en", &[("en", EN)], None)
    }
}

impl Strings {
    pub fn load_live() -> Self {
        let home = std::env::var_os("HOME").map(PathBuf::from).unwrap_or_default();
        let language_file = home.join(".config/omarchy/language");
        let registry = omarchy_root().join("default/i18n/locales.json");
        Self::load(&language_file, &[("en", EN), ("da", DA)], Some(&registry))
    }

    pub fn load(language_file: &Path, catalogs: &[(&str, &str)], registry: Option<&Path>) -> Self {
        let language = read_language(language_file);
        Self::from_catalogs(&language, catalogs, registry)
    }

    pub fn from_catalogs(language: &str, catalogs: &[(&str, &str)], registry: Option<&Path>) -> Self {
        let mut codes = vec!["en".to_string(), base_language(language).to_string(), language.to_string()];
        codes.dedup();
        let mut values = HashMap::new();
        for code in codes {
            let Some((_, text)) = catalogs.iter().find(|(name, _)| *name == code) else {
                continue;
            };
            let Ok(Value::Object(object)) = serde_json::from_str::<Value>(text) else {
                continue;
            };
            for (key, value) in object {
                if value.is_string() || value.is_object() {
                    values.insert(key, value);
                }
            }
        }
        let (rtl, decimal) = locale_format(language, registry);
        Self {
            language: language.to_string(),
            rtl,
            decimal,
            values,
        }
    }

    pub fn tr(&self, key: &str) -> String {
        match self.values.get(key) {
            Some(Value::String(text)) if !text.is_empty() => text.clone(),
            _ => key.to_string(),
        }
    }

    pub fn tr_args(&self, key: &str, args: &[&str]) -> String {
        let mut text = self.tr(key);
        for (index, arg) in args.iter().enumerate() {
            text = text.replace(&format!("%{}", index + 1), arg);
        }
        text
    }

    pub fn tr_n(&self, key: &str, count: i64) -> String {
        let form = plural_category(&self.language, count);
        let template = match self.values.get(key) {
            Some(Value::Object(forms)) => forms
                .get(form)
                .and_then(Value::as_str)
                .or_else(|| forms.get("other").and_then(Value::as_str))
                .unwrap_or(key),
            Some(Value::String(text)) => text.as_str(),
            _ => key,
        };
        template.replace("%n", &self.format_integer(count))
    }

    pub fn format_fixed(&self, value: f64, digits: usize) -> String {
        let text = format!("{value:.digits$}");
        let Some((whole, fraction)) = text.split_once('.') else {
            return self.map_digits(&text);
        };
        self.map_digits(&format!("{whole}{decimal}{fraction}", decimal = self.decimal))
    }

    fn format_integer(&self, value: i64) -> String {
        self.map_digits(&value.to_string())
    }

    fn map_digits(&self, text: &str) -> String {
        text.to_string()
    }

    pub fn decimal(&self) -> char {
        self.decimal
    }

    pub fn entries(&self) -> &HashMap<String, Value> {
        &self.values
    }
}

pub fn read_language(path: &Path) -> String {
    let Ok(text) = fs::read_to_string(path) else {
        return "en".to_string();
    };
    let code = text.lines().next().unwrap_or("").trim();
    if valid_language(code) {
        code.to_string()
    } else {
        "en".to_string()
    }
}

fn valid_language(code: &str) -> bool {
    let mut parts = code.split('-');
    let Some(base) = parts.next() else {
        return false;
    };
    if !(2..=3).contains(&base.len()) || !base.chars().all(|ch| ch.is_ascii_lowercase()) {
        return false;
    }
    match parts.next() {
        None => parts.next().is_none(),
        Some(region) => {
            region.len() == 2
                && region.chars().all(|ch| ch.is_ascii_alphabetic())
                && parts.next().is_none()
        }
    }
}

fn base_language(language: &str) -> &str {
    language.split('-').next().unwrap_or(language)
}

fn omarchy_root() -> PathBuf {
    std::env::var_os("OMARCHY_PATH")
        .map(PathBuf::from)
        .unwrap_or_else(|| PathBuf::from("/usr/share/omarchy"))
}

fn locale_format(language: &str, registry: Option<&Path>) -> (bool, char) {
    let Some(path) = registry else {
        return (false, '.');
    };
    let Ok(text) = fs::read_to_string(path) else {
        return (false, '.');
    };
    let Ok(Value::Object(locales)) = serde_json::from_str::<Value>(&text) else {
        return (false, '.');
    };
    let Some(Value::Object(entry)) = locales.get(language) else {
        return (false, '.');
    };
    let rtl = entry.get("direction").and_then(Value::as_str) == Some("rtl");
    let decimal = entry
        .get("decimal")
        .and_then(Value::as_str)
        .and_then(|text| text.chars().next())
        .unwrap_or('.');
    (rtl, decimal)
}

pub fn plural_category(language: &str, count: i64) -> &'static str {
    let n = count.unsigned_abs();
    let n10 = n % 10;
    let n100 = n % 100;
    let millions = n != 0 && n % 1_000_000 == 0;
    let teens = (12..=14).contains(&n100);
    let one_of = |codes: &[&str]| codes.iter().any(|code| *code == language);
    if one_of(&["ja", "ko", "zh-CN", "zh-TW", "th", "vi", "id", "ms"]) {
        return "other";
    }
    if one_of(&["hi", "bn", "fa", "si"]) {
        return if n <= 1 { "one" } else { "other" };
    }
    if one_of(&["fr", "pt-BR"]) {
        return if n <= 1 {
            "one"
        } else if millions {
            "many"
        } else {
            "other"
        };
    }
    if one_of(&["ca", "es-MX", "it", "pt"]) {
        return if n == 1 {
            "one"
        } else if millions {
            "many"
        } else {
            "other"
        };
    }
    if language == "fil" {
        return if n10 == 4 || n10 == 6 || n10 == 9 { "other" } else { "one" };
    }
    if language == "is" {
        return if n10 == 1 && n100 != 11 { "one" } else { "other" };
    }
    if one_of(&["cs", "sk"]) {
        return if n == 1 {
            "one"
        } else if (2..=4).contains(&n) {
            "few"
        } else {
            "other"
        };
    }
    if language == "pl" {
        return if n == 1 {
            "one"
        } else if (2..=4).contains(&n10) && !teens {
            "few"
        } else {
            "many"
        };
    }
    if one_of(&["ru", "uk"]) {
        return if n10 == 1 && n100 != 11 {
            "one"
        } else if (2..=4).contains(&n10) && !teens {
            "few"
        } else {
            "many"
        };
    }
    if one_of(&["hr", "sr"]) {
        return if n10 == 1 && n100 != 11 {
            "one"
        } else if (2..=4).contains(&n10) && !teens {
            "few"
        } else {
            "other"
        };
    }
    if language == "sl" {
        return if n100 == 1 {
            "one"
        } else if n100 == 2 {
            "two"
        } else if (3..=4).contains(&n100) {
            "few"
        } else {
            "other"
        };
    }
    if language == "lt" {
        return if (11..=19).contains(&n100) {
            "other"
        } else if n10 == 1 {
            "one"
        } else if n10 >= 2 {
            "few"
        } else {
            "other"
        };
    }
    if language == "lv" {
        return if n10 == 0 || (11..=19).contains(&n100) {
            "zero"
        } else if n10 == 1 {
            "one"
        } else {
            "other"
        };
    }
    if language == "ro" {
        return if n == 1 {
            "one"
        } else if n == 0 || (1..=19).contains(&n100) {
            "few"
        } else {
            "other"
        };
    }
    if language == "ar" {
        if n <= 2 {
            return match n {
                0 => "zero",
                1 => "one",
                _ => "two",
            };
        }
        return if (3..=10).contains(&n100) {
            "few"
        } else if n100 >= 11 {
            "many"
        } else {
            "other"
        };
    }
    if language == "he" {
        return match n {
            1 => "one",
            2 => "two",
            _ => "other",
        };
    }
    if language == "ga" {
        return match n {
            1 => "one",
            2 => "two",
            3..=6 => "few",
            7..=10 => "many",
            _ => "other",
        };
    }
    if n == 1 { "one" } else { "other" }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs;

    #[test]
    fn missing_language_file_is_english() {
        let dir = std::env::temp_dir().join(format!("dobotlink-i18n-{}", std::process::id()));
        let _ = fs::remove_dir_all(&dir);
        fs::create_dir_all(&dir).unwrap();
        let strings = Strings::load(&dir.join("language"), &[("en", EN)], None);
        assert_eq!(strings.language, "en");
        assert_eq!(strings.tr("Refresh"), "Refresh");
        let _ = fs::remove_dir_all(&dir);
    }

    #[test]
    fn regional_catalog_overrides_the_base_language() {
        let dir = std::env::temp_dir().join(format!("dobotlink-i18n-pt-{}", std::process::id()));
        let _ = fs::remove_dir_all(&dir);
        fs::create_dir_all(&dir).unwrap();
        fs::write(dir.join("language"), "pt-BR\n").unwrap();
        let catalogs = [
            ("en", r#"{"Save":"Save","Open":"Open"}"#),
            ("pt", r#"{"Save":"Guardar","Open":"Abrir"}"#),
            ("pt-BR", r#"{"Save":"Salvar"}"#),
        ];
        let strings = Strings::load(&dir.join("language"), &catalogs, None);
        assert_eq!(strings.language, "pt-BR");
        assert_eq!(strings.tr("Save"), "Salvar");
        assert_eq!(strings.tr("Open"), "Abrir");
        assert_eq!(strings.tr("Quit"), "Quit");
        let _ = fs::remove_dir_all(&dir);
    }

    #[test]
    fn danish_catalog_and_decimal_separator() {
        let dir = std::env::temp_dir().join(format!("dobotlink-i18n-da-{}", std::process::id()));
        let _ = fs::remove_dir_all(&dir);
        fs::create_dir_all(&dir).unwrap();
        fs::write(dir.join("language"), "da\n").unwrap();
        let registry = dir.join("locales.json");
        fs::write(&registry, r#"{"da":{"decimal":",","direction":"ltr"}}"#).unwrap();
        let strings = Strings::load(&dir.join("language"), &[("en", EN), ("da", DA)], Some(&registry));
        assert_eq!(strings.tr("No arm is attached"), "Ingen arm er tilsluttet");
        assert_eq!(strings.tr_n("%n devices", 1), "1 enhed");
        assert_eq!(strings.tr_n("%n devices", 3), "3 enheder");
        assert_eq!(strings.format_fixed(12.5, 1), "12,5");
        assert!(!strings.rtl);
        let _ = fs::remove_dir_all(&dir);
    }

    #[test]
    fn plural_categories_match_omarchy() {
        assert_eq!(plural_category("ru", 21), "one");
        assert_eq!(plural_category("ru", 22), "few");
        assert_eq!(plural_category("ru", 25), "many");
        assert_eq!(plural_category("ar", 11), "many");
        assert_eq!(plural_category("ja", 1), "other");
        assert_eq!(plural_category("en", 1), "one");
        assert_eq!(plural_category("en", 2), "other");
    }
}
