# ptr

Keyboard pointer control for Wayland, written in Go. It grabs the keyboard with a `wlr-layer-shell` overlay and injects pointer events through `wlr-virtual-pointer`. One binary, one JSON config file.

## How it works

- Maps a transparent `wlr-layer-shell` overlay that holds exclusive keyboard focus
- Injects input with `wlr-virtual-pointer` using relative motion, button and axis events
- Routes every key press through the binding table in the config file
- Separates a tap from a hold per speed group with a configurable window
- Scales the speed toward the cap while a key is held, closing half of the remaining gap every `halflife_ms`
- Moves a longer step on a second tap within 200 ms, at three quarters of the plain to shifted tap distance
- Enforces a single instance with `flock` on `$XDG_RUNTIME_DIR/ptr.lock`

## Features

- Slow and fast movement, tap to nudge, double tap to cover a longer step and hold to accelerate
- Left, right and middle click
- Drag with a held button key and movement keys
- Scrolling on the same acceleration curve
- `shift` modifier for fast movement, fast scrolling and right click
- HUD capsule at the top center shows the session is active
- Key bindings, speeds and acceleration configurable in JSON
- Invalid config falls back to the built in defaults

## Build

Dependencies: Go 1.27. No cgo.

```bash
go build -ldflags="-s -w" .
```

## Usage

```bash
./ptr
```

### Options

| Option | Function |
|------|------|
| `--help` | show the help page |

### Shortcuts

Default bindings, all configurable.

| Key | Function |
|------|------|
| `wasd` | move the cursor, slow |
| `shift+wasd` | move the cursor, fast |
| `space`, `h` | left click, hold and move to drag |
| `shift+space`, `l` | right click |
| `i` | middle click |
| `j`, `k` | scroll down and up |
| `shift+j`, `shift+k` | scroll fast |
| `esc`, `q` | quit |

## Configuration

On first start `ptr` writes the defaults to `~/.config/ptr/config.json`. An invalid config logs a warning and falls back to the defaults.

```json
{
  "bindings": {
    "w":     { "do": "move",   "dx": 0,  "dy": -1, "speed": "slow" },
    "space": { "do": "button", "button": "left" },
    "j":     { "do": "scroll", "dy": 1,  "speed": "scroll_slow" },
    "esc":   { "do": "quit" }
  },
  "speeds": {
    "slow":        { "tap": 5,  "rate": 250,  "window_ms": 200 },
    "fast":        { "tap": 50, "rate": 1300, "window_ms": 0 },
    "scroll_slow": { "tap": 0,  "rate": 200,  "window_ms": 0 },
    "scroll_fast": { "tap": 0,  "rate": 480,  "window_ms": 0 }
  },
  "accel": { "halflife_ms": 1000, "max": 4 }
}
```

A binding key is a key name with optional `shift+`, `ctrl+`, `alt+` and `super+` prefixes, for example `x` or `shift+ctrl+j`.

- The `move` and `scroll` actions take `dx`, `dy` and a `speed` group
- The `button` action takes `left`, `right` or `middle`
- A speed group takes a `tap` step in pixels, a `rate` in pixels per second and a `window_ms` tap window
- Speeds cap at `rate` times `accel.max`

## Limitations

- Requires a compositor with `wlr-layer-shell-unstable-v1`, `wlr-virtual-pointer-unstable-v1` and `wp-viewporter`
- The overlay opens on the output the compositor picks, not on the output under the pointer
- A `tap` below 1 px may not move the visible cursor on scale 1 outputs

## License

MIT, see [LICENSE](LICENSE).
