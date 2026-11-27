package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// fileConfig is the on disk configuration format
type fileConfig struct {
	Bindings map[string]bindingSpec `json:"bindings"`
	Speeds   map[string]speedSpec   `json:"speeds"`
	Accel    accelSpec              `json:"accel"`
}

// bindingSpec describes what one key binding does
type bindingSpec struct {
	Do     string  `json:"do"`
	Dx     float64 `json:"dx,omitempty"`
	Dy     float64 `json:"dy,omitempty"`
	Button string  `json:"button,omitempty"`
	Speed  string  `json:"speed,omitempty"`
}

// speedSpec holds the movement parameters of one speed group
type speedSpec struct {
	Tap      float64 `json:"tap"`
	Rate     float64 `json:"rate"`
	WindowMs int64   `json:"window_ms"`
}

// accelSpec holds the acceleration curve parameters
type accelSpec struct {
	HalflifeMs int64   `json:"halflife_ms"`
	Max        float64 `json:"max"`
}

// defaultConfig returns the built in configuration
func defaultConfig() fileConfig {
	return fileConfig{
		Bindings: map[string]bindingSpec{
			"w":           {Do: "move", Dx: 0, Dy: -1, Speed: "slow"},
			"a":           {Do: "move", Dx: -1, Dy: 0, Speed: "slow"},
			"s":           {Do: "move", Dx: 0, Dy: 1, Speed: "slow"},
			"d":           {Do: "move", Dx: 1, Dy: 0, Speed: "slow"},
			"shift+w":     {Do: "move", Dx: 0, Dy: -1, Speed: "fast"},
			"shift+a":     {Do: "move", Dx: -1, Dy: 0, Speed: "fast"},
			"shift+s":     {Do: "move", Dx: 0, Dy: 1, Speed: "fast"},
			"shift+d":     {Do: "move", Dx: 1, Dy: 0, Speed: "fast"},
			"space":       {Do: "button", Button: "left"},
			"h":           {Do: "button", Button: "left"},
			"l":           {Do: "button", Button: "right"},
			"i":           {Do: "button", Button: "middle"},
			"shift+space": {Do: "button", Button: "right"},
			"j":           {Do: "scroll", Dy: 1, Speed: "scroll_slow"},
			"k":           {Do: "scroll", Dy: -1, Speed: "scroll_slow"},
			"shift+j":     {Do: "scroll", Dy: 1, Speed: "scroll_fast"},
			"shift+k":     {Do: "scroll", Dy: -1, Speed: "scroll_fast"},
			"esc":         {Do: "quit"},
			"q":           {Do: "quit"},
		},
		Speeds: map[string]speedSpec{
			"slow":        {Tap: 5, Rate: 250, WindowMs: 200},
			"fast":        {Tap: 50, Rate: 1300, WindowMs: 0},
			"scroll_slow": {Tap: 0, Rate: 200, WindowMs: 0},
			"scroll_fast": {Tap: 0, Rate: 480, WindowMs: 0},
		},
		Accel: accelSpec{HalflifeMs: 1000, Max: 4},
	}
}

// configPath returns the path of the configuration file
func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("获取 home 目录失败: %w", err)
	}
	return filepath.Join(home, ".config", "ptr", "config.json"), nil
}

// loadConfig reads the configuration file and creates it with the defaults
// when it does not exist yet
func loadConfig() (fileConfig, string, bool, error) {
	path, err := configPath()
	if err != nil {
		return fileConfig{}, "", false, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		cfg := defaultConfig()
		if err := writeConfig(path, cfg); err != nil {
			return fileConfig{}, path, false, err
		}
		return cfg, path, true, nil
	}
	if err != nil {
		return fileConfig{}, path, false, fmt.Errorf("读取配置失败: %w", err)
	}
	var cfg fileConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fileConfig{}, path, false, fmt.Errorf("解析配置失败: %w", err)
	}
	return cfg, path, false, nil
}

// writeConfig creates the configuration file together with its parent
// directory
func writeConfig(path string, cfg fileConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("写入配置失败: %w", err)
	}
	return nil
}

// bindingKey identifies a binding by its key code and modifiers
type bindingKey struct {
	code uint32
	mods uint32
}

// runtime holds the resolved configuration used by one session
type runtime struct {
	bindings map[bindingKey]binding
	accel    accelSpec
}

// resolve turns the file configuration into runtime bindings and validates it
func (c fileConfig) resolve() (runtime, error) {
	if c.Accel.HalflifeMs <= 0 {
		return runtime{}, fmt.Errorf("accel.halflife_ms 必须大于 0")
	}
	if c.Accel.Max < 1 {
		return runtime{}, fmt.Errorf("accel.max 必须大于等于 1")
	}
	groups := map[string]speedGroup{}
	for name, spec := range c.Speeds {
		if spec.Rate <= 0 {
			return runtime{}, fmt.Errorf("speeds.%s.rate 必须大于 0", name)
		}
		groups[name] = speedGroup{
			tap:    spec.Tap,
			rate:   spec.Rate,
			window: time.Duration(spec.WindowMs) * time.Millisecond,
		}
	}
	rt := runtime{
		bindings: map[bindingKey]binding{},
		accel:    c.Accel,
	}
	for name, spec := range c.Bindings {
		code, mods, err := parseKeyName(name)
		if err != nil {
			return runtime{}, err
		}
		b, err := resolveBinding(spec, groups)
		if err != nil {
			return runtime{}, fmt.Errorf("绑定 %s: %w", name, err)
		}
		rt.bindings[bindingKey{code: code, mods: mods}] = b
	}
	return rt, nil
}

// parseKeyName splits a binding name into a key code and its modifier bits
func parseKeyName(name string) (uint32, uint32, error) {
	parts := strings.Split(name, "+")
	mods := uint32(0)
	for _, part := range parts[:len(parts)-1] {
		bit, ok := modifierNames[part]
		if !ok {
			return 0, 0, fmt.Errorf("未知修饰键 %q", part)
		}
		mods |= bit
	}
	base := parts[len(parts)-1]
	code, ok := keyCodes[base]
	if !ok {
		return 0, 0, fmt.Errorf("未知按键 %q", base)
	}
	return code, mods, nil
}

// resolveBinding converts one binding spec to a runtime binding
func resolveBinding(spec bindingSpec, groups map[string]speedGroup) (binding, error) {
	switch spec.Do {
	case "move":
		g, err := lookupGroup(spec.Speed, groups)
		if err != nil {
			return binding{}, err
		}
		return binding{kind: actionMove, dirX: spec.Dx, dirY: spec.Dy, speed: g}, nil
	case "scroll":
		g, err := lookupGroup(spec.Speed, groups)
		if err != nil {
			return binding{}, err
		}
		return binding{kind: actionScroll, dirY: spec.Dy, speed: g}, nil
	case "button":
		button, ok := buttonCodes[spec.Button]
		if !ok {
			return binding{}, fmt.Errorf("未知按钮 %q", spec.Button)
		}
		return binding{kind: actionButton, button: button}, nil
	case "quit":
		return binding{kind: actionQuit}, nil
	}
	return binding{}, fmt.Errorf("未知动作 %q", spec.Do)
}

// lookupGroup returns the named speed group
func lookupGroup(name string, groups map[string]speedGroup) (speedGroup, error) {
	g, ok := groups[name]
	if !ok {
		return speedGroup{}, fmt.Errorf("未知速度组 %q", name)
	}
	return g, nil
}
