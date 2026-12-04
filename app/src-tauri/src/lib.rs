pub mod i18n;
pub mod serial;
pub mod status;
pub mod theme;

use std::collections::HashMap;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use serde::Serialize;
use tauri::{Emitter, Manager, State};

use i18n::Strings;
use serial::BlockedDevice;
use status::{Port, Pose, Snapshot};
use theme::Palette;

const JOINT_NAMES: [&str; 5] = ["Base", "Shoulder", "Elbow", "Wrist", "Gripper"];
const MOTION_THRESHOLD: f64 = 0.05;
const MOTION_HOLD: Duration = Duration::from_millis(900);
const POLL_INTERVAL: Duration = Duration::from_millis(300);

const COLOR_NOT_CONNECTED: &str = "#D8281C";
const COLOR_CONNECTED_MOVING: &str = "#00BFFF";
const COLOR_CONNECTED_IDLE: &str = "#2F6A61";

#[derive(Clone, Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct UiPalette {
    pub accent: String,
    pub accent_foreground: String,
    pub background: String,
    pub dark_background: String,
    pub lighter_background: String,
    pub foreground: String,
    pub muted: String,
    pub green: String,
    pub yellow: String,
    pub red: String,
    pub selection: String,
    pub radius: i32,
}

impl From<&Palette> for UiPalette {
    fn from(palette: &Palette) -> Self {
        Self {
            accent: hex_css(palette.accent),
            accent_foreground: hex_css(palette.accent_foreground),
            background: hex_css(palette.background),
            dark_background: hex_css(palette.dark_background),
            lighter_background: hex_css(palette.lighter_background),
            foreground: hex_css(palette.foreground),
            muted: hex_css(palette.muted),
            green: hex_css(palette.green),
            yellow: hex_css(palette.yellow),
            red: hex_css(palette.red),
            selection: hex_css(palette.selection),
            radius: palette.radius,
        }
    }
}

fn hex_css(value: u32) -> String {
    format!("#{value:06X}")
}

#[derive(Clone, Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct UiStrings {
    pub language: String,
    pub rtl: bool,
    pub decimal: String,
    pub entries: HashMap<String, serde_json::Value>,
}

impl From<&Strings> for UiStrings {
    fn from(strings: &Strings) -> Self {
        Self {
            language: strings.language.clone(),
            rtl: strings.rtl,
            decimal: strings.decimal().to_string(),
            entries: strings.entries().clone(),
        }
    }
}

#[derive(Clone, Debug, Serialize, PartialEq)]
#[serde(rename_all = "camelCase")]
pub struct JointView {
    pub index: usize,
    pub name: String,
    pub angle: f64,
    pub is_moving: bool,
    pub is_connected: bool,
    pub state: String,
    pub color: String,
}

#[derive(Clone, Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct DeviceView {
    pub port_name: String,
    pub description: String,
    pub status: String,
    pub model: String,
    pub pose: Option<Pose>,
    pub updated_at: Option<String>,
    pub is_moving: bool,
    pub joints: Vec<JointView>,
}

#[derive(Clone, Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct BridgePayload {
    pub online: bool,
    pub snapshot: Option<Snapshot>,
    pub devices: Vec<DeviceView>,
    pub error: Option<String>,
    pub blocked: Vec<BlockedDevice>,
    pub palette: UiPalette,
    pub strings: UiStrings,
    pub demo_mode: bool,
    pub demo_joints: Vec<JointView>,
}

#[derive(Clone, Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct SchematicData {
    pub status: String,
    pub port_name: Option<String>,
    pub model: Option<String>,
    pub pose: Option<Pose>,
    pub joints: Vec<JointView>,
}

#[derive(Default)]
struct PortMotion {
    last_pose: Option<Pose>,
    joint_moved_at: [Option<Instant>; 5],
}

#[derive(Default)]
pub struct MotionTracker {
    ports: HashMap<String, PortMotion>,
}

