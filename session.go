package main

import (
	"fmt"
	"image"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/rajveermalviya/go-wayland/wayland/client"
	"github.com/rajveermalviya/go-wayland/wayland/stable/viewporter"
	"golang.org/x/sys/unix"

	"ptr/internal/wlr/layer_shell"
	"ptr/internal/wlr/virtual_pointer"
)

// tickInterval is the interval of the held-key movement loop
const tickInterval = 15 * time.Millisecond

// doubleTapWindow is the maximum gap between two presses of the same move
// key that counts as a double tap
const doubleTapWindow = 200 * time.Millisecond

// heldKey records one pressed movement key and its locked binding
type heldKey struct {
	since time.Time
	act   binding
}

// session owns the wayland objects used by one pointer-control session
type session struct {
	rt    runtime
	start time.Time
	mu    sync.Mutex

	display        *client.Display
	ctx            *client.Context
	registry       *client.Registry
	compositor     *client.Compositor
	shm            *client.Shm
	seat           *client.Seat
	viewporter     *viewporter.Viewporter
	layerShell     *layer_shell.LayerShell
	pointerManager *virtual_pointer.VirtualPointerManager

	surface      *client.Surface
	layerSurface *layer_shell.LayerSurface
	viewport     *viewporter.Viewport
	hudBuffer    *client.Buffer
	hudMem       []byte
	pointer      *virtual_pointer.VirtualPointer
	obsPointer   *client.Pointer
	keyboard     *client.Keyboard
	output       *client.Output
	outputs      []*client.Output

	width      uint32
	height     uint32
	posX       float64
	posY       float64
	posReady   bool
	pressed    map[uint32]heldKey
	buttonKeys map[uint32]uint32
	modDown    map[uint32]bool
	doubleTaps map[uint32]time.Time
	configured bool
	attached   bool
	done       bool
	fatal      error
}

// run executes one pointer-control session
func run(rt runtime) error {
	s, err := newSession(rt)
	if err != nil {
		return err
	}
	if err := s.createOverlay(); err != nil {
		return err
	}
	if err := s.attachHUD(); err != nil {
		return err
	}
	if err := s.waitPosition(); err != nil {
		return err
	}
	if err := s.createPointer(); err != nil {
		return err
	}
	if err := s.clearInputRegion(); err != nil {
		return err
	}
	go s.accelLoop()
	logInfo("已接管键盘")
	return s.loop()
}

// newSession connects to the compositor and binds the required globals
func newSession(rt runtime) (*session, error) {
	display, err := client.Connect("")
	if err != nil {
		return nil, fmt.Errorf("连接 wayland 失败: %w", err)
	}
	s := &session{
		rt:         rt,
		start:      time.Now(),
		display:    display,
		ctx:        display.Context(),
		pressed:    map[uint32]heldKey{},
		buttonKeys: map[uint32]uint32{},
		modDown:    map[uint32]bool{},
		doubleTaps: map[uint32]time.Time{},
	}
	display.SetErrorHandler(s.handleDisplayError)
	registry, err := display.GetRegistry()
	if err != nil {
		return nil, fmt.Errorf("获取 registry 失败: %w", err)
	}
	s.registry = registry
	registry.SetGlobalHandler(s.handleRegistryGlobal)
	s.roundTrip()
	s.roundTrip()
	if s.fatal != nil {
		return nil, s.fatal
	}
	if err := s.checkGlobals(); err != nil {
		return nil, err
	}
	return s, nil
}

// roundTrip blocks until the compositor processed all pending requests
func (s *session) roundTrip() {
	callback, err := s.display.Sync()
	if err != nil {
		s.setFatal(fmt.Errorf("同步 display 失败: %w", err))
		return
	}
	defer callback.Destroy()
	done := false
	callback.SetDoneHandler(func(client.CallbackDoneEvent) { done = true })
	for !done {
		if err := s.ctx.Dispatch(); err != nil {
			s.setFatal(fmt.Errorf("接收事件失败: %w", err))
			return
		}
	}
}

