# qcy

Linux Go CLI and [Omarchy](https://omarchy.org) shell plugin for controlling QCY Bluetooth earbuds over BlueZ GATT (no phone app required).

- **CLI (`qcy`)**: talks directly to the BlueZ system D-Bus API (`github.com/godbus/dbus/v5`) to read status, stream live JSON state (`qcy watch`), and adjust earbud settings.
- **Omarchy plugin (`hamid.qcy`)**: bar widget and scrollable panel wrapping `qcy watch`, modeled on `hamid.soundpeats`.

Tested on a QCY Wuqi-chipset model (vendor ID `0x5D45`, firmware `v3.0.13`) advertising BLE company ID `0x521C` and GATT control service `0000a001-0000-1000-8000-00805f9b34fb`.

## Supported Features

| Feature | CLI | Plugin |
| --- | --- | --- |
| Battery & charging (L / R / Case) | `qcy status` | Bar + panel + low-battery notifications |
| Firmware version (L / R) | `qcy status` | Device section |
| Noise control (Normal, 5 ANC modes incl. Adaptive & Wind, Transparency levels 1–6 & Vocal) | `qcy mode <mode> [level]`, `qcy transparency <1-6\|vocal>` | Bar right-click cycle + scene chips + level sliders |
| Game / low-latency mode | `qcy game <on\|off>` | Toggle |
| Sleep mode | `qcy sleep <on\|off>` | Toggle |
| LDAC codec | `qcy ldac <on\|off>` | Toggle |
| Dual-device / multipoint | `qcy multipoint <on\|off>` | Toggle |
| In-ear wear detection | `qcy wear <on\|off> [musicIdx] [ancIdx]` | Toggle |
| In-ear sensitivity | `qcy inear-sens <level>` | Slider |
| Prompt tone volume (`0–15`) | `qcy prompt-volume <0-15>` | Slider |
| Voice prompt language | `qcy voice-lang <code>` | Readout |
| L/R balance (`0–100`, `50` = center) | `qcy balance <0-100>` | Slider |
| Earbud volume | `qcy volume <left> [right]` | Slider |
| Auto power-off | `qcy auto-off <minutes\|off>` | Dropdown |
| Standby (raw) | `qcy status` | Readout |
| 20-band parametric EQ (`MULTIEQ2`) | `qcy eq`, `qcy eq set ...`, `qcy eq json ...`, `qcy eq reset` | Readout + reset to flat |
| Touch gestures (10 gestures × 12 actions) | `qcy key <gesture> <action>` | Collapsible gesture dropdowns |
| Rename device | `qcy name <new-name>` | Input + Save |
| Find buds (LED flash) | `qcy find <on\|off>` | Toggle button |
| Raw TLV command | `qcy raw <cmd-hex> [data-hex...]` | — |

## Install

### 1. Go CLI

Requires Go 1.24+ and BlueZ running on Linux.

```sh
go install github.com/hamidriaz1998/qcy@latest
```

Or build from a local checkout:

```sh
go build -o ~/go/bin/qcy .
```

### 2. Omarchy Plugin

Copy (or symlink) `plugin/hamid.qcy` into `~/.config/omarchy/plugins/`:

```sh
cp -r plugin/hamid.qcy ~/.config/omarchy/plugins/hamid.qcy
omarchy plugin validate ~/.config/omarchy/plugins/hamid.qcy
omarchy plugin enable hamid.qcy right
```

The plugin runs `~/go/bin/qcy watch` first and falls back to `qcy` on `PATH`.

## Usage

```sh
qcy status                 # human-readable status
qcy status --json          # JSON state snapshot
qcy watch                  # stream JSON state lines; accept commands on stdin
qcy mode anc               # off | anc | adaptive | indoor | commute | noisy | wind | transparency | vocal
qcy mode adaptive          # Adaptive ANC (mode=1, subScene=5)
qcy anc noisy 2            # ANC scene 3, level 2 (0-2)
qcy transparency 5         # Transparency level 5 (1-6)
qcy transparency vocal     # Vocal-enhanced transparency (mode=3, subScene=2)
qcy game on
qcy ldac on
qcy prompt-volume 6
qcy balance 50
qcy eq                     # show 20-band parametric EQ
qcy eq set 3 -12 60:5:0.5:2 200:-7:0.7:2
qcy eq reset
qcy key hold-right anc
```

Pass `--addr XX:XX:XX:XX:XX:XX` (or set `QCY_ADDR`) to target a specific BLE address instead of auto-discovering by company ID `0x521C`.

### IPC Commands (Omarchy)

```sh
omarchy-shell ipc call hamid.qcy toggle
omarchy-shell ipc call hamid.qcy cycle
omarchy-shell ipc call hamid.qcy mode anc
```

## Protocol Notes

- Control service: `0000a001-0000-1000-8000-00805f9b34fb`
  - `00001001`: TLV command write (`write-without-response`)
  - `00001002`: TLV state read / notify
  - `00000007`: firmware version (L/R)
  - `00000008`: battery (L/R/Case + charging bit)
  - `0000000d`: touch gesture key/action pairs
- Framing: `[0xFF] [payload_len] [cmd_id] [len] [data...]`; query with `[0xFF, 0x03, 0xFE, 0x01, cmd_id]`.
- Prompt tone volume (`0x1D`) uses the 2-byte payload `[level, 0x00]` on newer firmware.
- ANC modes (`0x17`, `[modeId, subScene, level]`):
  - Normal: `(2, 0, 0)`
  - ANC scenes 1–3 (`indoor`/`commute`/`noisy`): `(1, 1..3, 0..2)`
  - Wind ANC: `(1, 4, 0)`
  - Adaptive ANC: `(1, 5, 0)`
  - Transparency ambient (levels 1–6): `(3, 1, 1..6)`
  - Transparency vocal enhance: `(3, 2, 0)`
- Firmware enforces a cooldown (~1.5–2.5 s) between consecutive ANC mode changes.

## Development

```sh
go test -v ./...
```

## License

MIT