impl MotionTracker {
    pub fn evaluate_ports(&mut self, ports: &[Port], now: Instant) -> Vec<DeviceView> {
        self.ports
            .retain(|name, _| ports.iter().any(|p| p.name == *name && p.status == "connected"));

        ports
            .iter()
            .map(|port| {
                let connected = port.status == "connected";
                let joints = if connected {
                    let motion = self.ports.entry(port.name.clone()).or_default();
                    update_port_motion(motion, port.pose.as_ref(), now)
                } else {
                    self.ports.remove(&port.name);
                    disconnected_joints()
                };
                let is_moving = joints.iter().any(|j| j.is_moving);
                DeviceView {
                    port_name: port.name.clone(),
                    description: port.description.clone(),
                    status: port.status.clone(),
                    model: port.model.clone(),
                    pose: port.pose.clone(),
                    updated_at: port.updated_at.clone(),
                    is_moving,
                    joints,
                }
            })
            .collect()
    }
}

fn update_port_motion(motion: &mut PortMotion, pose: Option<&Pose>, now: Instant) -> Vec<JointView> {
    let angles = extract_joint_angles(pose);

    if let (Some(prev), Some(curr)) = (&motion.last_pose, pose) {
        let prev_angles = extract_joint_angles(Some(prev));
        for i in 0..4 {
            if (angles[i] - prev_angles[i]).abs() > MOTION_THRESHOLD {
                motion.joint_moved_at[i] = Some(now);
            }
        }
        let cartesian_moved = (curr.x - prev.x).abs() > MOTION_THRESHOLD
            || (curr.y - prev.y).abs() > MOTION_THRESHOLD
            || (curr.z - prev.z).abs() > MOTION_THRESHOLD;
        if cartesian_moved && motion.joint_moved_at[..4].iter().all(Option::is_none) {
            motion.joint_moved_at[1] = Some(now);
            motion.joint_moved_at[2] = Some(now);
        }
        if (curr.r - prev.r).abs() > MOTION_THRESHOLD {
            motion.joint_moved_at[3] = Some(now);
            motion.joint_moved_at[4] = Some(now);
        }
    }

    motion.last_pose = pose.cloned();

    (0..JOINT_NAMES.len())
        .map(|index| {
            let is_moving = motion.joint_moved_at[index]
                .is_some_and(|at| now.saturating_duration_since(at) <= MOTION_HOLD);
            let state = if is_moving {
                "connected_moving"
            } else {
                "connected_idle"
            };
            let color = if is_moving {
                COLOR_CONNECTED_MOVING
            } else {
                COLOR_CONNECTED_IDLE
            };
            JointView {
                index,
                name: JOINT_NAMES[index].to_string(),
                angle: angles[index],
                is_moving,
                is_connected: true,
                state: state.to_string(),
                color: color.to_string(),
            }
        })
        .collect()
}

fn extract_joint_angles(pose: Option<&Pose>) -> [f64; 5] {
    let mut angles = [0.0; 5];
    let Some(pose) = pose else {
        return angles;
    };
    for (idx, angle) in angles.iter_mut().enumerate().take(4) {
        *angle = pose.joint_angle.get(idx).copied().unwrap_or(0.0);
    }
    angles[4] = pose.r;
    angles
}

pub fn disconnected_joints() -> Vec<JointView> {
    JOINT_NAMES
        .iter()
        .enumerate()
        .map(|(index, name)| JointView {
            index,
            name: (*name).to_string(),
            angle: 0.0,
            is_moving: false,
            is_connected: false,
            state: "not_connected".to_string(),
            color: COLOR_NOT_CONNECTED.to_string(),
        })
        .collect()
}

pub struct AppState {
    pub socket: PathBuf,
    pub tracker: Arc<Mutex<MotionTracker>>,
    pub demo_mode: AtomicBool,
    pub demo_angles: Arc<Mutex<[f64; 4]>>,
}