// handleRegistryGlobal binds each global the session needs
func (s *session) handleRegistryGlobal(e client.RegistryGlobalEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch e.Interface {
	case "wl_compositor":
		obj := client.NewCompositor(s.ctx)
		if err := s.registry.Bind(e.Name, e.Interface, e.Version, obj); err != nil {
			s.setFatal(fmt.Errorf("绑定 wl_compositor 失败: %w", err))
			return
		}
		s.compositor = obj
	case "wl_shm":
		obj := client.NewShm(s.ctx)
		if err := s.registry.Bind(e.Name, e.Interface, e.Version, obj); err != nil {
			s.setFatal(fmt.Errorf("绑定 wl_shm 失败: %w", err))
			return
		}
		s.shm = obj
	case "wl_output":
		obj := client.NewOutput(s.ctx)
		if err := s.registry.Bind(e.Name, e.Interface, e.Version, obj); err != nil {
			s.setFatal(fmt.Errorf("绑定 wl_output 失败: %w", err))
			return
		}
		s.outputs = append(s.outputs, obj)
	case "wl_seat":
		if s.seat != nil {
			return
		}
		obj := client.NewSeat(s.ctx)
		if err := s.registry.Bind(e.Name, e.Interface, e.Version, obj); err != nil {
			s.setFatal(fmt.Errorf("绑定 wl_seat 失败: %w", err))
			return
		}
		s.seat = obj
		obj.SetCapabilitiesHandler(s.handleSeatCapabilities)
	case "wp_viewporter":
		obj := viewporter.NewViewporter(s.ctx)
		if err := s.registry.Bind(e.Name, e.Interface, e.Version, obj); err != nil {
			s.setFatal(fmt.Errorf("绑定 wp_viewporter 失败: %w", err))
			return
		}
		s.viewporter = obj
	case "zwlr_layer_shell_v1":
		obj := layer_shell.NewLayerShell(s.ctx)
		if err := s.registry.Bind(e.Name, e.Interface, e.Version, obj); err != nil {
			s.setFatal(fmt.Errorf("绑定 zwlr_layer_shell_v1 失败: %w", err))
			return
		}
		s.layerShell = obj
	case "zwlr_virtual_pointer_manager_v1":
		obj := virtual_pointer.NewVirtualPointerManager(s.ctx)
		if err := s.registry.Bind(e.Name, e.Interface, e.Version, obj); err != nil {
			s.setFatal(fmt.Errorf("绑定 zwlr_virtual_pointer_manager_v1 失败: %w", err))
			return
		}
		s.pointerManager = obj
	}
}

// handleSeatCapabilities attaches the keyboard once the seat offers one
func (s *session) handleSeatCapabilities(e client.SeatCapabilitiesEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	haveKeyboard := e.Capabilities&uint32(client.SeatCapabilityKeyboard) != 0
	if !haveKeyboard || s.keyboard != nil {
		return
	}
	keyboard, err := s.seat.GetKeyboard()
	if err != nil {
		s.setFatal(fmt.Errorf("获取 keyboard 失败: %w", err))
		return
	}
	keyboard.SetKeyHandler(s.handleKey)
	keyboard.SetKeymapHandler(s.handleKeymap)
	s.keyboard = keyboard
}

// checkGlobals reports the globals the compositor did not offer
func (s *session) checkGlobals() error {
	missing := []struct {
		name string
		ok   bool
	}{
		{"wl_compositor", s.compositor != nil},
		{"wl_shm", s.shm != nil},
		{"wl_seat", s.seat != nil},
		{"wp_viewporter", s.viewporter != nil},
		{"zwlr_layer_shell_v1", s.layerShell != nil},
		{"zwlr_virtual_pointer_manager_v1", s.pointerManager != nil},
		{"wl_keyboard", s.keyboard != nil},
	}
	var names strings.Builder
	for _, m := range missing {
		if !m.ok {
			names.WriteByte(' ')
			names.WriteString(m.name)
		}
	}
	if names.Len() > 0 {
		return fmt.Errorf("compositor 缺少协议:%s", names.String())
	}
	return nil
}

