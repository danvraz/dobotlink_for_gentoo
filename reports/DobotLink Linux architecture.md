# Build a Linux bridge for DobotLab

Build a single Go executable with `serve`, `probe`, and `tui` subcommands. Start with direct-USB Magician and Magician Lite firmware identification and read-only telemetry. Use the same device layer behind a loopback DobotLab WebSocket adapter and a private Unix socket for the TUI. The published DobotLink source and current DobotLab Blockly and Python assets agree on **`ws://localhost:9090` for robot RPC**. Current assets use **port 8088 for a separate firmware-window action**. Define the release claim around the Lab builds, arm revisions, and firmware that pass the bench matrix. The end state is an independently implemented Linux replacement, with broader device control staged after the read-only MVP. [DobotLink source](https://github.com/Dobot-Arm/DobotLink/tree/80c6ad78010721648ad671cc47320604d303f1d9) · [DobotLab Blockly bundle](https://cdn.dobotlab.dobot.cc/static/dobotblock/3.eab830ba55.js) · [DobotLab Python bundle](https://cdn.dobotlab.dobot.cc/static/python/js/mainwindow.9488288c.js) · [DobotLab firmware-window bundle](https://dobotlab.dobot.cc/static/js/Home.cadb266d.chunk.js)

## 9090 carries DobotLab robot calls

### Port numbers depend on the client role

| Listener | Evidence and role |
|---|---|
| **TCP 9090, plaintext WebSocket** | The public Qt5 desktop bridge, whose version header says 5.13.1, opens a nonsecure listener on all IPv4 interfaces. Its own client and the DobotRPC 4.8.8 Python client default to `ws://localhost:9090`. The inspected DobotLab 2.4.7 Blockly and Python bundles use the same URL in their robot branches. [Vendor version](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/version.h#L5-L15) · [Qt listener](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/Module/DWebSocketServer.cpp#L19-L39) · [Vendor client](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/DelayToQuit/DelayToQuit.cpp#L8-L31) · [DobotRPC source archive](https://files.pythonhosted.org/packages/b5/6c/5f865cf8eb4fe555f9c59e8f593dc136570036d70fee3f89fc122615cd98/DobotRPC-4.8.8.tar.gz) |
| **TCP 9091, two distinct uses** | The Qt bridge opens a raw TCP camera stream on demand with a Qt length prefix and compressed image data. DobotRPC's separately instantiated Python server defaults to a WebSocket listener on 9091. Keep these as separate profiles. [Qt TCP listener](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/Module/DTcpSocketServer.cpp#L7-L55) · [Camera producer](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/Views/DLocalMonitorForm.cpp#L62-L96) · [DobotRPC source archive](https://files.pythonhosted.org/packages/b5/6c/5f865cf8eb4fe555f9c59e8f593dc136570036d70fee3f89fc122615cd98/DobotRPC-4.8.8.tar.gz) |
| **TCP 8088, firmware window** | The current Lab home asset opens `ws://localhost:8088` to send `dobotlink.api.OpenFirmwareWin`. Python Lab also references 9099 and 10001 for adjunct startup paths. The Lab Electron shell defaults to 3001 for local frontend assets. [Home firmware action](https://dobotlab.dobot.cc/static/js/Home.cadb266d.chunk.js) · [Python Lab runtime](https://cdn.dobotlab.dobot.cc/static/python/js/mainwindow.9488288c.js) · [Lab shell](https://dobotlab.dobot.cc/static/js/main.e052e647.chunk.js) |

Use HTTP Upgrade at `GET /` on 9090 for the compatibility endpoint. Published bridge startup and discovery route through WebSocket. The source's network manager makes outbound HTTP requests for functions such as update checks. The inspected source provides no standalone HTTP REST discovery route. Both `ShowAvailablePorts` and `SearchDobot` are RPC methods. [Bridge startup](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/MessageCenter/DMessageCenter.cpp#L43-L65) · [Discovery dispatch](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/MessageCenter/DMessageCenter.cpp#L237-L254) · [HTTP client](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/Module/DNetworkManager.cpp)

The inspected deployment embeds Lab `2.4.7` and a bridge support value beginning `6.7.8-edu-x86-64-stable`. The desktop source and deployed browser code provide complementary evidence. A live shipping desktop runtime and official browser connection were outside the verification performed here. Record the exact Lab and bridge builds, Chrome or Firefox version, iframe Origin, Host, subprotocol if any, local-network permission behavior, and startup sequence during the Phase 2 bench test. The visible Lab page and its executable iframe can have different Origins. [Versioned Lab shell](https://dobotlab.dobot.cc/static/js/main.e052e647.chunk.js) · [Blockly iframe](https://cdn.dobotlab.dobot.cc/static/dobotblock/index.html) · [Python iframe](https://cdn.dobotlab.dobot.cc/static/python/index.html)

Dobot also distributes Magician secondary-development software with a native DLL/shared-library SDK and Linux demo assets. The DobotRPC Python client's WebSocket API is in scope. Supporting existing programs linked to the native SDK requires a separate ABI compatibility project. [Dobot secondary-development download center](https://id.dobot-robots.com/service/download-center) · [DobotRPC client distribution](https://pypi.org/project/DobotRPC/4.8.8/)

### Discovery returns the port token used by later calls

One WebSocket text message carries one JSON object. Start with the vendor dialect `jsonrpc:"2.0"`, a safe integer `id`, `method`, and named `params`. The public bridge parses object parameters and routes `dobotlink.<target>.<method>`. It rewrites the client ID internally, associates it with the socket, and restores it in the reply. Its peer-port field, `WSport`, is internal. Preserve IDs per connection and emit either `result` or `error`. Notifications have no ID. The source coerces some missing or nonnumeric IDs and discards malformed input. Support the measured client dialect and enforce bounded inputs. Treat JSON arrays as unsupported in this profile. The source normalizes a null success payload to `true` and preserves a discovery array even when empty. [WebSocket receive and correlation](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/Module/DWebSocketServer.cpp#L143-L241) · [Reply routing](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/Module/DWebSocketServer.cpp#L42-L102) · [Packet builder](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/MessageCenter/DPacket.cpp#L5-L113)

The public desktop uses `QSerialPortInfo::availablePorts()`. `dobotlink.api.ShowAvailablePorts` returns `[{portName,description}]`. `dobotlink.Magician.SearchDobot` and `dobotlink.MagicianLite.SearchDobot` add `status`. The published search applies a case-insensitive, whitespace-separated port exclusion filter and defaults to `unconnected` for an untracked port. It enumerates serial ports without proving model identity. Current Blockly can include `connectCheck:false` and, for Lite, `ForDetails:false`. Round-trip the issued port token through `ConnectDobot`, reads, and `DisconnectDobot`, whether it looks like `COM3` or `ttyUSB0`. The replacement maps that token to an enrolled stable path. Verify that the real USB description and token survive client-side filters in Python Lab. [Generic discovery result](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/Module/DSerialPort.cpp#L11-L22) · [Device search](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MagicDevicePlugin.cpp#L153-L228) · [Blockly client](https://cdn.dobotlab.dobot.cc/static/dobotblock/3.eab830ba55.js) · [Python Lab client](https://cdn.dobotlab.dobot.cc/static/python/js/mainwindow.9488288c.js)

These example pairs follow the public source schema. They use illustrative Linux port metadata and the synthetic serial pose below. Each line is a separate WebSocket message.

```jsonl
{"jsonrpc":"2.0","id":1,"method":"dobotlink.api.ShowAvailablePorts","params":{}}
{"jsonrpc":"2.0","id":1,"result":[{"portName":"ttyUSB0","description":"USB Serial Device"}]}
{"jsonrpc":"2.0","id":2,"method":"dobotlink.MagicianLite.SearchDobot","params":{"connectCheck":false,"ForDetails":false}}
{"jsonrpc":"2.0","id":2,"result":[{"portName":"ttyUSB0","description":"USB Serial Device","status":"unconnected"}]}
{"jsonrpc":"2.0","id":3,"method":"dobotlink.MagicianLite.ConnectDobot","params":{"portName":"ttyUSB0"}}
{"jsonrpc":"2.0","id":3,"result":{"productName":"","firmwareName":"Dobot","firmwareVersion":""}}
{"jsonrpc":"2.0","id":4,"method":"dobotlink.MagicianLite.GetProductName","params":{"portName":"ttyUSB0"}}
{"jsonrpc":"2.0","id":4,"result":{"productName":"MagicianLite"}}
{"jsonrpc":"2.0","id":5,"method":"dobotlink.MagicianLite.GetPose","params":{"portName":"ttyUSB0"}}
{"jsonrpc":"2.0","id":5,"result":{"x":100,"y":-20,"z":50,"r":0,"jointAngle":[0,15,-10,0]}}
{"jsonrpc":"2.0","id":6,"method":"dobotlink.MagicianLite.DisconnectDobot","params":{"portName":"ttyUSB0"}}
{"jsonrpc":"2.0","id":6,"result":true}
```

The public desktop can return empty product and version fields after an ordinary serial connect. Current Blockly queries `GetProductName` separately and checks for the exact `Magician` or `MagicianLite` string. A discovered port still needs identity verification. For an empty search, return `{"jsonrpc":"2.0","id":2,"result":[]}`. For connection loss, the vendor notification has the shape `{"jsonrpc":"2.0","method":"dobotlink.notification.lostConnection","params":{"portName":"ttyUSB0"}}`. Implement serial-error notifications and vendor error mappings where client fixtures call for them. Examples in the published source include codes 1 for invalid plug-in, 2 for invalid method, 17 for busy, 150 for timeout, and `-32603` for missing `portName`. Match observed vendor errors in a profile because some assignments differ from standard JSON-RPC. [Connect and disconnect callbacks](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MagicDevice.cpp#L546-L592) · [Product decoder](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L800-L817) · [Error codes](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/DError/DError.h#L15-L71) · [Connection notice](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MagicDevicePlugin.cpp#L656-L680)

Include `dobotlink.api.GetVersion` with `result.main.version` and a plug-in version map under `result.plugins`. `dobotlink.api.GetPluginList` returns a map of loaded plug-in names to version strings. Determine whether the selected Lab build enforces a minimum version or requires additional capabilities in its startup sequence. Publish actual compatibility profiles and their tested version pairings. Some Python Lab initialization branches clear or start the controller queue and some Blockly workflows call further reads or setters. If an official connect workflow requires those actions, the Phase 2 acceptance claim covers its observable read-only portion and reports where the full workflow stops. [Version reply](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/Upgrade/DUpgrade.cpp#L59-L77) · [Plug-in list reply](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/PluginManager/DPluginManager.cpp#L319-L325) · [Python Lab workflow](https://cdn.dobotlab.dobot.cc/static/python/js/mainwindow.9488288c.js) · [Blockly workflow](https://cdn.dobotlab.dobot.cc/static/dobotblock/3.eab830ba55.js)

### The Qt message bus becomes compiled-in handlers

Qt `DMessageCenter` owns the WebSocket and routes target `api` to core handlers. It maps Magician, MagicianLite, MagicBox, M1, and MagicianGO to `MagicDevice`, and selected industrial targets to `IndustrialRobot`. `DPluginManager` loads native libraries implementing `DPluginInterface`, moves plug-in processing to threads, and exchanges `QJsonObject` messages by signals and slots. Interface instances expose a version method. The public qmake project includes Linux build targets for the core and a plug-in subset. This blueprint uses a compile-time method table and a typed device backend per supported profile to preserve the external wire contract and simplify a single executable. [Message routing](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/MessageCenter/DMessageCenter.cpp#L194-L235) · [Plug-in loading](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/PluginManager/DPluginManager.cpp#L76-L125) · [Thread and signal setup](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLink/PluginManager/DPluginManager.cpp#L181-L221) · [Plug-in interface](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/DPluginInterface/DPluginInterface.h#L14-L32) · [Vendor Linux build profile](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/DobotLinkPro.pro#L63-L72)

## Both direct USB arm profiles use Protocol 2

Use **115200 baud, 8 data bits, no parity, one stop bit, and no flow control** on the direct USB TTY. The Magician manual specifies the serial link and host-initiated request and reply. At the pinned revision the vendor's shared serial code uses these settings for Magician and Lite. Magician Go routes to Protocol 3. Lite also supports a Magic Box topology where the PC connects to the Box over USB and the arm connects to the Box over its dedicated cables. Treat direct USB and Magic Box as separate hardware profiles. [Magician serial specification](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=8) · [Vendor serial settings](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MessageHandler.cpp#L122-L130) · [Protocol routing](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MessageHandler.cpp#L509-L516) · [Lite wiring guide](https://dobot.com.mx/assets/download/magician-lite/Dobot%20Magician%20Lite%20User%20Guide%20%28DobotLab-based%29.pdf#page=15)

```text
Offset       0    1    2    3    4    5 .. LEN+2      LEN+3
Field       AA   AA   LEN   ID  CTRL    PARAMS        CHECKSUM
Type         8    8    8    8    8    LEN-2 bytes       8
```

`LEN` counts `ID + CTRL + PARAMS`. A Protocol 2 frame has `LEN + 4` bytes. Validate `2 <= LEN <= 255` and the narrower response length for the specific command and firmware profile. Calculate `CHECKSUM = (-sum(ID, CTRL, PARAMS...)) & 0xff`. Adding the checksum to those payload bytes must yield zero modulo 256. The header and length are outside the checksum. Decode multibyte parameters in little-endian order. [Published packet spec](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=9) · [Vendor encoder](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DP2Packet.cpp#L245-L299)

The pinned vendor encoder uses `CTRL` bit 0 for read/write, bit 1 for queued execution, bits 5:4 for target type, and bits 7:6 for slave index. Bits 3:2 are unused by that encoder. Target `00` covers the Magician and Lite arm path. Target `01` addresses the Magic Box expansion controller. An immediate read of the direct arm with default slave 0 uses `CTRL=00`. Model selection and topology belong in the device profile. [Control-byte fields](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DP2Packet.cpp#L11-L75) · [Target and slave defaults](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DP2Packet.cpp#L204-L242)

| Read command | ID | Complete immediate request | Reply parameters |
|---|---:|---|---|
| `GetDeviceSN` | 0 | `AA AA 02 00 00 00` | Serial string. Keep it out of default logs. [Serial and name commands](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=11) |
| `GetDeviceName` | 1 | `AA AA 02 01 00 FF` | Configurable name. Use it as a display label. [Name command](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=12) |
| `GetDeviceVersion` | 2 | `AA AA 02 02 00 FE` | Three base version bytes. The pinned decoder reads optional hardware version at zero-based parameter offset 13 on Magician and 3 on Lite or Box. Check the length before reading either extension. [Manual version command](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=12) · [Vendor decoder](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L676-L697) |
| `GetProductName` | 7 | `AA AA 02 07 00 F9` | Bounded product string where firmware supports it. The vendor Lite simulator returns `MagicianLite` with a trailing NUL. [Vendor request](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L3991-L3998) · [Lite simulator](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/magicianlite_virtual/src/runtime/dcps/cmd.cpp#L108-L138) |
| `GetPose` | 10 | `AA AA 02 0A 00 F6` | Eight little-endian float32 values, in `x,y,z,r,j1,j2,j3,j4` order. `LEN=22` hex and the frame is 38 bytes. [Manual pose command](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=15) · [Vendor decoder](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L847-L875) |
| `GetAlarmsState` | 20 | `AA AA 02 14 00 EC` | 16-byte bitmap in the manual and Lite simulator. Manual Table 28 prints response ID 11. The bridge and simulator use ID 20, while 11 is `ResetPose`. Record actual reply IDs per model before claiming alarm parity. [Manual alarm command](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=16) · [Vendor command dispatch](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L316-L324) · [Lite simulator IDs](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/magicianlite_virtual/src/runtime/dcps/cmd_id.h#L15-L28) |
| `GetQueuedCmdCurrentIndex` | 246 | `AA AA 02 F6 00 0A` | Little-endian uint64 when supported. This reports controller queue progress. Keep the integer exact inside the daemon. [Manual queue index command](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=70) |

The following two complete replies are synthetic. The base version is `1.2.3`. The pose has `x=100`, `y=-20`, `z=50`, `r=0`, and joints `[0,15,-10,0]`.

```text
AA AA 05 02 00 01 02 03 F8

AA AA 22 0A 00
00 00 C8 42  00 00 A0 C1  00 00 48 42  00 00 00 00
00 00 00 00  00 00 70 41  00 00 20 C1  00 00 00 00
6F
```

On connect, resolve an enrolled device. Take a per-device advisory lock shared by our processes before opening the TTY. The v1.8.0 library attempts `TIOCEXCL` and ignores its error. Verify that contention against another process reports busy, and use a checked exclusive open path if needed. Linux writes in this library can block, and `SetReadTimeout` bounds only reads. Prove shutdown and write deadlines under unplug and flow faults, or use a small nonblocking Linux transport with poll-based deadlines. [Go serial Unix implementation](https://github.com/bugst/go-serial/blob/v1.8.0/serial_unix.go#L111-L117) · [Go serial open](https://github.com/bugst/go-serial/blob/v1.8.0/serial_unix.go#L214-L284)

Probe `GetDeviceVersion` and use `GetProductName` where supported. Require a valid, expected reply and the configured model profile before publishing telemetry. Treat a successful open as `probing`. Vendor connect also detects an alternative firmware mode via an ASCII probe. Scope the MVP to enrolled Dobot Protocol 2 firmware and use the P2 reads above. [Vendor firmware identification path](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MessageHandler.cpp#L178-L205) · [Vendor connect path](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MagicDevice.cpp#L546-L567)

One worker owns each physical file descriptor and issues **one outstanding transaction**. The serial frame has no RPC request ID. The vendor associates serial replies by command and selected sub-ID and restores the RPC ID in software. Read fragments into a bounded stream decoder, retain a split header, and validate length, checksum, target, command and reply layout before delivery. Discard malformed candidates by resynchronizing from the next possible header. An `AA AA` sequence within an otherwise valid payload is data. A plausible corrupted length needs a frame deadline. Decode float32 with explicit byte order, reject non-finite pose, and timestamp the last good sample. [Vendor frame handling and correlation](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DProtocol2.cpp#L106-L173) · [Vendor stream input](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MessageHandler.cpp#L588-L644)

A late reply following a timeout can otherwise satisfy a new request with the same command ID. Mark telemetry stale, expire the transaction and drain/reset against a bounded profile-specific guard window. Re-identify a reopened port and associate its observations with a new connection generation. Keep this behavior under a late-reply test. Start telemetry polling at 5 Hz for pose and 1 Hz for alarms where supported. Tenants share the last good snapshot, and client requests that require fresh data join the bounded device queue. Keep the last valid sample and its age visible during reconnect.

## Linux already supplies the serial drivers

### USB bridge identities vary by hardware revision

| USB bridge or interface | Example ID | Stock Linux driver and config | Dobot evidence |
|---|---|---|---|
| Silicon Labs CP210x | `10c4:ea60` | `cp210x`, `CONFIG_USB_SERIAL_CP210X`, usually `ttyUSB*` | Vendor guide identifies Magician V2. Dobot's Web Serial code recognizes this VID/PID as CP210. |
| WCH CH340 / CH341 | `1a86:7523` / `1a86:5523` | `ch341`, `CONFIG_USB_SERIAL_CH341`, usually `ttyUSB*` | Vendor guide identifies Magician V1. A vendor-authored Lite manual includes a CH340 installer. Capture the actual VID/PID for each Lite or Box. |
| FTDI | `0403:6001` | `ftdi_sio`, `CONFIG_USB_SERIAL_FTDI_SIO`, usually `ttyUSB*` | General-purpose external adapter option when its electrical interface matches. Stock Dobot use remains unverified. |
| USB CDC ACM | Device-dependent | `cdc_acm`, `CONFIG_USB_ACM`, usually `ttyACM*` | Inventory after enrollment. Dobot's Web Serial code also recognizes the Pyboard virtual port ID `f055:9800`. |

[Dobot Magician hardware guide](https://download.dobot.cc/product-manual/dobot-magician/pdf/V1.7.0/en/Dobot-Magician-User-Guide-V1.7.0.pdf#page=14) · [Dobot-authored Lite guide](https://cdn-reichelt.de/documents/datenblatt/D400/DOBOT_MAGICIAN_LITE_HB-EN.pdf#page=12) · [Vendor Web Serial recognizers](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/WebAssembly/EmSerialPort.cpp#L216-L244) · [Mainline USB serial Kconfig](https://github.com/torvalds/linux/blob/v6.12/drivers/usb/serial/Kconfig) · [CP210x IDs](https://github.com/torvalds/linux/blob/v6.12/drivers/usb/serial/cp210x.c) · [CH340/CH341 IDs](https://github.com/torvalds/linux/blob/v6.12/drivers/usb/serial/ch341.c) · [FTDI IDs](https://github.com/torvalds/linux/blob/v6.12/drivers/usb/serial/ftdi_sio_ids.h) · [CDC ACM Kconfig](https://github.com/torvalds/linux/blob/v6.12/drivers/usb/class/Kconfig)

| Distribution | Package or kernel evidence for CP210x, CH341, and FTDI | Serial group on stock installations |
|---|---|---|
| Arch and Omarchy | Official `linux` and `linux-lts` x86-64 manifests include the three drivers. The local Omarchy kernel 7.2.11-arch1-1 has all three and all three representative aliases. | `uucp`. [Arch `linux`](https://archlinux.org/packages/core/x86_64/linux/files/) · [Arch `linux-lts`](https://archlinux.org/packages/core/x86_64/linux-lts/files/) · [Arch groups](https://wiki.archlinux.org/title/Users_and_groups#Pre-systemd_groups) |
| Debian | The inspected Debian Trixie-series 6.12.117-1 source sets the three drivers and `CONFIG_USB_SERIAL` to `m`. Keep the installed image and modules paired. | `dialout`. [Debian kernel package](https://packages.debian.org/trixie/linux-image-amd64) · [Debian kernel packaging config archive](https://deb.debian.org/debian/pool/main/l/linux/linux_6.12.117-1.debian.tar.xz) · [Debian groups](https://wiki.debian.org/SystemGroups) |
| Ubuntu | The Jammy generic 5.15.0-105 x86-64 manifest lists the three in `linux-modules-extra-<ABI>-generic`. Canonical's Noble 6.8.0-31.31 config enables the three for amd64 and arm64. Verify the module package for the installed ABI and flavor, especially on minimal images. | `dialout` on stock systems. [Ubuntu Jammy module manifest](https://packages.ubuntu.com/jammy-updates/amd64/linux-modules-extra-5.15.0-105-generic/filelist) · [Ubuntu Noble kernel config diff](https://archive.ubuntu.com/ubuntu/pool/main/l/linux/linux_6.8.0-31.31.diff.gz) · [Ubuntu kernel config](https://ubuntu.com/kernel/docs/reference/ubuntu-kernel-configuration/) · [Default udev rules](https://github.com/systemd/systemd/blob/main/rules.d/50-udev-default.rules.in) |
| Fedora | Fedora 43's `kernel-modules` package manifest lists the three drivers. | `dialout`. [Fedora kernel modules](https://packages.fedoraproject.org/pkgs/kernel/kernel-modules/fedora-43-updates.html) · [Fedora serial access guidance](https://fedoraproject.org/wiki/Architectures/RISC-V/Installing) · [Fedora systemd package](https://src.fedoraproject.org/rpms/systemd/raw/f43/f/systemd.spec) |

Check the actual bound driver and attributes after attaching the known arm. `modinfo` checks driver availability for the running kernel. A built-in driver can also be checked in the kernel configuration. The module config may be in `/proc/config.gz` on kernels that export it there. A driver, an accessible TTY, and a valid arm reply are separate diagnostics. For a node that disappears after plug-in, inspect the kernel journal. Ubuntu tracks conflicts where BRLTTY claims shared CH340 or CP210x IDs. [Ubuntu CH341 report](https://bugs.launchpad.net/ubuntu/+source/brltty/+bug/1990189) · [Ubuntu CP210x report](https://bugs.launchpad.net/ubuntu/+source/brltty/+bug/1958224)

```sh
lsusb
lsusb -t
for driver in cp210x ch341 ftdi_sio cdc_acm; do modinfo -F filename "$driver"; done
grep -E '^CONFIG_USB_(SERIAL(=|_(CP210X|CH341|FTDI_SIO)=)|ACM=)' "/boot/config-$(uname -r)"
udevadm info --query=property --name=/dev/ttyUSB0
udevadm info --attribute-walk --name=/dev/ttyUSB0
journalctl -k -b
```

### Enroll one physical arm per stable alias

Prefer `/dev/serial/by-id` for a unique USB serial, or `/dev/serial/by-path` for a fixed physical socket. To add a friendly alias, use **exactly one** matching example below in `/etc/udev/rules.d/99-dobotlink.rules`. Replace the VID/PID, serial or `ID_PATH`, and group with the observed values. These rules match udev event properties produced by the earlier standard serial rules. Replace the group with `uucp` on Arch/Omarchy or `dialout` on Debian/Ubuntu/Fedora for either USB bridge. Pin `ID_USB_INTERFACE_NUM` too if the controller has several tty interfaces. For multiple arms, choose distinct aliases such as `dobot-magician-a` and `dobot-lite-a`. [udev rule syntax](https://man.archlinux.org/man/udev.7.en) · [systemd serial property and link rules](https://github.com/systemd/systemd/blob/main/rules.d/60-serial.rules)

```udev
# Option A. Unique CP210x USB serial on Arch or Omarchy.
ACTION=="add|change", SUBSYSTEM=="tty", KERNEL=="ttyUSB[0-9]*", ENV{ID_VENDOR_ID}=="10c4", ENV{ID_MODEL_ID}=="ea60", ENV{ID_SERIAL_SHORT}=="REPLACE_WITH_USB_SERIAL", GROUP="uucp", MODE="0660", SYMLINK+="dobot"
```

```udev
# Option B. CH340 in a fixed USB socket on Debian, Ubuntu or Fedora.
ACTION=="add|change", SUBSYSTEM=="tty", KERNEL=="ttyUSB[0-9]*", ENV{ID_VENDOR_ID}=="1a86", ENV{ID_MODEL_ID}=="7523", ENV{ID_PATH}=="pci-0000:00:14.0-usb-0:2:1.0", GROUP="dialout", MODE="0660", SYMLINK+="dobot"
```

```sh
# Run the group command for your distribution.
sudo usermod -aG uucp "$USER"       # Arch / Omarchy
sudo usermod -aG dialout "$USER"    # Debian / Ubuntu / Fedora
sudo udevadm control --reload-rules
# Replug the arm, or trigger only the intended existing node.
sudo udevadm trigger --action=add --subsystem-match=tty --sysname-match=ttyUSB0
udevadm settle
readlink -f /dev/dobot
stat -Lc '%A %U:%G %n' /dev/dobot
id -nG
```

Refresh the user manager's inherited supplementary groups with a full logout and new login once the old manager stops. Reboot if the lingering manager stays active. A service restart under the old manager inherits the original groups. For a running service, inspect `Groups:` in `/proc/<pid>/status`. For a local active seat, a matching `TAG+="uaccess"` rule in an earlier file such as `71-dobotlink-uaccess.rules` is an optional ACL path. Use group access for SSH, headless, and lingering service contexts. The Arch rule passed a local udev syntax check. The `dialout` variant passed a syntax check with group-name resolution disabled on Arch. Validate the alias and permissions against the real USB device on each distro. [systemd user manager](https://www.freedesktop.org/software/systemd/man/latest/user@.service.html) · [Seat ACL rule order](https://github.com/systemd/systemd/blob/main/rules.d/73-seat-late.rules.in) · [Arch udev access notes](https://wiki.archlinux.org/title/Udev#Allowing_regular_users_to_use_devices)

## One Go executable owns serial access and serves two clients

| Decision | Go | Rust |
|---|---|---|
| Daemon and serial | `net/http`, `gorilla/websocket`, and `go.bug.st/serial`. A per-arm goroutine owns the blocking serial API, deadlines, and bounded channel. Discover enrolled aliases with sysfs metadata and use the serial library to open the selected TTY. | `tokio`, `tokio-tungstenite`, and `serialport`. Run blocking serial reads on a dedicated worker or use a verified async serial adapter. The default Linux `serialport` feature pulls in libudev. Disable it for a musl build, then verify USB metadata in the pinned release's sysfs fallback. |
| Keyboard UI | Bubble Tea and terminal color negotiation. The daemon and CLI use the same toolchain and binary. | Ratatui with Crossterm. Strong type and ownership checks make the codec and state machine particularly clear. |
| Distribution | `CGO_ENABLED=0` covers the selected dependency set. Cross-building amd64 and arm64 uses the Go toolchain. | `x86_64-unknown-linux-musl` and `aarch64-unknown-linux-musl`, with the musl link step and dependencies verified for each target. |
| Choice | **Use Go.** The selected dependencies compiled without a C toolchain or runtime loader in the prototype. | Viable if the team prioritizes Rust's type and ownership model and owns the Linux enumeration and link verification. |

[Go serial documentation](https://github.com/bugst/go-serial/blob/v1.8.0/doc.go) · [Go serial Linux enumerator](https://github.com/bugst/go-serial/blob/v1.8.0/enumerator/usb_linux.go) · [Gorilla WebSocket](https://github.com/gorilla/websocket/tree/v1.5.3) · [Bubble Tea](https://github.com/charmbracelet/bubbletea/tree/v2.2.0) · [Rust `serialport` features](https://docs.rs/crate/serialport/latest/features) · [Rust sysfs fallback](https://github.com/serialport/serialport-rs/blob/main/src/posix/enumerate.rs) · [tokio-tungstenite](https://github.com/snapview/tokio-tungstenite) · [Ratatui](https://ratatui.rs/) · [Rust target support](https://doc.rust-lang.org/rustc/platform-support.html)

Target **Linux 5.15+ on amd64 and arm64** as the project's initial support policy. A static ELF avoids distribution-specific dynamic loaders, Qt, libudev, and a language runtime installation. It still needs a Linux kernel with the USB or TTY driver, usable device nodes, permission to open the node, and sysfs for metadata discovery. A foreground `serve` mode covers hosts without systemd. Build one ELF per architecture and test each on a real kernel and architecture before publishing it as supported. [Go minimum requirements](https://go.dev/wiki/MinimumRequirements) · [Go build target settings](https://go.dev/doc/install/source#environment)

```sh
set -eu
export CGO_ENABLED=0 GOOS=linux
mkdir -p dist/amd64 dist/arm64
env GOARCH=amd64 GOAMD64=v1 go build -trimpath -mod=readonly -o dist/amd64/dobotlink ./cmd/dobotlink
env GOARCH=arm64 GOARM64=v8.0 go build -trimpath -mod=readonly -o dist/arm64/dobotlink ./cmd/dobotlink
for elf in dist/amd64/dobotlink dist/arm64/dobotlink; do
    file "$elf"
    segments=$(readelf -lW "$elf")
    dynamic=$(readelf -dW "$elf")
    if printf '%s\n' "$segments" | grep -q INTERP ||
       printf '%s\n' "$dynamic" | grep -q NEEDED; then
        exit 1
    fi
done
```

The throwaway build used Go 1.26.11, Gorilla v1.5.3, `go.bug.st/serial` v1.8.0, and Bubble Tea v2.2.0. Both architectures produced static ELF files without `INTERP` or `NEEDED`. The probe passed a loopback WebSocket echo and opened a Linux PTY at 115200 8N1 on native amd64 and on arm64 with QEMU user-mode emulation on the amd64 kernel. A synthetic peer returned the pose above in four writes and the Go reader received all 38 bytes. USB enumeration returned zero candidates and a small Bubble Tea model ran with rendering disabled. These results cover linking and plumbing. The release tests cover physical USB, scheduling and parsing under load, visible TUI behavior, arm64 execution, and DobotLab interaction.

```mermaid
flowchart LR
    Lab[DobotLab or compatible WS client] --> Compat[Versioned loopback RPC adapter]
    CLI[CLI and Bubble Tea TUI] --> Local[Private Unix socket]
    Compat --> Devices[Device registry and telemetry]
    Local --> Devices
    Devices --> Worker[One owner per arm]
    Worker --> Serial[Protocol 2 codec and Linux TTY]
    Serial --> Arm[Enrolled Magician or Lite]
```

Scan configured stable aliases and USB TTY ancestry in sysfs. The Go library's broad port enumeration can open ttyS or ttyHS candidates to filter placeholders. Keep this library call out of automatic discovery. [Go serial enumeration](https://github.com/bugst/go-serial/blob/v1.8.0/enumerator/usb_linux.go) · [Go serial port enumeration implementation](https://github.com/bugst/go-serial/blob/v1.8.0/serial_unix.go)

Represent each discovered entry as `DeviceID`, stable path, USB descriptors, optional configured `ModelProfile`, and connection state. The serial layer accepts typed commands. The vendor adapter alone owns `portName`, vendor error codes, and the exact response envelope. The Unix socket uses versioned newline-delimited JSON with methods for listing enrolled devices, reading a snapshot, and subscribing to telemetry and recent logs. A proposed reply is `{"v":1,"id":1,"result":{"state":"ready","sampleAgeMs":80}}`. Use a private runtime directory at `$XDG_RUNTIME_DIR/dobotlink` and a mode `0600` socket. A process lock blocks a second daemon from removing or replacing a live socket. The hardware state flows `absent → present → probing → ready`, with `stale` and `error` states for loss of fresh samples and explicit configuration or permission faults. Track the arm connection generation independently of client connection state.

Bind the compatibility listener to `127.0.0.1:9090` and `[::1]:9090` when available. Set an exact browser origin allowlist with configured origins and validate the upgrade Host against the permitted loopback names. Test the actual iframe origins before enabling them. Provide an explicit compatibility mode for trusted local clients that omit Origin where the fixture proves the need. Apply a connection cap, frame-size limit, read and write deadlines, bounded per-client queues, and a single WebSocket writer per connection. Resolve opaque RPC port tokens through the enrolled device registry. Device access comes from the service's UID and OS permissions. Treat browser Origin as a web boundary and keep the native socket private. [Gorilla origin and concurrency contract](https://pkg.go.dev/github.com/gorilla/websocket@v1.5.3#hdr-Origin_Considerations) · [WebSocket protocol](https://www.rfc-editor.org/rfc/rfc6455)

Read operator settings from `${XDG_CONFIG_HOME:-$HOME/.config}/dobotlink/config.json`. Use an empty device catalog when that file is absent. Make all ports and scan rates explicit in the operator-facing configuration. A proposed initial configuration follows.

```json
{
  "devices": [{"id":"lab-arm","path":"/dev/dobot","profile":"magician-lite-direct"}],
  "compat": {
    "listen":["127.0.0.1:9090","[::1]:9090"],
    "allowedOrigins":["https://cdn.dobotlab.dobot.cc"],
    "allowNativeWithoutOrigin":false
  },
  "telemetry":{"poseHz":5,"alarmsHz":1},
  "tui":{"theme":"tokyo-night"}
}
```

The example Origin is the inspected iframe asset host. Confirm the browser sends that Origin before using it in release defaults. Allow the daemon to keep running on IPv4 where the host disables IPv6 and report the unavailable IPv6 listener. `dobotlink probe --device /dev/dobot --profile magician-lite-direct` is the proposed foreground bench command. When the service already owns that arm, query its snapshot over IPC or return busy. Check the current character-device identity against the enrollment after reopening. For an enrolled direct firmware that has no product read, keep serial telemetry available with the configured profile and report which Lab pairing remains unsupported.

### Run the user service and keep the TUI independent

Install this proposed unit to `/usr/lib/systemd/user/dobotlink.service` for OS packages. For the standalone archive install under `~/.config/systemd/user` and use `ExecStart=%h/.local/bin/dobotlink serve --control-socket=%t/dobotlink/control.sock`. Both forms run as the logged-in user.

```ini
[Unit]
Description=DobotLink Linux hardware bridge
StartLimitIntervalSec=60
StartLimitBurst=5

[Service]
Type=simple
ExecStart=/usr/bin/dobotlink serve --control-socket=%t/dobotlink/control.sock
RuntimeDirectory=dobotlink
RuntimeDirectoryMode=0700
UMask=0077
NoNewPrivileges=yes
Restart=on-failure
RestartSec=2s
TimeoutStopSec=5s

[Install]
WantedBy=default.target
```

```sh
systemctl --user daemon-reload
systemctl --user enable --now dobotlink.service
journalctl --user -u dobotlink.service -f
```

`%t` resolves to the user runtime directory. Keep the service running when the arm is absent and reserve process failure for faults such as an invalid configuration or occupied required TCP port. On stop, close listeners and the TTY and expire outstanding reads. Keep device nodes visible to the unit so the enrolled TTY can open. The draft passed `systemd-analyze --user verify` with a temporary runtime directory and an installed executable substituted for the proposed binary. Service startup and port binding under a real user manager remain integration tests. [systemd execution environment](https://www.freedesktop.org/software/systemd/man/latest/systemd.exec.html) · [systemd service lifecycle](https://www.freedesktop.org/software/systemd/man/latest/systemd.service.html) · [systemd unit specifiers](https://www.freedesktop.org/software/systemd/man/latest/systemd.unit.html)

Use a dark terminal layout with a top row for bridge and USB state, a device pane, a pose and alarms pane, and a bounded log pane. Use Tokyo Night as the default and Catppuccin Mocha as the second palette. Use color for state and retain plain text labels and a monochrome fallback. `Tab` switches panes, `j/k` navigates, `/` filters logs, `Space` freezes the log view, `?` shows keys, and `q` exits the UI. Narrow terminals show one pane at a time. The TUI consumes coalesced snapshots and a bounded ring of recent structured log events from the local socket. Keep full lifecycle logs in the user journal. Closing or crashing the TUI leaves the daemon, Lab sessions and serial owner running. This works in an Omarchy terminal, other terminal emulators, or SSH.

## Four milestones turn compatibility into a release claim

```text
dobotlink-linux/
  cmd/dobotlink/              # serve, probe, tui
  internal/
    protocol2/               # framing, read command codecs and stream decoder
    seriallinux/             # sysfs enumeration, TTY access and identity
    device/                  # profiles, workers, state and telemetry
    compat/                  # vendor method schemas, WebSocket, errors
    ipc/                     # private socket request and event protocol
    tui/                     # Bubble Tea status, pose, alarms and logs
  testdata/
    protocol2/               # synthetic and sanitized device vectors
    dobotlab/                # profiles, sanitized transcripts and provenance
  packaging/
    systemd/dobotlink.service
    udev/99-dobotlink.rules.example
    arch/PKGBUILD
    release/
  debian/                    # debhelper source package metadata
  docs/                      # compatibility matrix, permissions, package usage
  .github/workflows/         # amd64 and arm64 build and test jobs
  go.mod
  go.sum
  LICENSE
  README.md
```

Use the published source and documentation to specify wire behavior. Implement fresh Go code and record provenance next to each fixture. DobotLink's README describes its source as LGPL. Record the new project's license explicitly and track the licenses of dependencies and any third-party material included in releases. [Vendor project license statement](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/README.md)

| Milestone and dependency | Code and expected behavior | Verification and proposed acceptance targets |
|---|---|---|
| **PR 1. Serial handshake and telemetry.** Starts at trunk. | `cmd/dobotlink`, `internal/{protocol2,seriallinux,device}`, `testdata/protocol2`. Discover enrolled aliases and selected ttyUSB/ttyACM metadata through sysfs. `dobotlink probe` takes an enrolled path and explicit profile. Validate version, pose and alarms, report freshness, handle unplug and replug. | Unit and fuzz tests cover split headers, embedded markers, coalesced frames, invalid length and checksum, reply shape, truncation, late replies and bounded memory. A PTY simulator runs the same binary entry point. Bench-test one direct Magician and one direct Lite, with unplug during an outstanding read. At 5 Hz, capture 30 minutes of samples per arm and an initial p95 latency baseline. Initial targets are p95 within 150 ms for pose on the test bench, stale state within 1 s of failing reads, and re-identification within 5 s of a recognized replug. Log firmware, host and sample counts. |
| **PR 2. Local DobotLab RPC.** Depends on PR 1. | `internal/{compat,ipc}`, `testdata/dobotlab`. Implement the observed methods, translation and lifecycle. Ship the private local status API. A browser can list and connect to an enrolled arm, fetch identity and pose, and disconnect. | Replay sanitized transcripts including startup, no devices, unsupported methods, disconnect, and two concurrent clients with equal RPC IDs. Check Origin and Host policy. Run Blockly and Python in a current graphical browser on Linux with a bench arm. Verify actual discovery, identity and pose UI where the client supports a read-only flow, and record any required write or blocked version check. At 10 mock connections with 10 requests/s combined, target p95 under 25 ms for cached RPCs on the recorded host and no unbounded queue growth. Treat phase-1 serial p95 as the lower-layer baseline. |
| **PR 3. TUI status and logs.** Depends on PR 2's local API. | `internal/tui`, `cmd/dobotlink`. Implement status, keyboard navigation, log filtering, palette switch, resize, stale sample age and reconnect. | Test the update model, key transitions and UI rendering at 80×24 and a larger terminal. In Omarchy, launch, resize and exit the TUI while Lab observes the same arm, then unplug and reconnect. Compare the daemon on the phase-2 workload with and without the TUI. Target no more than 10% added p95 RPC latency and a 4 Hz display update cap during steady telemetry. Exercise log bursts and slow views. |
| **PR 4. Packaging and releases.** Depends on PRs 1–3. | `packaging/`, `debian/`, release workflow, support matrix. Provide Arch `PKGBUILD`, Debian package and portable per-architecture archive. Ship a user service and optional scoped udev examples. | Inspect ELFs and package contents. Test installation, daemon startup as a non-root user, stable path and permissions on replug, upgrade and removal on the named distro images. Run the portable build on amd64 and arm64. Measure packaged service startup on a clean VM and compare to the unpacked binary with matching config. Initial targets are bound compatibility and control sockets with `absent` arm status within 2 s, and process exit within 5 s of a service stop. |

The percentages and timings above are proposed engineering targets. Record CPU, kernel, firmware, sample counts, and equivalent workloads when comparing. Treat the first implementation on an empty trunk as the initial baseline. Save the sanitized event and serial fixtures with their product, firmware, topology, browser build, bridge build, and operating system. Gate the device-support matrix on real per-profile tests. Gate a Lab pairing on observed browser startup, discovery, connect, pose, and disconnect. Test what the specific client reports when it attempts a method outside the read-only set.

### Package the binary and systemd user unit

For Arch/Omarchy, pin a source tarball and checksum in `PKGBUILD`, list `go` in `makedepends`, and target `x86_64` first. Include the locked vendor tree in the source tarball so build and check can run offline. Below are the package functions, with the tarball expected to unpack to `$pkgname-$pkgver`. Keep udev examples under documentation and let the operator enroll the real device. [Arch PKGBUILD manual](https://man.archlinux.org/man/PKGBUILD.5)

```bash
build() {
    cd "$srcdir/$pkgname-$pkgver"
    mkdir -p build
    CGO_ENABLED=0 go build -mod=vendor -trimpath -buildvcs=false -o build/dobotlink ./cmd/dobotlink
}

check() {
    cd "$srcdir/$pkgname-$pkgver"
    CGO_ENABLED=0 go test -mod=vendor ./...
}

package() {
    cd "$srcdir/$pkgname-$pkgver"
    install -Dm755 build/dobotlink "$pkgdir/usr/bin/dobotlink"
    install -Dm644 packaging/systemd/dobotlink.service \
        "$pkgdir/usr/lib/systemd/user/dobotlink.service"
    install -Dm644 packaging/udev/99-dobotlink.rules.example \
        "$pkgdir/usr/share/doc/$pkgname/99-dobotlink.rules.example"
    install -Dm644 LICENSE "$pkgdir/usr/share/licenses/$pkgname/LICENSE"
}
```

For Debian and Ubuntu, use debhelper compat 13, declare `amd64 arm64` for the initial package, and require the Go toolchain version selected by `go.mod` and pinned modules. Use the same vendor tree and static build, with the binary staged into `/usr/bin`. Stage the shared unit as `debian/dobotlink-linux.dobotlink.user.service` and run `dh_installsystemduser --name=dobotlink --no-enable` so the unit installs as `dobotlink.service`. Set the packaging policy to user opt-in and verify install and upgrade behavior with the target debhelper version. Install the sample rule under `/usr/share/doc/dobotlink-linux/examples/`. Use `dpkg-buildpackage -us -uc -b` in each distribution's builder, then verify the archive contents with `dpkg-deb --contents`. [Debian user unit helper](https://manpages.debian.org/trixie/debhelper/dh_installsystemduser.1.en.html) · [Debian dpkg build package](https://manpages.debian.org/trixie/dpkg-dev/dpkg-buildpackage.1.en.html)

The universal release ships `dobotlink-linux-amd64.tar.gz` and `dobotlink-linux-arm64.tar.gz`, each with one static ELF, license notices, a sample rule, and a user-local variant of the service. Publish hashes alongside the archives. Use `go version -m` to verify embedded build information. Run installer and hotplug checks on Arch current and LTS, Debian stable, Ubuntu LTS generic, and Fedora stock kernels with USB passed through where appropriate. Include smoke tests on a real arm64 or arm64 kernel VM. Containers can check userland and package contents and share their host's kernel, so use the VM or bench matrix for kernel support.

After the read-only release, use supported-product captures to implement Lab workflows that require writes. Make capabilities explicit per model and firmware. Require deliberate arming and a single command owner before adding motion. Validate configured model and workspace bounds, distinguish a device acknowledgement from queue progress, and treat state as unknown after transport loss until reconciliation. Keep firmware flashing and Magic Box-specific workflows on their own compatibility paths. The next bench pass should capture the actual USB descriptors, version extensions and alarm reply IDs for each enrolled arm, plus the exact WS startup sequence and browser permission behavior for the intended Lab profile.
