// Package epd drives a Waveshare Pico-ePaper-3.7: a 3.7-inch e-paper
// panel of 480 × 280 pixels with an SSD1677-class controller, wired to
// the Raspberry Pi's SPI bus and three of its GPIO lines.
//
// The register settings, the sequences and the waveform tables (LUTs)
// below are taken from Waveshare's drivers for this panel (epd3in7.py,
// EPD_3in7.c and Pico-ePaper-3.7.py), which carry this notice:
//
//	Copyright (c) Waveshare team
//
//	Permission is hereby granted, free of charge, to any person obtaining
//	a copy of this software and associated documnetation files (the
//	"Software"), to deal in the Software without restriction, including
//	without limitation the rights to use, copy, modify, merge, publish,
//	distribute, sublicense, and/or sell copies of the Software, and to
//	permit persons to whom the Software is furished to do so, subject to
//	the following conditions:
//
//	The above copyright notice and this permission notice shall be
//	included in all copies or substantial portions of the Software.
//
//	THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
//	EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
//	MERCHANTABILITY, FITNESS OR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
//	IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY
//	CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT,
//	TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE
//	SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
package epd

import (
	"errors"
	"fmt"
	"image"
	"time"
)

// The picture as the router draws it, in landscape.
const (
	Width  = 480
	Height = 280
)

// The controller's memory is the panel standing up: 280 pixels across
// (35 bytes, a bit per pixel, the leftmost in the high bit, 1 for white)
// and 480 rows.
const (
	ramWidth  = Height
	ramHeight = Width
	rowBytes  = ramWidth / 8
	// FrameSize is the length of a picture in the controller's layout.
	FrameSize = rowBytes * ramHeight
)

// Model is what the status calls the panel.
const Model = "Waveshare Pico-ePaper-3.7"

// SPI is the bus to the panel. There is nothing to read back: the
// module has no line for it.
type SPI interface {
	// Write sends p in one transfer, chip select held for its length.
	// p is never longer than MaxTransfer.
	Write(p []byte) error
	// MaxTransfer is the most one transfer may carry.
	MaxTransfer() int
}

// Pins are the panel's control lines.
type Pins interface {
	// Reset drives RST: false holds the controller in reset.
	Reset(high bool) error
	// DC drives D/C: false for a command byte, true for its data.
	DC(high bool) error
	// Busy reads BUSY: high while the controller is working.
	Busy() (bool, error)
}

// ErrTimeout is a controller that stayed busy for longer than it ever
// should: it has been unplugged, or is in a state nothing but taking the
// power away mends.
var ErrTimeout = errors.New("the display did not finish in time")

// Panel is the controller and its timing.
type Panel struct {
	SPI  SPI
	Pins Pins
	// Sleep and Now are the clock; tests replace them.
	Sleep func(time.Duration)
	Now   func() time.Time
}

// New returns a panel on the given bus and lines, on the real clock.
func New(spi SPI, pins Pins) *Panel {
	return &Panel{SPI: spi, Pins: pins, Sleep: time.Sleep, Now: time.Now}
}

// Waveforms. 1Gray_GC drives every pixel through black and white, which
// is the flash of a full refresh and clears what earlier pictures left.
// 1Gray_DU moves only the pixels that change, without a flash; it needs
// to be told what is on the panel (see Fast). 4Gray_GC and 1Gray_A2 are
// Waveshare's other two and are not used: the router draws in black and
// white only, and A2 leaves more behind than DU for little speed.
var (
	lut1GrayGC = [105]byte{
		0x2A, 0x05, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x05, 0x2A, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x2A, 0x15, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x05, 0x0A, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x02, 0x03, 0x0A, 0x00, 0x02, 0x06, 0x0A, 0x05, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x22, 0x22, 0x22, 0x22, 0x22,
	}
	lut1GrayDU = [105]byte{
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x01, 0x2A, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x0A, 0x55, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x05, 0x05, 0x00, 0x05, 0x03, 0x05, 0x05, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x22, 0x22, 0x22, 0x22, 0x22,
	}
)

// Timing. Waveshare's Raspberry Pi driver holds reset for 5 ms between
// 200 ms on either side, and gives the software reset 300 ms; its Pico
// drivers manage with 30, 3 and 30. Busy is polled every 10 ms, as theirs
// is. The limits on waiting are far beyond what the panel takes (a full
// refresh is about 3 s, filling the memory a few milliseconds): reaching
// one means the panel is gone, not that it is slow.
const (
	resetHigh   = 200 * time.Millisecond
	resetLow    = 5 * time.Millisecond
	softReset   = 300 * time.Millisecond
	busyPoll    = 10 * time.Millisecond
	setupLimit  = 2 * time.Second
	updateLimit = 15 * time.Second
)

