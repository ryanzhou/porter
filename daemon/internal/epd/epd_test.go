package epd

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"testing"
	"time"
	"unsafe"
)

// fake is a controller on a bus: it records what it is sent, and raises
// BUSY as a panel does, on a clock of its own that moves only when the
// driver sleeps.
type fake struct {
	now   time.Time
	limit int
	dc    bool
	rst   bool
	// cmds is what arrived, as commands with their data; chunks the
	// length of every transfer.
	cmds   []sent
	chunks []int
	// busyUntil is when BUSY falls. absent: nothing is connected and
	// BUSY stays low. stuck: once raised, it never falls.
	busyUntil time.Time
	absent    bool
	stuck     bool
	// resets counts RST pulses.
	resets int
}

type sent struct {
	cmd  byte
	data []byte
}

func newFake() *fake { return &fake{now: time.Unix(1_700_000_000, 0), limit: 4096, rst: true} }

func (f *fake) panel() *Panel {
	return &Panel{SPI: f, Pins: f, Sleep: func(d time.Duration) { f.now = f.now.Add(d) }, Now: func() time.Time { return f.now }}
}

func (f *fake) MaxTransfer() int { return f.limit }

func (f *fake) Write(p []byte) error {
	if len(p) > f.limit {
		return fmt.Errorf("transfer of %d bytes over the limit of %d", len(p), f.limit)
	}
	f.chunks = append(f.chunks, len(p))
	if !f.dc {
		for _, c := range p {
			f.cmds = append(f.cmds, sent{cmd: c})
			f.command(c)
		}
		return nil
	}
	last := &f.cmds[len(f.cmds)-1]
	last.data = append(last.data, p...)
	return nil
}

// command makes BUSY do what a panel's does: a few milliseconds for a
// software reset, longer to fill memory, three seconds for a picture.
func (f *fake) command(c byte) {
	if f.absent {
		return
	}
	switch c {
	case cmdSoftReset:
		f.busyUntil = f.now.Add(2 * time.Millisecond)
	case cmdAutoWriteRed, cmdAutoWriteBW:
		f.busyUntil = f.now.Add(15 * time.Millisecond)
	case cmdActivate:
		f.busyUntil = f.now.Add(3 * time.Second)
	}
}

func (f *fake) Reset(high bool) error {
	if !f.rst && high {
		f.resets++
	}
	f.rst = high
	return nil
}

func (f *fake) DC(high bool) error { f.dc = high; return nil }

func (f *fake) Busy() (bool, error) {
	if f.absent {
		return false, nil
	}
	if f.stuck && !f.busyUntil.IsZero() {
		return true, nil
	}
	return f.now.Before(f.busyUntil), nil
}

// waveshareInit is 1Gray_Init in Waveshare's epd3in7.py, written out
// from their code.
func waveshareInit() []sent {
	return []sent{
		{0x12, nil},
		{0x46, []byte{0xF7}},
		{0x47, []byte{0xF7}},
		{0x01, []byte{0xDF, 0x01, 0x00}},
		{0x03, []byte{0x00}},
		{0x04, []byte{0x41, 0xA8, 0x32}},
		{0x11, []byte{0x03}},
		{0x3C, []byte{0x03}},
		{0x0C, []byte{0xAE, 0xC7, 0xC3, 0xC0, 0xC0}},
		{0x18, []byte{0x80}},
		{0x2C, []byte{0x44}},
		{0x37, []byte{0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0x4F, 0xFF, 0xFF, 0xFF, 0xFF}},
		{0x44, []byte{0x00, 0x00, 0x17, 0x01}},
		{0x45, []byte{0x00, 0x00, 0xDF, 0x01}},
		{0x22, []byte{0xCF}},
	}
}

func same(t *testing.T, what string, got, want []sent) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d commands, want %d:\n%v", what, len(got), len(want), commands(got))
	}
	for i := range want {
		if got[i].cmd != want[i].cmd || !bytes.Equal(got[i].data, want[i].data) {
			t.Fatalf("%s: command %d is %#02x % x, want %#02x % x", what, i, got[i].cmd, short(got[i].data), want[i].cmd, short(want[i].data))
		}
	}
}