pub fn collect_payload(state: &AppState) -> BridgePayload {
    let fetched = status::fetch(&state.socket);
    let blocked = serial::permission_blocks();
    let palette = UiPalette::from(&theme::load_live());
    let strings = UiStrings::from(&Strings::load_live());
    let demo_mode = state.demo_mode.load(Ordering::Relaxed);
    let demo_angles = *state.demo_angles.lock().expect("demo angles mutex poisoned");

    // Build demo joint views from local demo angles
    let demo_joints: Vec<JointView> = JOINT_NAMES
        .iter()
        .enumerate()
        .take(4)
        .map(|(index, name)| JointView {
            index,
            name: (*name).to_string(),
            angle: demo_angles[index],
            is_moving: false,
            is_connected: demo_mode,
            state: if demo_mode { "connected_idle" } else { "not_connected" },
            color: if demo_mode {
                COLOR_CONNECTED_IDLE.to_string()
            } else {
                COLOR_NOT_CONNECTED.to_string()
            },
        })
        .chain(std::iter::once(JointView {
            index: 4,
            name: JOINT_NAMES[4].to_string(),
            angle: 0.0,
            is_moving: false,
            is_connected: false,
            state: "not_connected".to_string(),
            color: COLOR_NOT_CONNECTED.to_string(),
        }))
        .collect();

    match fetched {
        Ok(snapshot) => {
            let devices = {
                let mut guard = tracker.lock().expect("motion tracker mutex poisoned");
                guard.evaluate_ports(&snapshot.ports, Instant::now())
            };
            BridgePayload {
                online: true,
                snapshot: Some(snapshot),
                devices,
                error: None,
                blocked,
                palette,
                strings,
                demo_mode,
                demo_joints,
            }
        }
        Err(error) => {
            let mut guard = tracker.lock().expect("motion tracker mutex poisoned");
            guard.ports.clear();
            BridgePayload {
                online: false,
                snapshot: None,
                devices: Vec::new(),
                error: Some(error),
                blocked,
                palette,
                strings,
                demo_mode,
                demo_joints,
            }
        }
    }
}

#[tauri::command]
fn get_app_state(state: State<'_, AppState>) -> BridgePayload {
    collect_payload(&state)
}

#[tauri::command]
fn refresh_state(state: State<'_, AppState>) -> BridgePayload {
    collect_payload(&state)
}

#[tauri::command]
fn start_bridge_service(state: State<'_, AppState>) -> Result<BridgePayload, String> {
    status::start_bridge()?;
    Ok(collect_payload(&state))
}

// move_joint issues a Dobot Protocol 2 SetPTPCmd (ID 84, absolute joint-angle
// mode 2) to the named connected device through the bridge control socket.
// Requires the bridge to be started with --initialization-writes. In demo mode
// (no physical Dobot), the angles are stored locally so the digital twin can
// be animated without hardware.
#[tauri::command]
fn move_joint(
    state: State<'_, AppState>,
    port_name: String,
    mode: u8,
    j1: f64,
    j2: f64,
    j3: f64,
    j4: f64,
) -> Result<bool, String> {
    let demo_mode = state.demo_mode.load(Ordering::Relaxed);
    if demo_mode {
        // Update local demo angles for the digital twin
        let mut angles = state.demo_angles.lock().expect("demo angles mutex poisoned");
        angles[0] = j1;
        angles[1] = j2;
        angles[2] = j3;
        angles[3] = j4;
        return Ok(true);
    }
    let params = serde_json::json!({
        "portName": port_name,
        "mode": mode,
        "j1": j1,
        "j2": j2,
        "j3": j3,
        "j4": j4,
    });
    status::command(&state.socket, "MoveToJoint", &params)?;
    Ok(true)
}