// Controller commands, as the SSD1677's datasheet names them.
const (
	cmdGateSetting    = 0x01
	cmdGateVoltage    = 0x03
	cmdSourceVoltage  = 0x04
	cmdBooster        = 0x0C
	cmdDeepSleep      = 0x10
	cmdDataEntry      = 0x11
	cmdSoftReset      = 0x12
	cmdTempSensor     = 0x18
	cmdActivate       = 0x20
	cmdUpdateControl2 = 0x22
	cmdWriteBW        = 0x24
	cmdWriteRed       = 0x26
	cmdVCOM           = 0x2C
	cmdWriteLUT       = 0x32
	cmdDisplayOption  = 0x37
	cmdBorder         = 0x3C
	cmdRAMX           = 0x44
	cmdRAMY           = 0x45
	cmdAutoWriteRed   = 0x46
	cmdAutoWriteBW    = 0x47
	cmdRAMXCounter    = 0x4E
	cmdRAMYCounter    = 0x4F
)

// command sends a command byte and then its data, the data in as many
// transfers as the bus needs: the controller takes a stream of data
// broken up anywhere.
func (p *Panel) command(c byte, data ...byte) error {
	if err := p.Pins.DC(false); err != nil {
		return err
	}
	if err := p.SPI.Write([]byte{c}); err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	if err := p.Pins.DC(true); err != nil {
		return err
	}
	limit := max(p.SPI.MaxTransfer(), 1)
	for len(data) > 0 {
		n := min(len(data), limit)
		if err := p.SPI.Write(data[:n]); err != nil {
			return err
		}
		data = data[n:]
	}
	return nil
}

// reset pulses RST. It also wakes the controller from deep sleep, which
// nothing else does.
func (p *Panel) reset() error {
	for _, step := range []struct {
		high bool
		hold time.Duration
	}{{true, resetHigh}, {false, resetLow}, {true, resetHigh}} {
		if err := p.Pins.Reset(step.high); err != nil {
			return err
		}
		p.Sleep(step.hold)
	}
	return nil
}

// waitIdle waits for BUSY to fall.
func (p *Panel) waitIdle(limit time.Duration) error {
	until := p.Now().Add(limit)
	for {
		busy, err := p.Pins.Busy()
		if err != nil {
			return err
		}
		if !busy {
			return nil
		}
		if !p.Now().Before(until) {
			return ErrTimeout
		}
		p.Sleep(busyPoll)
	}
}

// init wakes the controller and sets it up for a black and white
// picture: Waveshare's 1Gray_Init. Deep sleep keeps nothing, so every
// picture starts here.
func (p *Panel) init() error {
	if err := p.reset(); err != nil {
		return err
	}
	if err := p.command(cmdSoftReset); err != nil {
		return err
	}
	p.Sleep(softReset)
	// Both memories are filled with a pattern, as Waveshare's code does
	// before anything is written to them.
	if err := p.command(cmdAutoWriteRed, 0xF7); err != nil {
		return err
	}
	if err := p.waitIdle(setupLimit); err != nil {
		return err
	}
	if err := p.command(cmdAutoWriteBW, 0xF7); err != nil {
		return err
	}
	if err := p.waitIdle(setupLimit); err != nil {
		return err
	}
	steps := []struct {
		c    byte
		data []byte
	}{
		{cmdGateSetting, []byte{0xDF, 0x01, 0x00}}, // 480 gate lines
		{cmdGateVoltage, []byte{0x00}},
		{cmdSourceVoltage, []byte{0x41, 0xA8, 0x32}},
		{cmdDataEntry, []byte{0x03}}, // x then y, both counting up
		{cmdBorder, []byte{0x03}},
		{cmdBooster, []byte{0xAE, 0xC7, 0xC3, 0xC0, 0xC0}},
		{cmdTempSensor, []byte{0x80}}, // the controller's own thermometer
		{cmdVCOM, []byte{0x44}},
		// Black and white, with the controller keeping the picture
		// before as well (the 0x4F).
		{cmdDisplayOption, []byte{0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0x4F, 0xFF, 0xFF, 0xFF, 0xFF}},
		{cmdRAMX, []byte{0x00, 0x00, 0x17, 0x01}}, // columns 0 to 279
		{cmdRAMY, []byte{0x00, 0x00, 0xDF, 0x01}}, // rows 0 to 479
		{cmdUpdateControl2, []byte{0xCF}},
	}
	for _, s := range steps {
		if err := p.command(s.c, s.data...); err != nil {
			return err
		}
	}
	return nil
}