// createOverlay maps a transparent layer surface covering the whole output
func (s *session) createOverlay() error {
	surface, err := s.compositor.CreateSurface()
	if err != nil {
		return fmt.Errorf("创建 surface 失败: %w", err)
	}
	s.surface = surface
	layerSurface, err := s.layerShell.GetLayerSurface(
		surface, nil, uint32(layer_shell.LayerShellLayerOverlay), "ptr",
	)
	if err != nil {
		return fmt.Errorf("创建 layer surface 失败: %w", err)
	}
	s.layerSurface = layerSurface
	anchor := layer_shell.LayerSurfaceAnchorTop |
		layer_shell.LayerSurfaceAnchorBottom |
		layer_shell.LayerSurfaceAnchorLeft |
		layer_shell.LayerSurfaceAnchorRight
	if err := layerSurface.SetAnchor(uint32(anchor)); err != nil {
		return fmt.Errorf("设置 anchor 失败: %w", err)
	}
	if err := layerSurface.SetExclusiveZone(-1); err != nil {
		return fmt.Errorf("设置 exclusive zone 失败: %w", err)
	}
	interactivity := uint32(layer_shell.LayerSurfaceKeyboardInteractivityExclusive)
	if err := layerSurface.SetKeyboardInteractivity(interactivity); err != nil {
		return fmt.Errorf("设置 keyboard interactivity 失败: %w", err)
	}
	surface.SetEnterHandler(s.handleSurfaceEnter)
	if err := s.attachObserverPointer(); err != nil {
		return err
	}
	viewport, err := s.viewporter.GetViewport(surface)
	if err != nil {
		return fmt.Errorf("创建 viewport 失败: %w", err)
	}
	s.viewport = viewport
	layerSurface.SetConfigureHandler(s.handleConfigure)
	layerSurface.SetClosedHandler(s.handleClosed)
	if err := surface.Commit(); err != nil {
		return fmt.Errorf("提交 surface 失败: %w", err)
	}
	for !s.configured && s.fatal == nil {
		if err := s.ctx.Dispatch(); err != nil {
			return fmt.Errorf("接收事件失败: %w", err)
		}
	}
	if s.fatal != nil {
		return s.fatal
	}
	return nil
}

// handleConfigure stores the output size and refreshes the capsule
func (s *session) handleConfigure(e layer_shell.LayerSurfaceConfigureEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.layerSurface.AckConfigure(e.Serial); err != nil {
		s.setFatal(fmt.Errorf("确认 configure 失败: %w", err))
		return
	}
	resized := s.configured && (s.width != e.Width || s.height != e.Height)
	s.width = e.Width
	s.height = e.Height
	s.posX = clampCoord(s.posX, float64(s.width))
	s.posY = clampCoord(s.posY, float64(s.height))
	s.configured = true
	if resized && s.attached {
		if err := s.attachHUD(); err != nil {
			s.setFatal(err)
		}
	}
}

// handleClosed stops the session when the compositor closes the surface
func (s *session) handleClosed(layer_shell.LayerSurfaceClosedEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.done = true
}

// attachHUD renders the capsule into a fullscreen buffer and maps it
func (s *session) attachHUD() error {
	pw := int(s.width) * hudScale
	ph := int(s.height) * hudScale
	img := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	ox := max((pw-hudWidth*hudScale)/2, 0) / hudScale
	drawHUD(img, ox, hudMarginY)
	buffer, mem, err := s.argbBuffer(pw, ph)
	if err != nil {
		return err
	}
	for i := 0; i < pw*ph; i++ {
		mem[4*i+0] = img.Pix[4*i+2]
		mem[4*i+1] = img.Pix[4*i+1]
		mem[4*i+2] = img.Pix[4*i+0]
		mem[4*i+3] = img.Pix[4*i+3]
	}
	s.hudBuffer = buffer
	s.hudMem = mem
	return s.placeHUD()
}

