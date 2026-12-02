//! Reports a serial node the window cannot open. Discovery itself stays in
//! the bridge; this only explains a permission failure that would otherwise
//! look like a missing arm.

use std::fs;
use std::os::unix::fs::MetadataExt;
use std::path::Path;

#[derive(Clone, Debug, PartialEq, Eq, serde::Serialize)]
pub struct BlockedDevice {
    pub path: String,
    pub group: String,
}

pub fn permission_blocks() -> Vec<BlockedDevice> {
    let (uid, groups) = current_identity();
    let Ok(entries) = fs::read_dir("/dev") else {
        return Vec::new();
    };
    let mut blocked = Vec::new();
    for entry in entries.flatten() {
        let name = entry.file_name();
        let Some(name) = name.to_str() else {
            continue;
        };
        if !name.starts_with("ttyUSB") && !name.starts_with("ttyACM") {
            continue;
        }
        let Ok(meta) = entry.metadata() else {
            continue;
        };
        if lacks_read_write(meta.mode(), meta.uid(), meta.gid(), uid, &groups) {
            blocked.push(BlockedDevice {
                path: format!("/dev/{name}"),
                group: group_name(meta.gid()),
            });
        }
    }
    blocked.sort_by(|left, right| left.path.cmp(&right.path));
    blocked
}

pub fn lacks_read_write(mode: u32, owner: u32, group: u32, uid: u32, groups: &[u32]) -> bool {
    let mode = mode & 0o777;
    if uid == 0 {
        return false;
    }
    if uid == owner {
        return mode & 0o600 != 0o600;
    }
    if groups.contains(&group) {
        return mode & 0o060 != 0o060;
    }
    mode & 0o006 != 0o006
}

pub fn current_identity() -> (u32, Vec<u32>) {
    let Ok(text) = fs::read_to_string("/proc/self/status") else {
        return (0, Vec::new());
    };
    let mut uid = 0;
    let mut groups = Vec::new();
    for line in text.lines() {
        if let Some(rest) = line.strip_prefix("Uid:") {
            uid = rest
                .split_whitespace()
                .next()
                .and_then(|value| value.parse().ok())
                .unwrap_or(0);
        }
        if let Some(rest) = line.strip_prefix("Groups:") {
            groups = rest.split_whitespace().filter_map(|value| value.parse().ok()).collect();
        }
    }
    (uid, groups)
}

pub fn group_name(gid: u32) -> String {
    group_name_in(Path::new("/etc/group"), gid)
}

fn group_name_in(path: &Path, gid: u32) -> String {
    let Ok(text) = fs::read_to_string(path) else {
        return gid.to_string();
    };
    for line in text.lines() {
        let mut parts = line.split(':');
        let name = parts.next().unwrap_or("");
        let _password = parts.next();
        if parts.next() == Some(&gid.to_string()) && !name.is_empty() {
            return name.to_string();
        }
    }
    gid.to_string()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn group_owner_can_open_a_uucp_node() {
        assert!(!lacks_read_write(0o660, 0, 986, 1000, &[1000, 986]));
        assert!(lacks_read_write(0o660, 0, 986, 1000, &[1000]));
    }

    #[test]
    fn looks_up_a_group_name() {
        let dir = std::env::temp_dir().join(format!("dobotlink-group-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("group");
        std::fs::write(&path, "uucp:x:986:\ndialout:x:20:\n").unwrap();
        assert_eq!(group_name_in(&path, 986), "uucp");
        assert_eq!(group_name_in(&path, 7), "7");
        let _ = std::fs::remove_dir_all(&dir);
    }
}