// write puts a picture into one of the controller's two memories.
func (p *Panel) write(ram byte, frame []byte) error {
	if len(frame) != FrameSize {
		return fmt.Errorf("a picture for the display is %d bytes, not %d", FrameSize, len(frame))
	}
	if err := p.command(cmdRAMXCounter, 0x00, 0x00); err != nil {
		return err
	}
	if err := p.command(cmdRAMYCounter, 0x00, 0x00); err != nil {
		return err
	}
	return p.command(ram, frame...)
}

// update shows what is in memory with a waveform, waits for it, and puts
// the controller to sleep.
func (p *Panel) update(lut *[105]byte) error {
	if err := p.command(cmdWriteLUT, lut[:]...); err != nil {
		return err
	}
	if err := p.command(cmdActivate); err != nil {
		return err
	}
	if err := p.waitIdle(updateLimit); err != nil {
		return err
	}
	return p.sleep()
}

// sleep puts the controller into deep sleep (mode 2: memory not kept),
// where it draws next to nothing and the picture stays. Only a reset
// wakes it.
func (p *Panel) sleep() error {
	return p.command(cmdDeepSleep, 0x03)
}

// Full shows frame with a full refresh: about three seconds, the panel
// flashing black and white, and nothing of earlier pictures left.
func (p *Panel) Full(frame []byte) error {
	if err := p.init(); err != nil {
		return err
	}
	if err := p.write(cmdWriteBW, frame); err != nil {
		return err
	}
	return p.update(&lut1GrayGC)
}

// Fast shows frame with a fast refresh, in a fraction of a second and
// without a flash, given the picture that is on the panel now. Only the
// pixels that differ are driven, and the controller tells which those are
// by comparing its two memories: the picture before in the "red" one, the
// new one in the black and white one. Waveshare's own code keeps the
// controller awake between pictures, so that its memory still holds the
// last one; this panel sleeps between pictures, and so is told again.
func (p *Panel) Fast(before, frame []byte) error {
	if err := p.init(); err != nil {
		return err
	}
	if err := p.write(cmdWriteRed, before); err != nil {
		return err
	}
	if err := p.write(cmdWriteBW, frame); err != nil {
		return err
	}
	return p.update(&lut1GrayDU)
}

// Detection. Nothing can be read back over the bus, but BUSY says
// whether anything is listening: with the line pulled down, a panel
// raises it while it resets itself and while it fills its memory, and
// lowers it again within milliseconds, while a missing panel leaves it
// low. The software reset is tried first; filling the memory takes
// longer and is the second chance to see the line high.
const (
	watchReset = 50 * time.Millisecond
	watchFill  = 200 * time.Millisecond
	watchPoll  = 500 * time.Microsecond
)

// Detect reports whether a panel is connected, and leaves it asleep.
func (p *Panel) Detect() (bool, error) {
	if err := p.reset(); err != nil {
		return false, err
	}
	seen, err := p.raised(cmdSoftReset, nil, watchReset)
	if err == nil && !seen {
		seen, err = p.raised(cmdAutoWriteBW, []byte{0xF7}, watchFill)
	}
	if err != nil || !seen {
		return false, err
	}
	if err := p.waitIdle(setupLimit); err != nil {
		if errors.Is(err, ErrTimeout) {
			// A line that goes high and stays there is not a panel
			// that works.
			return false, nil
		}
		return false, err
	}
	return true, p.sleep()
}

// raised sends a command and reports whether BUSY went high within the
// time given.
func (p *Panel) raised(c byte, data []byte, within time.Duration) (bool, error) {
	if err := p.command(c, data...); err != nil {
		return false, err
	}
	until := p.Now().Add(within)
	for {
		busy, err := p.Pins.Busy()
		if err != nil || busy {
			return busy, err
		}
		if !p.Now().Before(until) {
			return false, nil
		}
		p.Sleep(watchPoll)
	}
}

// Pack turns a landscape picture (Width × Height; dark pixels, below
// half grey, are black) into the controller's layout. The panel's memory
// is the picture turned a quarter to the left: the landscape picture's
// top row is the memory's first column, read from the bottom up, as in
// Waveshare's driver. flip turns the picture upside down, for a panel
// mounted the other way round.
func Pack(img *image.Gray, flip bool) []byte {
	out := make([]byte, FrameSize)
	for i := range out {
		out[i] = 0xFF
	}
	b := img.Bounds()
	for y := 0; y < Height; y++ {
		for x := 0; x < Width; x++ {
			if !image.Pt(b.Min.X+x, b.Min.Y+y).In(b) || img.GrayAt(b.Min.X+x, b.Min.Y+y).Y >= 0x80 {
				continue
			}
			lx, ly := x, y
			if flip {
				lx, ly = Width-1-x, Height-1-y
			}
			col, row := ly, Width-1-lx
			out[row*rowBytes+col/8] &^= 0x80 >> (col % 8)
		}
	}
	return out
}