// placeHUD maps the fullscreen buffer stretched to the output size
func (s *session) placeHUD() error {
	if err := s.surface.Attach(s.hudBuffer, 0, 0); err != nil {
		return fmt.Errorf("附加 buffer 失败: %w", err)
	}
	if err := s.viewport.SetSource(0, 0, float64(s.width*hudScale), float64(s.height*hudScale)); err != nil {
		return fmt.Errorf("设置 viewport 源尺寸失败: %w", err)
	}
	if err := s.viewport.SetDestination(int32(s.width), int32(s.height)); err != nil {
		return fmt.Errorf("设置 viewport 目标尺寸失败: %w", err)
	}
	if err := s.surface.Damage(0, 0, int32(s.width), int32(s.height)); err != nil {
		return fmt.Errorf("标记 damage 失败: %w", err)
	}
	if err := s.surface.Commit(); err != nil {
		return fmt.Errorf("提交 surface 失败: %w", err)
	}
	s.attached = true
	return nil
}

// argbBuffer creates a shm buffer and returns it with its writable mapping
func (s *session) argbBuffer(width int, height int) (*client.Buffer, []byte, error) {
	size := int64(width * height * 4)
	fd, err := unix.MemfdCreate("ptr-shm", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, nil, fmt.Errorf("创建 memfd 失败: %w", err)
	}
	if err := unix.Ftruncate(fd, size); err != nil {
		unix.Close(fd)
		return nil, nil, fmt.Errorf("调整 memfd 大小失败: %w", err)
	}
	mem, err := unix.Mmap(fd, 0, int(size), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		unix.Close(fd)
		return nil, nil, fmt.Errorf("映射 memfd 失败: %w", err)
	}
	pool, err := s.shm.CreatePool(fd, int32(size))
	unix.Close(fd)
	if err != nil {
		return nil, nil, fmt.Errorf("创建 shm pool 失败: %w", err)
	}
	buffer, err := pool.CreateBuffer(0, int32(width), int32(height), int32(width*4), uint32(client.ShmFormatArgb8888))
	if err != nil {
		return nil, nil, fmt.Errorf("创建 buffer 失败: %w", err)
	}
	return buffer, mem, nil
}

// createPointer creates the virtual pointer locked to the overlay output
func (s *session) createPointer() error {
	pointer, err := s.pointerManager.CreateVirtualPointerWithOutput(s.seat, s.output)
	if err != nil {
		return fmt.Errorf("创建 virtual pointer 失败: %w", err)
	}
	s.pointer = pointer
	return nil
}

// attachObserverPointer starts watching the pointer for the initial position
func (s *session) attachObserverPointer() error {
	pointer, err := s.seat.GetPointer()
	if err != nil {
		return fmt.Errorf("获取 pointer 失败: %w", err)
	}
	pointer.SetEnterHandler(s.handlePointerEnter)
	s.obsPointer = pointer
	return nil
}

// handleSurfaceEnter records the output the overlay is shown on
func (s *session) handleSurfaceEnter(e client.SurfaceEnterEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.output = e.Output
}

// handlePointerEnter records the cursor position over the overlay
func (s *session) handlePointerEnter(e client.PointerEnterEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.posX = e.SurfaceX
	s.posY = e.SurfaceY
	s.posReady = true
}

// waitPosition waits for the output and the initial cursor position
func (s *session) waitPosition() error {
	timeout := time.AfterFunc(500*time.Millisecond, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.posReady {
			s.posX = float64(s.width) / 2
			s.posY = float64(s.height) / 2
			s.posReady = true
		}
	})
	defer timeout.Stop()
	for {
		s.mu.Lock()
		ready := s.posReady && s.output != nil
		s.mu.Unlock()
		if ready {
			return nil
		}
		if err := s.ctx.Dispatch(); err != nil {
			return fmt.Errorf("接收事件失败: %w", err)
		}
	}
}