// set_demo_mode toggles demo/simulation mode. When enabled, joint sliders
// animate the digital twin locally without requiring a physical Dobot or the
// bridge to be running with --initialization-writes.
#[tauri::command]
fn set_demo_mode(state: State<'_, AppState>, enabled: bool) -> Result<bool, String> {
    state.demo_mode.store(enabled, Ordering::Relaxed);
    Ok(true)
}

#[tauri::command]
fn get_schematic_data(
    state: State<'_, AppState>,
    port_name: Option<String>,
) -> SchematicData {
    let payload = collect_payload(&state);
    let selected = port_name
        .as_deref()
        .and_then(|name| payload.devices.iter().find(|d| d.port_name == name))
        .or_else(|| payload.devices.iter().find(|d| d.status == "connected"))
        .or_else(|| payload.devices.first());

    if payload.demo_mode {
        // Demo mode: always return local demo joints
        return SchematicData {
            status: "demo".to_string(),
            port_name: None,
            model: Some("Demo".to_string()),
            pose: None,
            joints: payload.demo_joints.clone(),
        };
    }

    match selected {
        Some(device) => SchematicData {
            status: device.status.clone(),
            port_name: Some(device.port_name.clone()),
            model: Some(if device.model.is_empty() {
                device.description.clone()
            } else {
                device.model.clone()
            }),
            pose: device.pose.clone(),
            joints: device.joints.clone(),
        },
        None => SchematicData {
            status: if payload.online {
                "no_device".to_string()
            } else {
                "offline".to_string()
            },
            port_name: None,
            model: None,
            pose: None,
            joints: if payload.demo_mode {
                payload.demo_joints.clone()
            } else {
                disconnected_joints()
            },
        },
    }
}

#[tauri::command]
fn quit_app(app: tauri::AppHandle) {
    app.exit(0);
}

