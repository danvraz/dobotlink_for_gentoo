# Magician and Magician Lite serial transport

## What runs on the wire?

### Takeaway

For Dobot firmware on a direct USB link, implement DobotLink’s Protocol 2 codec first. Dobot specifies 115200 baud, 8 data bits, no parity, one stop bit for Magician, and the official DobotLink desktop code turns off flow control on the shared serial path used for Magician and Lite. The payload checksum is an 8-bit additive complement.

### Cited Findings

- The official Magician Communication Protocol v1.1.5 supplies serial settings and host-initiated request/response semantics. The same physical-link section mentions UDP 8899 for hardware Wi-Fi, separate from any browser bridge port. [Magician v1.1.5 §§1.1–1.2](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=8)
- The pinned vendor source builds `AA AA | LEN:u8 | ID:u8 | CTRL:u8 | PARAMS[LEN-2] | CHECKSUM:u8`. LEN is bytes from command ID through final parameter. Total frame bytes are `LEN+4`. The frame encodes 2–255 payload bytes and up to 253 parameter bytes. Specific commands and firmware may impose smaller bounds. Checksum is `(-sum(ID, CTRL, PARAMS...)) & 0xff`. Verify that adding all payload bytes and checksum modulo 256 produces zero. Headers and LEN are outside the checksum. Multi-byte parameters are little-endian. [Vendor packet encoder](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DP2Packet.cpp#L245-L299) [Magician v1.1.5 checksum and byte order](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=9)
- CTRL bit 0 is read/write (0 read), bit 1 marks queued, bits 2:3 are unused by the pinned encoder, bits 5:4 are target type (00 Magician/Magician Lite, 01 expansion controller Magic Box), and bits 7:6 carry a 0–3 slave index. The encoder supplies zero as the default index. Thus direct reads have CTRL 0x00. Read-only Pose with slave index 1 would be `AA AA 02 0A 40 B6` by this packing, but route only a configured and validated topology. [CTRL layout and encoding](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DP2Packet.cpp#L11-L75) [Target selection and index default](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DP2Packet.cpp#L204-L242)
- Magician and Lite both use the `DMagicianProtocol` payload implementation. `MessageHandler` sends Magician Go to Protocol 3 and the other supported targets to Protocol 2 on this path. Magic Box paths and features may use either protocol elsewhere in official source. Do not infer from the product name or firmware-generation marketing that Lite needs Protocol 3 instead of the Protocol 2 codec for these commands. [Protocol routing](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MessageHandler.cpp#L509-L516) [QSerialPort config](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MessageHandler.cpp#L122-L130) [Protocol 2 target selection](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DP2Packet.cpp#L217-L242)
- Dobot's Lite user guide provides two different physical topologies. Direct USB goes from PC to Lite. With Magic Box, USB goes from PC to Box, and approved power and 10-pin communication cables connect Box and arm. [Vendor-authored Lite guide §3.1](https://dobot.com.mx/assets/download/magician-lite/Dobot%20Magician%20Lite%20User%20Guide%20%28DobotLab-based%29.pdf#page=15) [Dobot product specifications](https://www.dobot-robots.com/products/education/magician-lite.html)
- Official desktop source sends a separate ASCII firmware-identification query and waits for a Marlin response before falling back to Dobot mode. Its further P2/P3 identity check on desktop connect is commented out at the pinned revision. Successful tty open through vendor ConnectDobot can yield empty productName/firmwareVersion for ordinary Dobot firmware. Explicitly configured Dobot Protocol 2 with a valid read-only reply is a stronger Phase 1 handshake. [Firmware probe](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MessageHandler.cpp#L178-L205) [Desktop connect](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MagicDevice.cpp#L546-L567)

### Inferences

- Keep the shared stream codec oblivious to product, and make command availability, accepted reply shapes, target, topology, and firmware explicit per-device capabilities. Distinguish the hardware USB converter identity from the application response identity. A `GetDeviceName` result is user-writable and provides weak proof of model.
- Use 115200 8N1 raw mode, disable XON/XOFF and RTS/CTS, claim exclusive tty ownership, and open only enrolled or explicitly selected nodes. Confirm model with a safe probe per profile. Avoid copying the official Marlin probe in a P2-only MVP. A detected tty is present, a valid expected reply is responsive, and neither means the firmware has been positively identified without model-specific evidence.
- Establish one I/O owner and one logical transaction at a time per physical serial stream. The official implementation correlates by command ID and selected sub-ID, then adds the originating RPC request ID back from host memory. The wire format lacks an RPC request ID or sequence number. A late reply to the same read cannot be distinguished from a fresh reply on bytes alone. On timeout mark stale, drain/reset parser and use a bounded guard window before reusing the same command, or reopen/re-identify according to profile. Limit retries to read-only requests, and never replay writes or queued actions after timeout/disconnect. [Vendor receive/association](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DProtocol2.cpp#L106-L173) [Vendor sub-ID match](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DP2Packet.cpp#L302-L319)
- Preserve a trailing single AA across chunks. Reject length below 2, validate checksum before any parameter decoding, and on invalid candidate advance to rescan rather than losing the rest of the buffer. An embedded AA AA is legal payload, so rescan only after candidate failure or timeout. A plausible but corrupted length can stall reception until its deadline. Cap bytes buffered, use command-specific reply lengths where known, and check supported ID/target, valid control bits for profile, and payload size before completing a transaction. Use LE byte decoding of float32/u64 rather than native struct casting. Treat non-finite pose samples as invalid and retain last good with stale timestamp. [Vendor receive buffer behavior](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MessageHandler.cpp#L588-L644) [Vendor checksum before dispatch](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DProtocol2.cpp#L106-L135)

### Gaps

- No capture from physical Magician or Lite was made in this research. Each topology needs test records identifying device revision, firmware build, USB VID/PID, and request/reply bytes. Magic Box forwarding routes, firmware mode variations, and any non-CP210x stock Lite adapter must be confirmed independently.

## Which read-only commands make a reproducible MVP?

### Takeaway

Use version and name/product reads where firmware supports them, then pose and alarm polling. Confirm the alarm response ID and version extension lengths on actual models. Keep device queue status reads separate from motion.

### Cited Findings

All request examples below use direct target 0, slave 0, immediate read, no parameter bytes. Vectors computed from the documented layout and checked with an independent Python standard-library encoder. “Response” examples below are synthetic fixtures, not captures.

| Command | Decimal ID | Request hex | Response parameter shape and evidence |
| --- | ---: | --- | --- |
| GetDeviceSN | 0 | `AA AA 02 00 00 00` | Variable-length serial character bytes. [Magician v1.1.5 §1.3.1](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=11) |
| GetDeviceName | 1 | `AA AA 02 01 00 FF` | Variable-length configurable name. [Magician v1.1.5 §1.3.2](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=12) |
| GetDeviceVersion | 2 | `AA AA 02 02 00 FE` | Base documentation has three u8 parameters major/minor/revision. The pinned decoder additionally reads hwVersion from zero-based params[13] for Magician or params[3] for Box/Lite based on the selected `deviceName`. Treat this field as optional and length-check by model. [Magician v1.1.5 Table 12](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=12) [Vendor version decoder](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L676-L697) [Vendor request encoder](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L3939-L3947) |
| GetProductName | 7 | `AA AA 02 07 00 F9` | Newer official bridge extension, returns product string. Vendor Lite simulator uses NUL-terminated `MagicianLite`. Validate availability on actual hardware and fallback to configured model for legacy firmware. [Vendor product request](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L3991-L3998) [Vendor Lite simulator](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/magicianlite_virtual/src/runtime/dcps/cmd.cpp#L108-L138) |
| GetPose | 10 | `AA AA 02 0A 00 F6` | 32 bytes, 8 LE float32 values in x/y/z/r and four joint angles. Wire LEN 0x22, whole frame 38 bytes. RPC keys `x`, `y`, `z`, `r`, `jointAngle` (array). [Magician v1.1.5 Tables 21–22](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=15) [Vendor pose decoder](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L847-L875) |
| GetAlarmsState | 20 | `AA AA 02 14 00 EC` | 16-byte bitmap in manual, confirmed in vendor Lite simulator; bridge returns `state` array. Manual Table 28 prints response ID 11, conflicting with pinned vendor decoder and Lite simulator which use ID 20. Treat ID 20 as source baseline and capture model behavior before compatibility claim. Never accept ID 11 generically because it is ResetPose. [Magician v1.1.5 Tables 27–28](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=16) [Vendor IDs and dispatch](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L316-L324) [Vendor alarm decoder](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L929-L953) [Lite simulator command IDs](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/magicianlite_virtual/src/runtime/dcps/cmd_id.h#L15-L28) [Lite alarm bitmap](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/magicianlite_virtual/src/algorithm/alarms.h#L275-L286) |
| GetQueuedCmdCurrentIndex | 246 | `AA AA 02 F6 00 0A` | Eight bytes, LE u64. The current firmware queue counter is an observation, separate from transport ACK. Store u64 exactly, and define JSON compatibility precision explicitly if exposed. The pinned bridge converts u64 to double in JSON. [Magician v1.1.5 Tables 211–212](https://download.dobot.cc/product-manual/dobot-magician/pdf/en/Dobot-Communication-Protocol-V1.1.5.pdf#page=70) [Official queue index JSON](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L583-L593) |
| GetQueuedCmdLeftSpace | 247 | `AA AA 02 F7 00 09` | Vendor extension. Bridge decoder accepts either 4-byte or 8-byte integer. Keep it out of mandatory identity probing. [Queue space request](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L6044-L6051) [Queue space decoder](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/Protocol2/DMagicianProtocol.cpp#L2914-L2939) |

Synthetic complete response for version 1.2.3 with no hardware extension:

```text
AA AA 05 02 00 01 02 03 F8
```

Synthetic complete pose response x=200, y=0, z=50, r=0, joints=[0,20,30,0]. Line break is for readability:

```text
AA AA 22 0A 00
00 00 48 43  00 00 00 00  00 00 48 42  00 00 00 00
00 00 00 00  00 00 A0 41  00 00 F0 41  00 00 00 00
CF
```

Synthetic product response matching vendor Lite simulator string:

```text
AA AA 0F 07 00 4D 61 67 69 63 69 61 6E 4C 69 74 65 00 52
```

### Inferences

- For Mk1 use a configurable direct-link model profile. Poll pose and alarms on the same actor at a conservative configurable starting rate. Batch downstream UI reads against cached telemetry. Fixture suite should include valid pose, legacy and extended version, shared Ether/USB-looking adapter mismatches, garbage before frames, split headers, multiple frames per read, invalid LEN, bad checksum, truncated response, timeout and same-ID stale reply, disconnect while awaiting response, two concurrent browser connections, and physical tty re-enumeration.
- Discovery should list stable candidate paths and metadata before opening anything. Preserve firmware serial privately as a device attribute. Decode string parameters bounded by payload size, stopping at optional NUL and escaping bad bytes as needed.
- An eventual motion feature requires an explicit armed owner and concrete per-model calibration/range validation, separate from health/auth and read-only telemetry. Device ACK and queue progress differ. After transport loss, transition to unknown and require explicit re-arming. A software disconnect cannot certify a physical stop. No motion, alarm clearing, firmware flashing, serial passthrough, or offline program download is needed in Phase 1/2 telemetry parity.

### Gaps

- The vendor manual does not give a per-firmware extension-length matrix or a reliable alarm-ID matrix. Verify signedness/units implied by the vendor SDK and actual reports on each tested fixture before giving them a stable schema. Joint angles are angular; Magician model specs and vendor UI use mm and degrees for axes. Preserve raw protocol units where discrepancies remain.

## What USB identities are backed by Dobot evidence?

### Takeaway

A Magician's host tty may come from different USB bridges depending on hardware revision. Assign stable rules by observed VID/PID plus an individual serial or stable physical port, and keep replaceable external adapters from being conflated with product identity.

### Cited Findings

- Dobot Magician User Guide V1.7.0 figures 2.10/2.11 label V2 as Silicon Labs CP210x and V1 as USB-SERIAL CH340. This is primary evidence for both families, not proof of the USB descriptors of every revision. [Dobot Magician User Guide §2](https://download.dobot.cc/product-manual/dobot-magician/pdf/V1.7.0/en/Dobot-Magician-User-Guide-V1.7.0.pdf#page=14)
- Vendor WebAssembly serial metadata labels the decimal VID/PID 4292/60000 as CP210, equivalent to 10c4:ea60. It also labels decimal VID/PID 61525/38912 (f055:9800) a Pyboard virtual communication port in FS mode. Treat that as a recognition branch, not proof of the stock descriptor of every arm or Box. [Vendor Web Serial metadata](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/WebAssembly/EmSerialPort.cpp#L216-L244)
- Desktop source enumerates `QSerialPortInfo::availablePorts()` and descriptions, tracks connection status and applies a port-name filter. Enumeration itself does not prove arm identity. [Vendor discovery code](https://github.com/Dobot-Arm/DobotLink/blob/80c6ad78010721648ad671cc47320604d303f1d9/Plugins/MagicDevicePlugin/MagicDevicePlugin.cpp#L153-L204)

### Inferences

- CP210x / CH340 are stock family evidence for Magician. FTDI is a typical optional adapter family, subject to wiring/voltage/interface compatibility and actual observed USB descriptors. Product name and chip shared by unrelated devices are insufficient grounds for permission rules. Use per-instance attributes or `ID_PATH` when a device has no unique ID, and allow CDC ACM inventory after direct hardware identification.

### Gaps

- No official stock FTDI evidence. No real USB inventory has been captured for Lite or Magic Box versions. A copy of older Dobot-authored Lite manual shows CP210x driver in installation screenshots, but the product's current spec is only USB virtual serial, so collect descriptors for both direct and Magic Box-attached firmware and do not guarantee a chipset. [Older Lite manual §2](https://device.report/m/85fd138306aa02ed7a3c68a7ca425f887d66040cf5ff2f934126a76e24e6bb34.pdf#page=12) 