func commands(s []sent) string {
	var b bytes.Buffer
	for _, c := range s {
		fmt.Fprintf(&b, "%#02x(%d) ", c.cmd, len(c.data))
	}
	return b.String()
}

func short(b []byte) []byte {
	if len(b) > 16 {
		return b[:16]
	}
	return b
}

func testFrame(seed byte) []byte {
	f := make([]byte, FrameSize)
	for i := range f {
		f[i] = byte(i) ^ seed
	}
	return f
}

// A full refresh is Waveshare's initialisation, the picture into the
// black and white memory, the full waveform (1Gray_GC), the update, and
// deep sleep.
func TestFull(t *testing.T) {
	f := newFake()
	frame := testFrame(0)
	if err := f.panel().Full(frame); err != nil {
		t.Fatal(err)
	}
	want := append(waveshareInit(),
		sent{0x4E, []byte{0, 0}}, sent{0x4F, []byte{0, 0}}, sent{0x24, frame},
		sent{0x32, lut1GrayGC[:]}, sent{0x20, nil}, sent{0x10, []byte{0x03}})
	same(t, "full refresh", f.cmds, want)
	if f.resets != 1 {
		t.Errorf("%d resets, want 1 to wake the panel", f.resets)
	}
	if lut1GrayGC[0] != 0x2A || lut1GrayGC[104] != 0x22 || lut1GrayGC[55] != 0x02 {
		t.Error("the full waveform is not Waveshare's 1Gray_GC")
	}
}

// A fast refresh tells the controller what is on the panel, in the red
// memory, before the new picture, and uses the waveform that moves only
// what changes (1Gray_DU).
func TestFast(t *testing.T) {
	f := newFake()
	before, frame := testFrame(1), testFrame(2)
	if err := f.panel().Fast(before, frame); err != nil {
		t.Fatal(err)
	}
	want := append(waveshareInit(),
		sent{0x4E, []byte{0, 0}}, sent{0x4F, []byte{0, 0}}, sent{0x26, before},
		sent{0x4E, []byte{0, 0}}, sent{0x4F, []byte{0, 0}}, sent{0x24, frame},
		sent{0x32, lut1GrayDU[:]}, sent{0x20, nil}, sent{0x10, []byte{0x03}})
	same(t, "fast refresh", f.cmds, want)
	if lut1GrayDU[10] != 0x01 || lut1GrayDU[11] != 0x2A || lut1GrayDU[20] != 0x0A || lut1GrayDU[21] != 0x55 {
		t.Error("the fast waveform is not Waveshare's 1Gray_DU")
	}
}

func TestChunking(t *testing.T) {
	for _, limit := range []int{4096, 1000, 64, 1} {
		f := newFake()
		f.limit = limit
		frame := testFrame(3)
		if err := f.panel().Full(frame); err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		for _, n := range f.chunks {
			if n > limit {
				t.Fatalf("limit %d: a transfer of %d bytes", limit, n)
			}
		}
		for _, c := range f.cmds {
			if c.cmd == 0x24 && !bytes.Equal(c.data, frame) {
				t.Fatalf("limit %d: the picture did not arrive whole", limit)
			}
		}
	}
}

func TestDetect(t *testing.T) {
	f := newFake()
	ok, err := f.panel().Detect()
	if err != nil || !ok {
		t.Fatalf("a panel that raises and lowers BUSY: %v, %v", ok, err)
	}
	if last := f.cmds[len(f.cmds)-1]; last.cmd != cmdDeepSleep {
		t.Errorf("the panel is left awake: last command %#02x", last.cmd)
	}

	f = newFake()
	f.absent = true
	start := f.now
	ok, err = f.panel().Detect()
	if err != nil || ok {
		t.Fatalf("nothing connected: %v, %v", ok, err)
	}
	if took := f.now.Sub(start); took > time.Second {
		t.Errorf("finding nothing took %v", took)
	}

	f = newFake()
	f.stuck = true
	ok, err = f.panel().Detect()
	if err != nil || ok {
		t.Fatalf("BUSY that never falls: %v, %v", ok, err)
	}
}