pub fn run_gui(socket: PathBuf) -> Result<(), String> {
    let tracker = Arc::new(Mutex::new(MotionTracker::default()));
    let stop_flag = Arc::new(AtomicBool::new(false));
    let demo_angles = Arc::new(Mutex::new([0.0; 4]));

    let state = AppState {
        socket: socket.clone(),
        tracker: Arc::clone(&tracker),
        demo_mode: AtomicBool::new(false),
        demo_angles: Arc::clone(&demo_angles),
    };

    let poll_state = AppState {
        socket,
        tracker,
        demo_mode: state.demo_mode.clone(),
        demo_angles,
    };

    tauri::Builder::default()
        .manage(state)
        .invoke_handler(tauri::generate_handler![
            get_app_state,
            refresh_state,
            start_bridge_service,
            move_joint,
            set_demo_mode,
            get_schematic_data,
            quit_app,
        ])
        .setup(move |app| {
            if cfg!(debug_assertions) {
                app.handle().plugin(
                    tauri_plugin_log::Builder::default()
                        .level(log::LevelFilter::Info)
                        .build(),
                )?;
            }

            let app_handle = app.handle().clone();
            let thread_stop = Arc::clone(&poll_stop);
            std::thread::spawn(move || {
                while !thread_stop.load(Ordering::Relaxed) {
                    let payload = collect_payload(&poll_state);
                    let _ = app_handle.emit("bridge-state-updated", &payload);
                    std::thread::sleep(POLL_INTERVAL);
                }
            });

            if let Some(window) = app.get_webview_window("main") {
                let close_stop = Arc::clone(&stop_flag);
                window.on_window_event(move |event| {
                    if matches!(event, tauri::WindowEvent::Destroyed) {
                        close_stop.store(true, Ordering::Relaxed);
                    }
                });
            }

            Ok(())
        })
        .run(tauri::generate_context!())
        .map_err(|err| err.to_string())
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::{Read, Write};
    use std::os::unix::net::UnixListener;
    use std::thread;

    fn sample_port(status: &str, angles: Vec<f64>, r: f64) -> Port {
        Port {
            name: "ttyUSB0".to_string(),
            description: "CP210x".to_string(),
            status: status.to_string(),
            model: "Magician".to_string(),
            pose: if status == "connected" {
                Some(Pose {
                    x: 200.0,
                    y: 0.0,
                    z: 50.0,
                    r,
                    joint_angle: angles,
                })
            } else {
                None
            },
            updated_at: None,
        }
    }

    #[test]
    fn motion_tracker_detects_idle_moving_and_disconnected_joints() {
        let mut tracker = MotionTracker::default();
        let t0 = Instant::now();

        let initial = tracker.evaluate_ports(&[sample_port("connected", vec![0.0, 15.0, 30.0, 0.0], 0.0)], t0);
        assert_eq!(initial.len(), 1);
        assert!(!initial[0].is_moving);
        assert_eq!(initial[0].joints[0].state, "connected_idle");
        assert_eq!(initial[0].joints[0].color, COLOR_CONNECTED_IDLE);

        // Move shoulder (joint 1)
        let moved = tracker.evaluate_ports(
            &[sample_port("connected", vec![0.0, 22.0, 30.0, 0.0], 0.0)],
            t0 + Duration::from_millis(200),
        );
        assert!(moved[0].is_moving);
        assert!(!moved[0].joints[0].is_moving);
        assert!(moved[0].joints[1].is_moving);
        assert_eq!(moved[0].joints[1].state, "connected_moving");
        assert_eq!(moved[0].joints[1].color, COLOR_CONNECTED_MOVING);

        // After hold window passes without movement, joint settles back to idle
        let settled = tracker.evaluate_ports(
            &[sample_port("connected", vec![0.0, 22.0, 30.0, 0.0], 0.0)],
            t0 + Duration::from_millis(1200),
        );
        assert!(!settled[0].is_moving);
        assert_eq!(settled[0].joints[1].state, "connected_idle");

        // Disconnected port reports not_connected
        let disconnected = tracker.evaluate_ports(
            &[sample_port("unconnected", vec![], 0.0)],
            t0 + Duration::from_millis(1400),
        );
        assert!(!disconnected[0].is_moving);
        assert_eq!(disconnected[0].joints[0].state, "not_connected");
        assert_eq!(disconnected[0].joints[0].color, COLOR_NOT_CONNECTED);
    }

    #[test]
    fn collect_payload_reads_bridge_snapshot_over_unix_socket() {
        let dir = std::env::temp_dir().join(format!("dobotlink-tauri-test-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        std::fs::create_dir_all(&dir).unwrap();
        let socket = dir.join("control.sock");
        let listener = UnixListener::bind(&socket).unwrap();

        let server = thread::spawn(move || {
            let (mut stream, _) = listener.accept().unwrap();
            let mut buf = [0; 256];
            let _ = stream.read(&mut buf);
            let body = r#"{"version":"0.1.0","labVersion":"6.7.8","ports":[{"portName":"ttyUSB0","description":"CP210x","status":"connected","model":"Magician","pose":{"x":180,"y":12,"z":45,"r":10,"jointAngle":[5,20,35,-10]}}],"initializationWrites":false}"#;
            let response = format!(
                "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
                body.len()
            );
            stream.write_all(response.as_bytes()).unwrap();
        });

        let tracker = Mutex::new(MotionTracker::default());
        let payload = collect_payload(&socket, &tracker);
        server.join().unwrap();

        assert!(payload.online);
        assert!(payload.error.is_none());
        assert_eq!(payload.devices.len(), 1);
        assert_eq!(payload.devices[0].port_name, "ttyUSB0");
        assert_eq!(payload.devices[0].joints.len(), 5);
        assert_eq!(payload.devices[0].joints[1].angle, 20.0);
        assert_eq!(payload.devices[0].joints[4].angle, 10.0);

        let _ = std::fs::remove_dir_all(&dir);
    }
}
