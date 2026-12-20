package epd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The wiring, Waveshare's for their e-paper modules on a Raspberry Pi:
// the panel on SPI0 with the kernel driving CE0 (GPIO 8) as its chip
// select, RST on GPIO 17, D/C on GPIO 25 and BUSY on GPIO 24.
const (
	SPIDevice = "/dev/spidev0.0"
	spiSpeed  = 4_000_000 // Hz; a picture is 16,800 bytes, about 35 ms
	lineRST   = 17
	lineDC    = 25
	lineBUSY  = 24
	// rp1Label is the Raspberry Pi 5's GPIO controller (RP1), whose
	// first 28 lines are the header's GPIO 0 to 27. Which gpiochip it is
	// depends on the kernel, so it is found by its label.
	rp1Label = "pinctrl-rp1"
	consumer = "porterd-display"
)

// ErrAbsent says that the Pi has no way to talk to a panel at all: SPI is
// switched off, or this is not a Raspberry Pi 5.
var ErrAbsent = errors.New("no SPI device or GPIO controller for a display")

// Hardware is the bus and the lines of a panel wired to this machine.
type Hardware struct {
	spi  *spidev
	pins *gpioPins
}

// Open takes the SPI device and the three GPIO lines. It returns
// ErrAbsent when either is not there.
func Open() (*Hardware, error) {
	spi, err := openSPI(SPIDevice, spiSpeed)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrAbsent
		}
		return nil, err
	}
	chip, err := findChip(rp1Label)
	if err != nil {
		spi.Close()
		return nil, err
	}
	pins, err := openPins(chip)
	if err != nil {
		spi.Close()
		return nil, err
	}
	return &Hardware{spi: spi, pins: pins}, nil
}

// Panel is the panel on this hardware, on the real clock.
func (h *Hardware) Panel() *Panel { return New(h.spi, h.pins) }

// Close lets go of the bus and the lines.
func (h *Hardware) Close() {
	h.spi.Close()
	h.pins.Close()
}

func ioctl(fd int, req uintptr, arg unsafe.Pointer) error {
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), req, uintptr(arg)); errno != 0 {
		return errno
	}
	return nil
}

// Linux's ioctl numbers: direction in the top two bits, then the size of
// the argument, the driver's letter and the number.
func ioc(dir, typ, nr, size uintptr) uintptr { return dir<<30 | size<<16 | typ<<8 | nr }

const (
	iocWrite = 1
	iocRead  = 2
)

// --- spidev ------------------------------------------------------------------

// spiTransfer is struct spi_ioc_transfer.
type spiTransfer struct {
	txBuf       uint64
	rxBuf       uint64
	len         uint32
	speedHz     uint32
	delayUsecs  uint16
	bitsPerWord uint8
	csChange    uint8
	txNbits     uint8
	rxNbits     uint8
	wordDelay   uint8
	_           uint8
}

var (
	spiWrMode        = ioc(iocWrite, 'k', 1, 1)
	spiWrBitsPerWord = ioc(iocWrite, 'k', 3, 1)
	spiWrMaxSpeed    = ioc(iocWrite, 'k', 4, 4)
	spiMessage1      = ioc(iocWrite, 'k', 0, unsafe.Sizeof(spiTransfer{}))
)

type spidev struct {
	f     *os.File
	speed uint32
	max   int
}

func openSPI(path string, speed uint32) (*spidev, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	s := &spidev{f: f, speed: speed, max: spidevBufsiz()}
	mode, bits := uint8(0), uint8(8)
	for _, set := range []struct {
		req uintptr
		arg unsafe.Pointer
	}{{spiWrMode, unsafe.Pointer(&mode)}, {spiWrBitsPerWord, unsafe.Pointer(&bits)}, {spiWrMaxSpeed, unsafe.Pointer(&speed)}} {
		if err := ioctl(int(f.Fd()), set.req, set.arg); err != nil {
			f.Close()
			return nil, fmt.Errorf("setting up %s: %w", path, err)
		}
	}
	return s, nil
}

// spidevBufsiz is the most spidev carries in one transfer: its module
// parameter, 4096 unless set otherwise.
func spidevBufsiz() int {
	b, err := os.ReadFile("/sys/module/spidev/parameters/bufsiz")
	if err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n > 0 {
			return n
		}
	}
	return 4096
}

func (s *spidev) MaxTransfer() int { return s.max }

func (s *spidev) Write(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	if len(p) > s.max {
		return fmt.Errorf("an SPI transfer of %d bytes is more than %d", len(p), s.max)
	}
	t := spiTransfer{txBuf: uint64(uintptr(unsafe.Pointer(&p[0]))), len: uint32(len(p)), speedHz: s.speed, bitsPerWord: 8}
	err := ioctl(int(s.f.Fd()), spiMessage1, unsafe.Pointer(&t))
	runtime.KeepAlive(p)
	return err
}

func (s *spidev) Close() { s.f.Close() }

// --- GPIO character device, uAPI v2 ------------------------------------------

