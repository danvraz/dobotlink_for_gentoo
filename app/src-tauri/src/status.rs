//! Reads the Go bridge snapshot from its private unix socket.
//! The request is a plain HTTP GET so this window does not open a device.

use std::io::{Read, Write};
use std::os::unix::net::UnixStream;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::time::Duration;

use serde::{Deserialize, Serialize};
use serde_json::Value;

#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Snapshot {
    pub version: String,
    pub lab_version: String,
    #[serde(default)]
    pub ports: Vec<Port>,
    #[serde(default)]
    pub initialization_writes: bool,
}

#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
pub struct Port {
    #[serde(rename = "portName")]
    pub name: String,
    #[serde(default)]
    pub description: String,
    #[serde(default)]
    pub status: String,
    #[serde(default)]
    pub model: String,
    #[serde(default)]
    pub pose: Option<Pose>,
    #[serde(default)]
    pub updated_at: Option<String>,
}

#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Pose {
    pub x: f64,
    pub y: f64,
    pub z: f64,
    pub r: f64,
    #[serde(default)]
    pub joint_angle: Vec<f64>,
}

pub fn default_socket() -> PathBuf {
    let runtime = std::env::var("XDG_RUNTIME_DIR").unwrap_or_else(|_| {
        let uid = current_uid();
        format!("/run/user/{uid}")
    });
    PathBuf::from(runtime).join("dobotlink-linux/control.sock")
}

pub fn fetch(socket: &Path) -> Result<Snapshot, String> {
    let mut stream = UnixStream::connect(socket).map_err(|_| "The bridge is not running.".to_string())?;
    stream
        .set_read_timeout(Some(Duration::from_millis(800)))
        .map_err(|err| err.to_string())?;
    stream
        .set_write_timeout(Some(Duration::from_millis(800)))
        .map_err(|err| err.to_string())?;
    stream
        .write_all(b"GET /status HTTP/1.1\r\nHost: dobotlink\r\nConnection: close\r\n\r\n")
        .map_err(|_| "The control socket did not answer.".to_string())?;
    let mut body = Vec::new();
    stream
        .take(256 * 1024 + 1)
        .read_to_end(&mut body)
        .map_err(|_| "The control socket did not answer.".to_string())?;
    if body.len() > 256 * 1024 {
        return Err("The control socket did not answer.".to_string());
    }
    let text = String::from_utf8(body).map_err(|_| "The control socket did not answer.".to_string())?;
    let Some((head, payload)) = text.split_once("\r\n\r\n") else {
        return Err("The control socket did not answer.".to_string());
    };
    let status_line = head.lines().next().unwrap_or("");
    if !status_line.contains(" 200 ") && !status_line.ends_with(" 200") {
        return Err("The control socket did not answer.".to_string());
    }
    let snapshot: Snapshot = serde_json::from_str(payload.trim())
        .map_err(|_| "The control socket did not answer.".to_string())?;
    if snapshot.version.is_empty() {
        return Err("The control socket did not answer.".to_string());
    }
    Ok(snapshot)
}

pub fn start_bridge() -> Result<(), String> {
    let mut command = Command::new("systemctl");
    command
        .args(["--user", "start", "dobotlink-linux.service"])
        .stdin(Stdio::null());
    if std::env::var_os("XDG_RUNTIME_DIR").is_none() {
        command.env("XDG_RUNTIME_DIR", format!("/run/user/{}", current_uid()));
    }
    let output = command.output().map_err(|err| format!("The bridge is not running. {err}"))?;
    if output.status.success() {
        return Ok(());
    }
    let detail = String::from_utf8_lossy(&output.stderr).trim().to_string();
    if detail.is_empty() {
        Err("The bridge is not running.".to_string())
    } else {
        Err(detail)
    }
}