// clearInputRegion makes the overlay transparent to pointer input
func (s *session) clearInputRegion() error {
	region, err := s.compositor.CreateRegion()
	if err != nil {
		return fmt.Errorf("创建 region 失败: %w", err)
	}
	if err := s.surface.SetInputRegion(region); err != nil {
		return fmt.Errorf("设置 input region 失败: %w", err)
	}
	if err := s.surface.Commit(); err != nil {
		return fmt.Errorf("提交 surface 失败: %w", err)
	}
	return nil
}

// lookup returns the binding for a key and modifier state if there is one
func (s *session) lookup(key uint32, mods uint32) (binding, bool) {
	b, ok := s.rt.bindings[bindingKey{code: key, mods: mods}]
	return b, ok
}

// currentMods returns the modifier bits of all held modifier keys
func (s *session) currentMods() uint32 {
	mods := uint32(0)
	for code, down := range s.modDown {
		if down {
			mods |= modifierKeys[code]
		}
	}
	return mods
}

// accelLoop moves the cursor for every held key at an accelerating speed
func (s *session) accelLoop() {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	halflife := time.Duration(s.rt.accel.HalflifeMs) * time.Millisecond
	maxMult := s.rt.accel.Max
	last := time.Now()
	for range ticker.C {
		s.mu.Lock()
		if s.done {
			s.mu.Unlock()
			return
		}
		now := time.Now()
		prev := last
		last = now
		dx := 0.0
		dy := 0.0
		scrollY := 0.0
		for key, hk := range s.pressed {
			a := hk.act
			held := now.Sub(hk.since)
			if held < a.speed.window {
				continue
			}
			rate := a.speed.rate
			if cur, ok := s.lookup(key, s.currentMods()); ok && cur.kind == a.kind {
				rate = cur.speed.rate
			}
			start := hk.since.Add(a.speed.window)
			if start.Before(prev) {
				start = prev
			}
			dt := now.Sub(start).Seconds()
			if dt <= 0 {
				continue
			}
			v := accelSpeed(rate, held, halflife, maxMult)
			if a.kind == actionScroll {
				scrollY += a.dirY * v * dt
				continue
			}
			dx += a.dirX * v * dt
			dy += a.dirY * v * dt
		}
		if dx != 0 || dy != 0 {
			s.move(dx, dy)
		}
		if scrollY != 0 {
			s.scroll(scrollY)
		}
		s.mu.Unlock()
	}
}

// loop dispatches wayland events until the session ends
func (s *session) loop() error {
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.releaseAllButtons()
	}()
	for {
		if s.isDone() {
			return s.fatalErr()
		}
		if err := s.ctx.Dispatch(); err != nil {
			if s.isDone() {
				return s.fatalErr()
			}
			return fmt.Errorf("接收事件失败: %w", err)
		}
	}
}

// isDone reports whether the session should end
func (s *session) isDone() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.done
}

// fatalErr returns the first fatal error of the session if there is one
func (s *session) fatalErr() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fatal
}

// handleKey turns a key press into a pointer action
func (s *session) handleKey(e client.KeyboardKeyEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pointer == nil {
		return
	}
	down := e.State == uint32(client.KeyboardKeyStatePressed)
	if _, isModifier := modifierKeys[e.Key]; isModifier {
		s.modDown[e.Key] = down
		return
	}
	mods := s.currentMods()
	if !down {
		delete(s.pressed, e.Key)
		if button, held := s.buttonKeys[e.Key]; held {
			delete(s.buttonKeys, e.Key)
			s.releaseButton(button)
		}
		return
	}
	if _, held := s.pressed[e.Key]; held {
		return
	}
	if _, held := s.buttonKeys[e.Key]; held {
		return
	}
	a, ok := s.lookup(e.Key, mods)
	if !ok {
		return
	}
	switch a.kind {
	case actionMove:
		if !s.posReady {
			return
		}
		now := time.Now()
		s.pressed[e.Key] = heldKey{since: now, act: a}
		step := a.speed.tap
		if mods&modShift == 0 {
			if prev, ok := s.doubleTaps[e.Key]; ok && now.Sub(prev) <= doubleTapWindow {
				step = s.doubleTapStep(e.Key, mods, a)
			}
		}
		s.doubleTaps[e.Key] = now
		if step != 0 {
			s.move(a.dirX*step, a.dirY*step)
		}
	case actionScroll:
		s.pressed[e.Key] = heldKey{since: time.Now(), act: a}
		if a.speed.tap != 0 {
			s.scroll(a.dirY * a.speed.tap)
		}
	case actionButton:
		s.buttonKeys[e.Key] = a.button
		s.pressButton(a.button)
	case actionQuit:
		s.releaseAllButtons()
		s.done = true
	}
}