// gpiochipInfo is struct gpiochip_info.
type gpiochipInfo struct {
	name  [32]byte
	label [32]byte
	lines uint32
}

// gpioLineAttribute and the rest are struct gpio_v2_line_attribute,
// gpio_v2_line_config_attribute, gpio_v2_line_config,
// gpio_v2_line_request and gpio_v2_line_values.
type gpioLineAttribute struct {
	id      uint32
	_       uint32
	payload uint64 // flags, output values or a debounce period
}

type gpioLineConfigAttribute struct {
	attr gpioLineAttribute
	mask uint64
}

type gpioLineConfig struct {
	flags    uint64
	numAttrs uint32
	_        [5]uint32
	attrs    [10]gpioLineConfigAttribute
}

type gpioLineRequest struct {
	offsets         [64]uint32
	consumer        [32]byte
	config          gpioLineConfig
	numLines        uint32
	eventBufferSize uint32
	_               [5]uint32
	fd              int32
}

type gpioLineValues struct {
	bits uint64
	mask uint64
}

const (
	gpioFlagInput        = 1 << 2
	gpioFlagOutput       = 1 << 3
	gpioFlagBiasPullDown = 1 << 9
	gpioAttrOutputValues = 2
)

var (
	gpioGetChipInfo = ioc(iocRead, 0xB4, 0x01, unsafe.Sizeof(gpiochipInfo{}))
	gpioGetLine     = ioc(iocRead|iocWrite, 0xB4, 0x07, unsafe.Sizeof(gpioLineRequest{}))
	gpioGetValues   = ioc(iocRead|iocWrite, 0xB4, 0x0E, unsafe.Sizeof(gpioLineValues{}))
	gpioSetValues   = ioc(iocRead|iocWrite, 0xB4, 0x0F, unsafe.Sizeof(gpioLineValues{}))
)

// findChip returns the gpiochip device whose label is the one given.
func findChip(label string) (string, error) {
	paths, _ := filepath.Glob("/dev/gpiochip*")
	for _, path := range paths {
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			continue
		}
		var info gpiochipInfo
		err = ioctl(int(f.Fd()), gpioGetChipInfo, unsafe.Pointer(&info))
		f.Close()
		if err == nil && cString(info.label[:]) == label {
			return path, nil
		}
	}
	return "", ErrAbsent
}

func cString(b []byte) string {
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// lines is a set of lines requested together; bit i of a value is the
// i-th line of the request.
type lines struct{ fd int }

func request(chip string, offsets []uint32, flags uint64, initial uint64) (*lines, error) {
	f, err := os.OpenFile(chip, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var req gpioLineRequest
	copy(req.offsets[:], offsets)
	copy(req.consumer[:], consumer)
	req.numLines = uint32(len(offsets))
	req.config.flags = flags
	if flags&gpioFlagOutput != 0 {
		all := uint64(1)<<len(offsets) - 1
		req.config.attrs[0] = gpioLineConfigAttribute{attr: gpioLineAttribute{id: gpioAttrOutputValues, payload: initial}, mask: all}
		req.config.numAttrs = 1
	}
	if err := ioctl(int(f.Fd()), gpioGetLine, unsafe.Pointer(&req)); err != nil {
		return nil, fmt.Errorf("GPIO lines %v of %s: %w", offsets, chip, err)
	}
	return &lines{fd: int(req.fd)}, nil
}

func (l *lines) set(bit int, high bool) error {
	v := gpioLineValues{mask: 1 << bit}
	if high {
		v.bits = 1 << bit
	}
	return ioctl(l.fd, gpioSetValues, unsafe.Pointer(&v))
}

func (l *lines) get(bit int) (bool, error) {
	v := gpioLineValues{mask: 1 << bit}
	if err := ioctl(l.fd, gpioGetValues, unsafe.Pointer(&v)); err != nil {
		return false, err
	}
	return v.bits&(1<<bit) != 0, nil
}

func (l *lines) close() { unix.Close(l.fd) }

// gpioPins are RST and D/C as outputs (RST high: running; D/C low) and
// BUSY as an input pulled down, so that it reads low with nothing
// connected.
type gpioPins struct {
	out, in *lines
}

func openPins(chip string) (*gpioPins, error) {
	out, err := request(chip, []uint32{lineRST, lineDC}, gpioFlagOutput, 1)
	if err != nil {
		return nil, err
	}
	in, err := request(chip, []uint32{lineBUSY}, gpioFlagInput|gpioFlagBiasPullDown, 0)
	if err != nil {
		out.close()
		return nil, err
	}
	return &gpioPins{out: out, in: in}, nil
}

func (g *gpioPins) Reset(high bool) error { return g.out.set(0, high) }
func (g *gpioPins) DC(high bool) error    { return g.out.set(1, high) }
func (g *gpioPins) Busy() (bool, error)   { return g.in.get(0) }

func (g *gpioPins) Close() {
	g.out.close()
	g.in.close()
}