// Sends a command to the bridge control socket (POST /command) and returns the
// decoded JSON `result`, or the bridge's `error` string when one is present.
pub fn command(socket: &Path, method: &str, params: &Value) -> Result<Value, String> {
    let mut stream = UnixStream::connect(socket)
        .map_err(|_| "The bridge is not running.".to_string())?;
    stream
        .set_read_timeout(Some(Duration::from_millis(800)))
        .map_err(|err| err.to_string())?;
    stream
        .set_write_timeout(Some(Duration::from_millis(800)))
        .map_err(|err| err.to_string())?;

    let body = serde_json::to_string(&serde_json::json!({"method": method, "params": params}))
        .map_err(|err| err.to_string())?;
    let request = format!(
        "POST /command HTTP/1.1\r\nHost: dobotlink\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",
        body.len(),
        body
    );
    stream
        .write_all(request.as_bytes())
        .map_err(|_| "The control socket did not answer.".to_string())?;

    let mut body = Vec::new();
    stream
        .take(256 * 1024 + 1)
        .read_to_end(&mut body)
        .map_err(|_| "The control socket did not answer.".to_string())?;
    if body.len() > 256 * 1024 {
        return Err("The control socket did not answer.".to_string());
    }
    let text = String::from_utf8(body).map_err(|_| "The control socket did not answer.".to_string())?;
    let Some((head, payload)) = text.split_once("\r\n\r\n") else {
        return Err("The control socket did not answer.".to_string());
    };
    let status_line = head.lines().next().unwrap_or("");
    if !status_line.contains(" 200 ") && !status_line.ends_with(" 200") {
        return Err(format!("The bridge rejected the command: {status_line}"));
    }
    let parsed: Value = serde_json::from_str(payload.trim())
        .map_err(|_| "The control socket did not answer.".to_string())?;
    if let Some(err) = parsed.get("error") {
        return Err(err.as_str().unwrap_or("command rejected").to_string());
    }
    Ok(parsed.get("result").cloned().unwrap_or(Value::Null))
}

fn current_uid() -> u32 {
    std::fs::read_to_string("/proc/self/status")
        .ok()
        .and_then(|text| {
            text.lines().find_map(|line| {
                let rest = line.strip_prefix("Uid:")?;
                rest.split_whitespace().next()?.parse().ok()
            })
        })
        .unwrap_or(0)
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::{Read, Write};
    use std::os::unix::net::UnixListener;
    use std::thread;

    #[test]
    fn reads_a_status_snapshot_from_the_unix_socket() {
        let dir = std::env::temp_dir().join(format!("dobotlink-status-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        std::fs::create_dir_all(&dir).unwrap();
        let socket = dir.join("control.sock");
        let listener = UnixListener::bind(&socket).unwrap();
        let server = thread::spawn(move || {
            let (mut stream, _) = listener.accept().unwrap();
            let mut request = [0; 256];
            let _ = stream.read(&mut request);
            let body = r#"{"version":"0.1.0","labVersion":"6.7.8","ports":[{"portName":"ttyUSB0","description":"CP210x","status":"connected","model":"Magician","pose":{"x":1.5,"y":2,"z":3,"r":4,"jointAngle":[0,1]}}],"initializationWrites":false}"#;
            let response = format!(
                "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
                body.len()
            );
            stream.write_all(response.as_bytes()).unwrap();
        });
        let snapshot = fetch(&socket).unwrap();
        server.join().unwrap();
        assert_eq!(snapshot.version, "0.1.0");
        assert_eq!(snapshot.lab_version, "6.7.8");
        assert_eq!(snapshot.ports[0].name, "ttyUSB0");
        assert_eq!(snapshot.ports[0].model, "Magician");
        assert_eq!(snapshot.ports[0].pose.as_ref().unwrap().x, 1.5);
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn a_missing_socket_reports_the_bridge_is_down() {
        let missing = std::env::temp_dir().join(format!(
            "dobotlink-missing-{}-{}.sock",
            std::process::id(),
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap()
                .as_nanos()
        ));
        let error = fetch(&missing).unwrap_err();
        assert_eq!(error, "The bridge is not running.");
    }
}