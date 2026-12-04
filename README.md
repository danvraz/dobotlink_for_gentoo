<p align="center">
  <img src="app/src-tauri/icons/128x128@2x.png" width="96" height="96" alt="DobotLink">
</p>

<h1 align="center">DobotLink</h1>

<p align="center">A native Linux hardware bridge and CAD blueprint monitor for Dobot robotic arms.</p>

DobotLab runs in the browser, but the official DobotLink bridge only ships for Windows and macOS. DobotLink brings the full local bridge to Linux as a quiet background service, paired with a desktop schematic window that renders your arm's live joint kinematics in real time.

---

## Designed for the hardware

**Instant browser activation.** Clicking **Start** on [DobotLab](https://dobotlab.dobot.cc) triggers the `DobotLink://` URI scheme, waking a `systemd` user service only when you need it. No daemon idling in the background unless you ask for it.

**Drop-in protocol compatibility.** Answers the exact loopback WebSocket ports DobotLab expects, speaking Protocol v2 over USB serial for **Dobot Magician** and **Dobot Magician Lite**.

| Port | Role | Advertised version |
| --- | --- | --- |
| `8088` | Setup shell (`GetVersion`) | `6.7.8-edu-x86-64-stable.5b6d1737.d4c9b67f.202611171457` |
| `9090` | Robot JSON-RPC (`SearchDobot`, `ConnectDobot`, telemetry) | `5.13.1-win-x86-64-stable.d4c9b67f.202611171453` |

**Live CAD blueprint.** The desktop app (`dobotlink-app`) loads the Dobot Magician Collada geometry into an interactive lined schematic. As the arm moves, each joint interpolates smoothly and lights up to show active motion, idle state, or disconnect. It reads your live Omarchy theme and Hyprland corner radius automatically.

**Safe by default.** Queue mutations and motion commands stay disabled unless you explicitly pass `--initialization-writes` with a target device path.

---

## Install

### 1. Build and register the bridge

```sh
go build -o "$HOME/.local/bin/dobotlink" ./cmd/dobotlink
"$HOME/.local/bin/dobotlink" install
```

`install` places the binary in `~/.local/bin`, registers the `DobotLink://` desktop handler, and sets up `dobotlink-linux.service` for the current session. To start the bridge automatically at login, pass `--login`.

### 2. Build the schematic app

Requires Rust, Node.js, and WebKitGTK (`webkit2gtk-4.1` on Arch, `libwebkit2gtk-4.1-dev` on Debian/Ubuntu).

```sh
cd app
npm install
./bin/install
```

---

## Usage

```sh
dobotlink open      # Start the bridge and open the blueprint window
dobotlink tui       # Open the terminal monitor
dobotlink status    # Print the current bridge snapshot as JSON
dobotlink stop      # Stop the user service
```

Inside the desktop window:

| Key | Action |
| --- | --- |
| `?` | Toggle shortcuts |
| `Space` | Start the bridge or refresh |
| `J` / `K` | Select next or previous port |
| `1` – `4` | Switch camera projection (`ISO`, `TOP`, `FRONT`, `SIDE`) |
| `R` | Refresh bridge state |
| `C` | Reset camera |
| `Q` | Quit |

> **Browser permission note:** Chromium-based browsers may ask to allow **Local network access** for `dobotlab.dobot.cc` before permitting WebSocket connections to `localhost:8088` and `localhost:9090`.

---

## Serial Devices

DobotLink recognizes **CP210x**, **CH340/CH341**, **FTDI**, and **Pyboard** USB serial nodes, or any explicit port passed via `--port`.

- **Arch / Omarchy / Gentoo:** add your user to the `uucp` group.
- **Debian / Ubuntu / Fedora:** add your user to the `dialout` group.

If a serial node exists in `/dev` without read/write permission, `dobotlink-app` flags the exact device path and owning group directly in the sidebar. A sample udev rule is provided in [packaging/udev/99-dobotlink.rules.example](packaging/udev/99-dobotlink.rules.example) — replace `EXAMPLE_SERIAL` with your arm's `ID_SERIAL_SHORT` before installing.

---

## Gentoo

DobotLink is portable Go/Rust software and builds on Gentoo. See
[packaging/gentoo/README.md](packaging/gentoo/README.md) for the openrc init
script, `conf.d`, ebuild templates, and manual install steps. In short:

```sh
emerge --ask dev-lang/go
go build -o /usr/local/bin/dobotlink ./cmd/dobotlink
cp packaging/gentoo/dobotlink.openrc /etc/init.d/dobotlink
cp packaging/gentoo/dobotlink.confd  /etc/conf.d/dobotlink
rc-update add dobotlink default
```

Gentoo uses the `uucp` group for serial nodes, so add your user to `uucp` and
install the udev rule from `packaging/udev/`.

---

## Joint control via the digital twin

The schematic window (`dobotlink-app`) shows all five Dobot Magician joints
and lets you command J1–J4 (base, shoulder, elbow, wrist) with per-joint
sliders. Moving a slider sends a Dobot Protocol 2 `SetPTPCmd` (ID 84,
absolute joint-angle mode 2) through the bridge control socket, and the 3D twin
animates to match.

Joint sliders are enabled only when:

1. a Dobot is connected, **and**
2. the bridge was started with `--initialization-writes` (motion commands are
   disabled by default for safety).

Example:

```sh
dobotlink serve --initialization-writes --port /dev/ttyUSB0
```

The 5th joint (gripper / wrist roll) is shown live but is not driven by the
sliders. See `packaging/gentoo/README.md` for Gentoo-specific notes.

---

## Project Layout

```text
cmd/dobotlink/        CLI and systemd service entrypoint
internal/bridge/      Loopback WebSocket servers and device registry
internal/protocol2/   Dobot Protocol v2 framing and Linux serial transport
internal/monitor/     Terminal monitor (TUI)
app/src-tauri/        Tauri backend, Unix control socket client, Omarchy theme & i18n
app/dist/             Three.js CAD blueprint renderer and workbench UI
packaging/            systemd unit, desktop entries, and udev rule example
```

## License

[MIT](LICENSE)