// A panel whose BUSY only rises when its memory is filled is still found.
func TestDetectSecondChance(t *testing.T) {
	f := newFake()
	p := f.panel()
	// A software reset too short to be seen.
	p.Pins = slowReset{f}
	ok, err := p.Detect()
	if err != nil || !ok {
		t.Fatalf("%v, %v", ok, err)
	}
}

type slowReset struct{ *fake }

func (s slowReset) Busy() (bool, error) {
	if len(s.cmds) > 0 && s.cmds[len(s.cmds)-1].cmd == cmdSoftReset {
		return false, nil
	}
	return s.fake.Busy()
}

func TestBusyTimeout(t *testing.T) {
	f := newFake()
	f.stuck = true
	start := f.now
	err := f.panel().Full(testFrame(0))
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("got %v, want a timeout", err)
	}
	if took := f.now.Sub(start); took > 20*time.Second {
		t.Errorf("gave up after %v", took)
	}
}

func TestPackRotation(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, Width, Height))
	for i := range img.Pix {
		img.Pix[i] = 0xFF
	}
	// The top left corner, and a pixel one to the right of it.
	img.SetGray(0, 0, color.Gray{})
	img.SetGray(1, 0, color.Gray{})
	at := func(frame []byte, col, row int) bool { return frame[row*rowBytes+col/8]&(0x80>>(col%8)) == 0 }
	count := func(frame []byte) (n int) {
		for _, b := range frame {
			for ; b != 0xFF; b |= b + 1 {
				n++
			}
		}
		return n
	}

	frame := Pack(img, false)
	// The landscape picture's top row runs up the memory's first
	// column: its left end is the memory's last row.
	if !at(frame, 0, ramHeight-1) || !at(frame, 0, ramHeight-2) || count(frame) != 2 {
		t.Errorf("upright: the corner is not at column 0 of the last rows (%d black)", count(frame))
	}
	if frame[(ramHeight-1)*rowBytes] != 0x7F {
		t.Errorf("upright: byte %#02x, want the high bit for the first column", frame[(ramHeight-1)*rowBytes])
	}

	frame = Pack(img, true)
	// Upside down, the same corner is the opposite one.
	if !at(frame, ramWidth-1, 0) || !at(frame, ramWidth-1, 1) || count(frame) != 2 {
		t.Errorf("upside down: the corner is not at the last column of the first rows (%d black)", count(frame))
	}
	if frame[rowBytes-1] != 0xFE {
		t.Errorf("upside down: byte %#02x, want the low bit for the last column", frame[rowBytes-1])
	}
}

// The structures handed to the kernel have its sizes.
func TestKernelStructs(t *testing.T) {
	for name, got := range map[string][2]uintptr{
		"gpiochip_info":        {unsafe.Sizeof(gpiochipInfo{}), 68},
		"gpio_v2_line_request": {unsafe.Sizeof(gpioLineRequest{}), 592},
		"gpio_v2_line_config":  {unsafe.Sizeof(gpioLineConfig{}), 272},
		"gpio_v2_line_values":  {unsafe.Sizeof(gpioLineValues{}), 16},
		"spi_ioc_transfer":     {unsafe.Sizeof(spiTransfer{}), 32},
	} {
		if got[0] != got[1] {
			t.Errorf("%s: %d bytes, want %d", name, got[0], got[1])
		}
	}
	for name, got := range map[string][2]uintptr{
		"GPIO_GET_CHIPINFO_IOCTL":       {gpioGetChipInfo, 0x8044B401},
		"GPIO_V2_GET_LINE_IOCTL":        {gpioGetLine, 0xC250B407},
		"GPIO_V2_LINE_GET_VALUES_IOCTL": {gpioGetValues, 0xC010B40E},
		"GPIO_V2_LINE_SET_VALUES_IOCTL": {gpioSetValues, 0xC010B40F},
		"SPI_IOC_WR_MODE":               {spiWrMode, 0x40016B01},
		"SPI_IOC_WR_MAX_SPEED_HZ":       {spiWrMaxSpeed, 0x40046B04},
		"SPI_IOC_MESSAGE(1)":            {spiMessage1, 0x40206B00},
	} {
		if got[0] != got[1] {
			t.Errorf("%s: %#x, want %#x", name, got[0], got[1])
		}
	}
}
