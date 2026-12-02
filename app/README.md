# DobotLink

One Tauri + Three.js window for the local DobotLink bridge. It shows whether the bridge is up, which arm is attached, the latest pose, and an interactive 3D schematic driven by the arm's live joint angles. The hardware service stays the Go program `dobotlink`.

The window follows the Omarchy theme at `~/.local/state/omarchy/current/theme/colors.toml`. When that file is missing the accent is `#FFD60A`. Border corners follow Hyprland's `decoration:rounding`.

## Shortcuts

| Key | Action |
| --- | --- |
| `?` | Show or hide the shortcut list |
| `Space` | Start the bridge when it is down, or refresh when it is up |
| `J` / `Down` | Select the next device |
| `K` / `Up` | Select the previous device |
| `R` | Refresh |
| `C` | Reset 3D camera |
| `Q` | Quit |

## Commands

```sh
dobotlink-app open
dobotlink-app status --json
```

`status` exits 0 when the bridge answers and 1 when it does not. Errors go to stderr.

```sh
npm run prepare-dist
./bin/build
./bin/test
./bin/install
```

`bin/install` copies the binary to `~/.local/bin/dobotlink-app` and adds a launcher entry. It does not change Omarchy's own config.
