# DobotLink on Gentoo

DobotLink is portable Go/Rust software, so it builds and runs on Gentoo.
This directory contains Gentoo-specific packaging: an openrc init script, a
`conf.d` file, ebuild templates, and install notes.

## Prerequisites

```sh
# Go bridge
emerge --ask dev-lang/go

# Tauri schematic app (optional)
emerge --ask dev-lang/rust dev-util/cargo dev-lang/nodejs \
           dev-libs/webkit2gtk-gst dev-libs/glib \
           x11-libs/gtk+:3
```

The bridge binary itself only needs Go. The `dobotlink-app` window additionally
needs Rust, Cargo, Node.js, and WebKitGTK (see `app/README.md`).

## Serial access (udev)

Dobot arms show up as `/dev/ttyUSB*` or `/dev/ttyACM*`. On Gentoo these nodes
are owned by group **`uucp`**, so your user must be a member of `uucp`:

```sh
gpasswd -a $USER uucp
# log out and back in for the group to take effect
```

A sample udev rule is at `packaging/udev/99-dobotlink.rules.example`. Review it,
replace `EXAMPLE_SERIAL` with your arm's `ID_SERIAL_SHORT`
(`udevadm info --query=property --name=/dev/ttyUSB0`), and install:

```sh
cp packaging/udev/99-dobotlink.rules.example /etc/udev/rules.d/99-dobotlink.rules
udevadm control --reload-rules && udevadm trigger
```

Without the rule (or group membership), the app flags the device as blocked in
the sidebar.

## Build and install (manual)

Bridge:

```sh
go build -o /usr/local/bin/dobotlink ./cmd/dobotlink
```

Schematic app:

```sh
cd app
npm install
npm run prepare-dist   # needs node_modules/three
./bin/build            # needs cargo + webkit2gtk
./bin/install          # installs dobotlink-app to ~/.local/bin
```

## Running on Gentoo

### openrc (default Gentoo init)

Install the init script and conf.d:

```sh
cp packaging/gentoo/dobotlink.openrc /etc/init.d/dobotlink
cp packaging/gentoo/dobotlink.confd  /etc/conf.d/dobotlink
chmod +x /etc/init.d/dobotlink
rc-update add dobotlink default
```

Edit `/etc/conf.d/dobotlink` and set `DOBOTLINK_OPTS`. To move joints from the
digital twin you **must** enable initialization writes and approve the serial
port (unsafe by default):

```
DOBOTLINK_OPTS="--initialization-writes --port /dev/ttyUSB0"
```

Then:

```sh
rc-service dobotlink start
rc-service dobotlink status
```

The bridge listens on `127.0.0.1:8088` (setup) and `127.0.0.1:9090` (robot)
and exposes a private control socket under `/run/dobotlink-linux/control.sock`
(openrc) or `$XDG_RUNTIME_DIR/dobotlink-linux/control.sock` (manual/systemd).

### systemd

Gentoo with systemd can use the existing unit:

```sh
cp packaging/systemd/dobotlink-linux.service \
   /etc/systemd/user/dobotlink-linux.service
systemctl --user daemon-reload
systemctl --user enable --now dobotlink-linux.service
```

## Controlling joints from the digital twin

Open `dobotlink-app`, select your arm, and use the joint sliders under **Joints**
(J1 Base, J2 Shoulder, J3 Elbow, J4 Wrist). Sliders are disabled unless:

1. a Dobot is connected, **and**
2. the bridge was started with `--initialization-writes` (motion is disabled
   by default for safety).

Moving a slider sends a Dobot Protocol 2 `SetPTPCmd` (ID 84, absolute
joint-angle mode 2) through the bridge control socket, and the 3D twin animates
to match. The 5th joint (gripper/wrist roll) is shown live but not driven by
the sliders.

## Ebuilds

`packaging/gentoo/*.ebuild` are templates for a portage tree overlay. They have
not been executed on a live Gentoo system; review `KEYWORDS`, `IUSE`, and the
`go-module`/`golang-build` invocation before `ebuild`ing.