// doubleTapStep returns the step of a second press inside the double tap
// window at three quarters of the distance between the plain tap and the
// shifted tap or the plain tap when the key has no shifted move variant
func (s *session) doubleTapStep(key uint32, mods uint32, a binding) float64 {
	variant, ok := s.lookup(key, mods^modShift)
	if !ok || variant.kind != actionMove {
		return a.speed.tap
	}
	return a.speed.tap + (variant.speed.tap-a.speed.tap)*0.75
}

// handleKeymap releases the keymap file descriptor sent by the compositor
func (s *session) handleKeymap(e client.KeyboardKeymapEvent) {
	unix.Close(e.Fd)
}

// move moves the cursor by a delta and clamps it to the output
func (s *session) move(dx float64, dy float64) {
	s.posX = clampCoord(s.posX+dx, float64(s.width))
	s.posY = clampCoord(s.posY+dy, float64(s.height))
	x := uint32(math.Round(s.posX))
	y := uint32(math.Round(s.posY))
	s.inject(s.pointer.MotionAbsolute(s.nowMs(), x, y, s.width, s.height), "motion")
	s.inject(s.pointer.Frame(), "frame")
}

// clampCoord keeps a coordinate inside the output range
func clampCoord(v float64, extent float64) float64 {
	return max(0, min(v, extent-1))
}

// scroll sends one vertical scroll step to the virtual pointer
func (s *session) scroll(value float64) {
	axis := uint32(client.PointerAxisVerticalScroll)
	s.inject(s.pointer.Axis(s.nowMs(), axis, value), "axis")
	s.inject(s.pointer.Frame(), "frame")
}

// pressButton presses a mouse button at the current cursor position
func (s *session) pressButton(button uint32) {
	s.inject(s.pointer.Button(s.nowMs(), button, uint32(client.PointerButtonStatePressed)), "button press")
	s.inject(s.pointer.Frame(), "frame")
}

// releaseButton releases a mouse button
func (s *session) releaseButton(button uint32) {
	s.inject(s.pointer.Button(s.nowMs(), button, uint32(client.PointerButtonStateReleased)), "button release")
	s.inject(s.pointer.Frame(), "frame")
}

// releaseAllButtons releases every held mouse button
func (s *session) releaseAllButtons() {
	for key, button := range s.buttonKeys {
		delete(s.buttonKeys, key)
		s.releaseButton(button)
	}
}

// inject records the first failed virtual pointer request
func (s *session) inject(err error, what string) {
	if err != nil {
		s.setFatal(fmt.Errorf("发送 %s 失败: %w", what, err))
	}
}

// nowMs returns milliseconds elapsed since the session started
func (s *session) nowMs() uint32 {
	return uint32(time.Since(s.start) / time.Millisecond)
}

// setFatal records the first fatal error and stops the session
func (s *session) setFatal(err error) {
	if s.fatal == nil {
		s.fatal = err
	}
	s.done = true
	s.ctx.Close()
}

// handleDisplayError stops the session on a compositor protocol error
func (s *session) handleDisplayError(e client.DisplayErrorEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setFatal(fmt.Errorf("wayland 协议错误: %v", e))
}
