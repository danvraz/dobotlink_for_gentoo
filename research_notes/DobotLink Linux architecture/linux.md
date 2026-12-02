# Linux hardware, stack and packaging

## Which USB hardware and Linux modules are evidenced?

### Takeaway

Dobot documents CH340 on Magician V1 and CP210x on Magician V2. A Dobot-authored Magician Lite manual identifies CH340 as a setup driver, and product documentation identifies the Magic Box as the external controller. Treat USB adapter IDs as candidates, obtain actual descriptors from each target arm, and keep FTDI as an external adapter option.

### Cited Findings

- The vendor guide identifies Windows CH340 on Magician V1 and CP210x on V2. The earlier Magician V1.2.4 manual also lists CH340. [Magician V1.7.0 guide p.9](https://download.dobot.cc/product-manual/dobot-magician/pdf/V1.7.0/en/Dobot-Magician-User-Guide-V1.7.0.pdf#page=14) [Magician V1.2.4 manual](https://download.dobot.cc/development-protocol/dobot-magician/pdf/en/dobot-magician-user-manualV1.2.4.pdf#page=7)
- The manufacturer-authored Magician Lite guide V1.9.1 has a CH341SER.INF / USB-SERIAL CH340 installer screenshot. The official product specification identifies both the Lite and external Magic Box's communication as USB virtual serial/serial and the Magic Box as the unit that handles programming. The manual evidences the bundled driver and does not establish every controller SKU's actual VID/PID. [Magician Lite V1.9.1 manual p.7](https://cdn-reichelt.de/documents/datenblatt/D400/DOBOT_MAGICIAN_LITE_HB-EN.pdf#page=12) [Magician Lite official specs](https://www.dobot-robots.com/products/education/magician-lite.html?lang=en)
- Mainline Linux USB match aliases include WCH CH340 `1a86:7523` (`ch341` driver, also CH341 ID `1a86:5523`), Silicon Labs factory-default `10c4:ea60` (`cp210x`), FTDI representative `0403:6001` (`ftdi_sio`), under `CONFIG_USB_SERIAL` with `CONFIG_USB_SERIAL_CH341`, `CONFIG_USB_SERIAL_CP210X`, and `CONFIG_USB_SERIAL_FTDI_SIO`. These are upstream matches and common adapters. [Kconfig](https://github.com/torvalds/linux/blob/v6.12/drivers/usb/serial/Kconfig) [CH341 table](https://github.com/torvalds/linux/blob/v6.12/drivers/usb/serial/ch341.c) [CP210x table](https://github.com/torvalds/linux/blob/v6.12/drivers/usb/serial/cp210x.c) [FTDI table](https://github.com/torvalds/linux/blob/v6.12/drivers/usb/serial/ftdi_sio.c) [FTDI IDs](https://github.com/torvalds/linux/blob/v6.12/drivers/usb/serial/ftdi_sio_ids.h)
- Arch official x86-64 `linux` and `linux-lts` file manifests list all three drivers. Locally `modinfo -F filename` confirmed all three on the workspace host kernel 7.2.11-arch1-1, without loading modules. Fedora official `kernel-modules` manifest lists all three. [Arch linux](https://archlinux.org/packages/core/x86_64/linux/files/) [Arch linux-lts](https://archlinux.org/packages/core/x86_64/linux-lts/files/) [Fedora kernel-modules](https://packages.fedoraproject.org/pkgs/kernel/kernel-modules/fedora-43-updates.html)
- Debian provides distro kernel and module packages through `linux-image-amd64`, Ubuntu packages per kernel ABI/flavor and documents the installed kernel's policy in `/boot/config-$(uname -r)`. Debian trixie-backports arm64 RT debug file manifest includes all three. I extracted Debian’s trixie-series 6.12.117-1 packaging source and read debian/config/config, which declares CONFIG_USB_SERIAL=m and all three driver options =m. Ubuntu 24.04 Noble source package 6.8.0-31.31 diff declares all three options `m` in configuration annotations for amd64, arm64, armhf, ppc64el and riscv64. The packaged 6.8.0-31-generic amd64 header config agrees. Validate any minimal or custom-flavor installation in its own smoke test. [Debian trixie kernel](https://packages.debian.org/trixie/linux-image-amd64) [Debian 6.12.117-1 packaging source tarball](https://deb.debian.org/debian/pool/main/l/linux/linux_6.12.117-1.debian.tar.xz) [Debian trixie-backports arm64 RT module listing](https://packages.debian.org/trixie-backports/arm64/linux-image-6.19.6%2Bdeb13-rt-arm64-dbg/filelist) [Ubuntu kernel config](https://ubuntu.com/kernel/docs/reference/ubuntu-kernel-configuration/) [Ubuntu 6.8.0-31.31 packaging config diff](https://archive.ubuntu.com/ubuntu/pool/main/l/linux/linux_6.8.0-31.31.diff.gz) [Ubuntu Noble generic module package](https://packages.ubuntu.com/eu/noble/amd64/linux-modules-6.8.0-31-generic/filelist)
- There are documented Ubuntu cases of BRLTTY claiming generic USB-serial IDs, including CH340 and CP210x. If tty briefly appears and vanishes, examine kernel logs and identify the specific conflicting package/rule before changing policy. [Ubuntu BRLTTY/CH341 bug](https://bugs.launchpad.net/ubuntu/+source/brltty/+bug/1990189) [Ubuntu BRLTTY/CP210x bug](https://bugs.launchpad.net/ubuntu/+source/brltty/+bug/1958224)

### Inferences

- Driver-created `ttyUSBn` is an ephemeral Linux node. Treat product identification as explicit enrollment (or validated per-device protocol probe on an enrolled port), with a persistent alias plus firmware/model metadata. Avoid opening arbitrary serial devices. Detect custom configs, blacklisting, inaccessible tty and stale symlinks as distinct errors; handle removal as a device event rather than exiting the service.
- Use this read-only diagnostic sequence after physically plugging in the known robot. `modinfo` and kernel config together catch built-in versus modular. `lsusb -t` or udev ancestry reveals the driver bound to the interface. If a needed module is missing, obtain it from the running kernel's distro package, matching `uname -r`. No custom kernel driver or DKMS is needed for these upstream aliases.

```sh
lsusb
lsusb -t
for driver in ch341 cp210x ftdi_sio; do modinfo -F filename "$driver"; done
grep -E '^CONFIG_USB_SERIAL($|=|_(CH341|CP210X|FTDI_SIO)=)' "/boot/config-$(uname -r)"
udevadm info --query=property --name=/dev/ttyUSB0
udevadm info --attribute-walk --name=/dev/ttyUSB0
journalctl -k -b
```

### Gaps

- No primary Dobot source found identifying FTDI as factory hardware. No live robot or Linux USB descriptor capture was supplied.
- A distributor reports a CH910-series variant alongside V2 CP210x. Do not promote this to verified factory support without a vendor hardware-revision record or real descriptor trace. If it enumerates as CDC ACM, use an enrolled `ttyACM*` device and verify the exact PID/driver before adding a profile. [Distributor's first-hand version inspection](https://afrel.co.jp/product/dobot-magician/tech/magician/73479/)

## How should persistent naming and user permissions work?

### Takeaway

Use `/dev/serial/by-id` if identity is unique or `by-path` for a fixed socket. Add an administrator-enrolled `/dev/dobot` link by USB serial and VID/PID, or fixed physical path and VID/PID. Use Arch `uucp` and Debian/Ubuntu/Fedora `dialout` for durable service access.

### Cited Findings

- udev runs the system and local rules in lexicographic order, permits `SYMLINK+=`, `GROUP`, `MODE`, and requires all parent-match keys on one line to match a single parent. The standard serial rule generates by-path links from `ID_PATH` and by-id links from USB properties, port and interface. [udev rules syntax](https://man.archlinux.org/man/udev.7.en) [systemd 60-serial.rules](https://github.com/systemd/systemd/blob/main/rules.d/60-serial.rules)
- Arch explicitly grants serial tty groups to `uucp`, confirmed in the workstation's installed `50-udev-default.rules`. Debian documents `dialout`, upstream systemd uses `dialout`, and Fedora’s project guide uses `dialout` for a CP2102 tty and its Fedora 43 systemd build spec pins the dialout GID to 18. [Arch group docs](https://wiki.archlinux.org/title/Users_and_groups#Pre-systemd_groups) [Debian groups](https://wiki.debian.org/SystemGroups) [upstream defaults](https://github.com/systemd/systemd/blob/main/rules.d/50-udev-default.rules.in) [Fedora serial configuration](https://fedoraproject.org/wiki/Architectures/RISC-V/Installing) [Fedora systemd build spec](https://src.fedoraproject.org/rpms/systemd/raw/f43/f/systemd.spec)
- Optional `TAG+="uaccess"` applies to the active local seat and must be assigned ahead of the seat-late rule, conventionally `73-seat-late.rules`. It does not stand in for durable group access for lingering, SSH or headless daemon use. [Arch udev documentation](https://wiki.archlinux.org/title/Udev#Allowing_regular_users_to_use_devices) [systemd seat-late rules](https://github.com/systemd/systemd/blob/main/rules.d/73-seat-late.rules.in)

### Inferences

- Install one matching rule per registered arm. The literal serial and ID_PATH below are examples to replace using udev output. They deliberately prevent any generic CH340/CP210x from being silently marked as a robot. Use `GROUP="uucp"` on Arch/Omarchy or `GROUP="dialout"` on Debian/Ubuntu/Fedora. Preserving the default group in a portable rule by omitting `GROUP` is also valid on these stock distros. Put optional active-seat rules in the same `70-` file if offered; package an example rather than blanket permissions for all devices with these IDs.
- For multiple arms allocate separate names, e.g. `SYMLINK+="dobot/magician-a"` and `SYMLINK+="dobot/lite-a"`. If using directory names, do not simultaneously use `/dev/dobot` as a flat symlink. Never assign the same alias to two devices. Duplicate default serials and serial-less adapters require the fixed socket method. Matching the USB-device-level VID/PID/serial together avoids the udev mixed-parent trap. `ENV{ID_PATH}` is the event property, so it can be combined with those parent matches. Include `ENV{ID_USB_INTERFACE_NUM}` when the specific supported controller exposes multiple ports and the value is present.

```udev
# /etc/udev/rules.d/70-dobot.rules
# Arch/Omarchy. CP210x by actual unique USB serial.
SUBSYSTEM=="tty", KERNEL=="ttyUSB[0-9]*", ATTRS{idVendor}=="10c4", ATTRS{idProduct}=="ea60", ATTRS{serial}=="REPLACE_WITH_USB_SERIAL", GROUP="uucp", MODE="0660", SYMLINK+="dobot"
# Debian/Ubuntu/Fedora. CH340 without a USB serial, attached to a fixed socket.
SUBSYSTEM=="tty", KERNEL=="ttyUSB[0-9]*", ATTRS{idVendor}=="1a86", ATTRS{idProduct}=="7523", ENV{ID_PATH}=="pci-0000:00:14.0-usb-0:2:1.0", GROUP="dialout", MODE="0660", SYMLINK+="dobot"
```

```sh
# Choose the target distro's group.
sudo usermod -aG uucp "$USER"         # Arch/Omarchy
sudo usermod -aG dialout "$USER"      # Debian/Ubuntu/Fedora
sudo udevadm control --reload-rules
# Replug the arm, or retrigger only the intended device where appropriate.
sudo udevadm trigger --action=add --subsystem-match=tty --sysname-match=ttyUSB0
udevadm info --query=property --name=/dev/ttyUSB0
stat -Lc '%A %U:%G %n' /dev/dobot
id -nG
```

- Refresh the entire user manager's inherited groups after membership changes via full logout/login with the manager stopped, or reboot if lingering keeps it active. `systemctl --user restart` alone keeps credentials from the existing manager. Verify the daemon's effective groups from `/proc/<pid>/status` and do not grant permissions via world-write, root daemon, or elevated capability. [systemd user manager](https://www.freedesktop.org/software/systemd/man/latest/user@.service.html) [loginctl lingering](https://www.freedesktop.org/software/systemd/man/latest/loginctl.html#enable-linger%20%5BUSER%E2%80%A6%5D)

### Gaps

- Verify alias uniqueness and mode on real attached machines, including custom Fedora SELinux or Ubuntu AppArmor confinement if the bridge is packaged in a sandbox. Module presence does not prove USB passthrough, permissions or actual serial traffic.

## Go or Rust, and how should systemd and packaging work?

### Takeaway

Go is the lower-friction static Linux path for this scope. Rust is credible with musl, disabled native dependency features, and a considered approach to enumeration. Offer one CLI/TUI/daemon executable per CPU architecture, a user unit as integration data, and foreground operation on systems without systemd.

### Cited Findings

- Go serial open/configuration uses x/sys Unix calls, terminal ioctls and a cancellation pipe; Linux enumeration pulls USB descriptors from sysfs. The broad `GetPortsList()` nonetheless actively opens `ttyS*` or `ttyHS*` to reject placeholders, so avoid it for automatic discovery. `TIOCEXCL` is attempted after open and the result is ignored by the library in v1.8.0, so use a daemon/session lock for cooperating processes rather than assuming the library proves exclusive hardware ownership. `InitialStatusBits` controls DTR and RTS only after the underlying OS open, which is important if board behavior is sensitive. [Go Linux USB enumeration](https://github.com/bugst/go-serial/blob/v1.8.0/enumerator/usb_linux.go) [Go serial Unix implementation](https://github.com/bugst/go-serial/blob/v1.8.0/serial_unix.go)
- Gorilla upgrades standard Go HTTP handlers, supports a customizable Origin check and expects one concurrent reader and one writer (enforce a read limit and serialize application writes). Bubble Tea implements an event/update/view model. Use versioned module paths from the chosen version, e.g. Bubble Tea v2 `charm.land/bubbletea/v2`. [Gorilla documentation](https://pkg.go.dev/github.com/gorilla/websocket) [Bubble Tea](https://github.com/charmbracelet/bubbletea) [Bubble Tea v2 go.mod](https://github.com/charmbracelet/bubbletea/blob/v2.0.0/go.mod)
- Go offers `CGO_ENABLED=0` builds and separate Linux GOARCH targets. Go's published kernel floor and architecture-specific constraints are toolchain requirements. The support promise should name actually tested distro/kernel/arch combinations and must separately account for tty/sysfs/udev and systemd. [Go build environment](https://go.dev/doc/install/source#environment) [Go minimum requirements](https://go.dev/wiki/MinimumRequirements) [Go on Linux architecture matrix](https://go.dev/wiki/Linux)
- Rust serialport is blocking and glibc builds enable optional dynamic `libudev` by default. For a static binary use supported `x86_64-unknown-linux-musl`/`aarch64-unknown-linux-musl` targets and configure `serialport = { version = "4", default-features = false }`. There is a no-libudev sysfs fallback in recent serialport releases. The current fallback reads USB VID/PID, serial, manufacturer, and product, with additional feature-gated fields. Verify metadata and persistent-path behavior against the pinned version. Use a dedicated blocking serial thread (including for Tokio) and bounded channel, or an intentional async tty library; select Crossterm for Ratatui and a TLS backend that preserves static linkage if TLS is necessary. `tokio-tungstenite` is the async WebSocket transport, and normal HTTP routes require an HTTP server/router if independently needed. [Rust serialport upstream](https://github.com/serialport/serialport-rs) [serialport feature manifest](https://github.com/serialport/serialport-rs/blob/main/Cargo.toml) [sysfs fallback](https://github.com/serialport/serialport-rs/blob/main/src/posix/enumerate.rs) [Tokio Tungstenite](https://github.com/snapview/tokio-tungstenite) [Ratatui](https://ratatui.rs/) [Rust target tiers](https://doc.rust-lang.org/rustc/platform-support.html)
- For systemd user units `RuntimeDirectory` creates a directory under `$XDG_RUNTIME_DIR`. User unit configuration is searched via per-user paths and vendor paths. Lingering starts a user manager at boot and keeps it after logout. [systemd.exec](https://www.freedesktop.org/software/systemd/man/latest/systemd.exec.html#RuntimeDirectory=) [systemd.unit](https://www.freedesktop.org/software/systemd/man/latest/systemd.unit.html#Unit%20File%20Load%20Path) [loginctl](https://www.freedesktop.org/software/systemd/man/latest/loginctl.html)
- Arch's PKGBUILD uses `build()`, `check()`, `package()` and staged `$pkgdir`. `dh_installsystemduser --no-enable` handles packaged user units without default enablement. `dh_installudev` can install vendor rules, defaults to priority 60, and takes `--priority=70`. Avoid shipping the example serial/path placeholder as an active vendor rule. [PKGBUILD manual](https://man.archlinux.org/man/PKGBUILD.5) [Debian dh_installsystemduser](https://manpages.debian.org/trixie-backports/debhelper/dh_installsystemduser.1.en.html) [Debian dh_installudev](https://manpages.debian.org/trixie/debhelper/dh_installudev.1.en.html)

### Inferences

- Build `dobotlink serve`, `status`, `doctor` and `tui` as the same executable. Give the daemon sole ownership of each enrolled tty and use a bounded per-device queue and one goroutine per open serial stream, deadlines and backpressure. Discover enrolled nodes by stable aliases plus sysfs metadata, poll/reconcile at a modest interval or add a vetted netlink monitor later. If using a cooperative interprocess lock, lock per stable physical device before open and do not probe unrelated tty devices.
- The TUI controls no robot by default. It fetches status and structured logs through a per-user AF_UNIX socket in `RuntimeDirectory`. Journal is an operator fallback. One startup for daemon and one per-user TUI process shares code in one executable but keeps serial access out of TUI. Use a private directory and socket modes (`0700` and `0600`) and same-UID peer checks if exposed beyond that directory. Report stale data and disconnection separately. Bind the browser listener only on source-verified loopback transport, with explicit Origin/Host allowlist and a single application writer per WS connection.
- This unit presumes the blueprint CLI options. No tty at startup is expected; stay alive and report disconnected. Handle SIGTERM and close workers without replaying commands. Serial access requires host devices, so avoid `PrivateDevices=yes` or a `ConditionPathExists=/dev/dobot` that would prevent starting before a later hotplug. Avoid `SupplementaryGroups=` in the user unit. Only add sandbox directives verified for an unprivileged user manager on the chosen distros.

```ini
# /usr/lib/systemd/user/dobotlink.service
[Unit]
Description=DobotLink Linux bridge

[Service]
Type=exec
ExecStart=/usr/bin/dobotlink serve --socket=%t/dobotlink/control.sock
Restart=on-failure
RestartSec=2s
TimeoutStopSec=5s
RuntimeDirectory=dobotlink
RuntimeDirectoryMode=0700
UMask=0077
NoNewPrivileges=yes

[Install]
WantedBy=default.target
```

```sh
systemctl --user daemon-reload
systemctl --user enable --now dobotlink.service
journalctl --user -u dobotlink.service -b
```

- Arch packaging: pinned release tar source and checksum, `makedepends=('go')`, source-built binary via `CGO_ENABLED=0 go build -mod=vendor -trimpath -buildvcs=false -o build/dobotlink ./cmd/dobotlink`, `go test -mod=vendor ./...`, staged installation `install -Dm755 build/dobotlink "$pkgdir/usr/bin/dobotlink"`, unit via `install -Dm644 packaging/systemd/dobotlink.service "$pkgdir/usr/lib/systemd/user/dobotlink.service"`, docs/examples and license to distro paths. Make the source packaging input include vendor tree or use another packaging-compliant offline dependency fetch. No global activation or automatic group modification.
- Debian/Ubuntu packaging: `debhelper-compat (= 13)`, go toolchain that satisfies pinned packages (check distribution default Go versus pinned go.mod), build with same static flags and staged install to `/usr/bin`, `debian/dobotlink.user.service` for helper, override `dh_installsystemduser --no-enable` and verify staged maintainer scripts have the install/upgrade behavior intended for the target debhelper version. `debian/dobotlink.udev` and `override_dh_installudev: dh_installudev --priority=70` only for safe active vendor rules specific enough to ship. Use `Architecture: any` if actually building/tested each declared architecture, or declare `amd64 arm64` for the initial scope. Test install, upgrade and remove using dpkg/apt, before and after explicit user enablement.
- Generic release build one Linux binary per GOARCH and publish checksums, version, license and optional unit/rule samples separately from the actual ELF. Example: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -buildmode=exe -mod=vendor -trimpath -buildvcs=false -o dist/dobotlink-linux-amd64 ./cmd/dobotlink`, and for arm64 set `GOARCH=arm64 GOARM64=v8.0`. Check `file`, `readelf -lW` (no INTERP), `readelf -dW` (no NEEDED) and `go version -m`, then smoke-test with minimal VM/live image and actual tty on supported OS combinations. A tarball-local unit should point to `%h/.local/bin/dobotlink` for user-only installation. Foreground mode works with a private runtime dir when no user manager is available. No Qt, compositor toolkit, browser extension or driver bundle required for the selected TUI.
- Phase 4 tests should include Arch stock/LTS, Debian stable, Ubuntu LTS generic, Fedora stock, plus arm64 once device testing is available. Record actual kernel versions, USB VID/PID and firmware revision, and capture fresh login group checks, replug persistence, existing-port collision, signed artifacts, package upgrade behavior and rollback. Use minimal/kernel-oldest supported VMs and USB passthrough for hardware evidence; running a static binary in container verifies ABI/userland bundling but not host-distribution kernel driver availability.

### Gaps

- The main researcher built a small static Go proof of concept for amd64 and arm64 using Go 1.26.11, Gorilla v1.5.3, go-serial v1.8.0 and Bubble Tea v2.2.0. The amd64 proof used a PTY and loopback. Full application and package validation remain acceptance criteria. The snippets passed Arch `udevadm verify` using installed `uucp` for the syntax check and `systemd-analyze --user --man=no verify` using an isolated XDG runtime directory and an executable stand-in. No physical arm, Debian/Ubuntu/Fedora VM, or live production configuration was modified.
