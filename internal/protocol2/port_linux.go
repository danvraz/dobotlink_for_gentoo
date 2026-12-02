package protocol2

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

var (
	ErrBusy           = errors.New("serial port is busy")
	ErrTimeout        = errors.New("serial operation timed out")
	ErrDesynchronized = errors.New("serial transaction outcome is unknown; reconnect the device")
	ErrClosed         = errors.New("serial port is closed")
	ErrDisconnected   = errors.New("serial device disconnected")
)

const (
	callTimeout  = 400 * time.Millisecond
	pollInterval = 20 * time.Millisecond
	controlMask  = 0xf3 // Ignore reserved control bits 2 and 3.
)

// Port owns an exclusive Linux TTY. A transaction starts with an empty receive
// buffer and at most one request can have an outstanding reply.
type Port struct {
	fd   int
	gate chan struct{}
	done chan struct{}

	// Protected by gate.
	desynchronized bool

	closeOnce sync.Once
	closeErr  error
}

// Open configures an already selected TTY for raw 115200 8N1 without flow
// control. Linux may assert modem signals on open, depending on the driver.
func Open(path string) (*Port, error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.EBUSY) {
		return nil, fmt.Errorf("open %s: %w", path, ErrBusy)
	}
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}

	if err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		unix.Close(fd)
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, fmt.Errorf("lock %s: %w", path, ErrBusy)
		}
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	if err = unix.IoctlSetInt(fd, unix.TIOCEXCL, 0); err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("claim %s: %w", path, err)
	}
	if err = configure(fd); err != nil {
		unix.IoctlSetInt(fd, unix.TIOCNXCL, 0)
		unix.Close(fd)
		return nil, fmt.Errorf("configure %s: %w", path, err)
	}
	return &Port{fd: fd, gate: make(chan struct{}, 1), done: make(chan struct{})}, nil
}

func configure(fd int) error {
	mode, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return err
	}
	mode.Iflag, mode.Oflag, mode.Lflag = 0, 0, 0
	mode.Cflag = unix.B115200 | unix.CS8 | unix.CREAD | unix.CLOCAL
	mode.Ispeed, mode.Ospeed = unix.B115200, unix.B115200
	mode.Cc[unix.VMIN], mode.Cc[unix.VTIME] = 1, 0
	return unix.IoctlSetTermios(fd, unix.TCSETS, mode)
}

// Close interrupts a pending call, releases the TTY, and may be called again.
func (p *Port) Close() error {
	p.closeOnce.Do(func() {
		close(p.done)
		p.gate <- struct{}{}
		// The exclusive flag may live beyond this descriptor, e.g. on a PTY
		// whose master remains open. Leave the TTY ready for an explicit reopen.
		unix.IoctlSetInt(p.fd, unix.TIOCNXCL, 0)
		p.closeErr = unix.Close(p.fd)
		<-p.gate
	})
	return p.closeErr
}

// Call sends exactly one request and awaits a matching reply. A call that
// fails after writing any bytes invalidates this open session because the
// protocol has no sequence number to identify a subsequent late reply.
func (p *Port) Call(ctx context.Context, request Packet) (Packet, error) {
	frame, err := Encode(request)
	if err != nil {
		return Packet{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	select {
	case p.gate <- struct{}{}:
		defer func() { <-p.gate }()
	case <-p.done:
		return Packet{}, ErrClosed
	case <-ctx.Done():
		return Packet{}, contextError(ctx)
	}
	if err = p.check(ctx); err != nil {
		return Packet{}, err
	}
	if p.desynchronized {
		return Packet{}, ErrDesynchronized
	}

	if err = unix.IoctlSetInt(p.fd, unix.TCFLSH, unix.TCIFLUSH); err != nil {
		return Packet{}, serialError("flush serial input", err)
	}
	written, err := p.writeFrame(ctx, frame)
	if err != nil {
		p.desynchronized = written > 0
		return Packet{}, err
	}
	reply, err := p.readReply(ctx, request)
	if err != nil {
		p.desynchronized = true
	}
	return reply, err
}

func (p *Port) writeFrame(ctx context.Context, frame []byte) (int, error) {
	written := 0
	for written < len(frame) {
		if err := p.wait(ctx, unix.POLLOUT); err != nil {
			return written, err
		}
		n, err := unix.Write(p.fd, frame[written:])
		if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return written, serialError("write serial frame", err)
		}
		if n == 0 {
			return written, io.ErrShortWrite
		}
		written += n
	}
	return written, nil
}

func (p *Port) readReply(ctx context.Context, request Packet) (Packet, error) {
	var chunk [maxFrame]byte
	decoder := decoder{data: make([]byte, 0, 2*maxFrame)}
	for {
		if err := p.wait(ctx, unix.POLLIN); err != nil {
			return Packet{}, err
		}
		n, err := unix.Read(p.fd, chunk[:])
		if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return Packet{}, serialError("read serial frame", err)
		}
		if n == 0 {
			return Packet{}, ErrDisconnected
		}

		decoder.data = append(decoder.data, chunk[:n]...)
		for {
			packet, ok := decoder.next()
			if !ok {
				break
			}
			if packet.ID == request.ID && packet.Control&controlMask == request.Control&controlMask {
				return packet, nil
			}
		}
	}
}

func (p *Port) wait(ctx context.Context, events int16) error {
	deadline, _ := ctx.Deadline()
	fds := []unix.PollFd{{Fd: int32(p.fd), Events: events}}
	for {
		if err := p.check(ctx); err != nil {
			return err
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return errors.Join(ErrTimeout, context.DeadlineExceeded)
		}
		wait := min(remaining, pollInterval)
		millis := int((wait + time.Millisecond - 1) / time.Millisecond)
		_, err := unix.Poll(fds, millis)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return fmt.Errorf("poll serial device: %w", err)
		}
		if fds[0].Revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 {
			return ErrDisconnected
		}
		if fds[0].Revents&events != 0 {
			return p.check(ctx)
		}
	}
}

func (p *Port) check(ctx context.Context) error {
	select {
	case <-p.done:
		return ErrClosed
	default:
		return contextError(ctx)
	}
}

func contextError(ctx context.Context) error {
	err := ctx.Err()
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.Join(ErrTimeout, err)
	}
	return err
}

func serialError(operation string, err error) error {
	if errors.Is(err, unix.EIO) || errors.Is(err, unix.ENODEV) || errors.Is(err, unix.ENXIO) {
		return fmt.Errorf("%s: %w: %w", operation, ErrDisconnected, err)
	}
	return fmt.Errorf("%s: %w", operation, err)
}
