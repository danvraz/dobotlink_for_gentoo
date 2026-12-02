package protocol2

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func openTestPTY(t *testing.T) (int, string, func()) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	closeMaster := sync.OnceFunc(func() { unix.Close(fd) })
	t.Cleanup(closeMaster)
	if err = unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	number, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	return fd, fmt.Sprintf("/dev/pts/%d", number), closeMaster
}

func readPTYRequest(t *testing.T, fd int, expected []byte) {
	t.Helper()
	read := make([]byte, len(expected))
	for count := 0; count < len(read); {
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		if ready, err := unix.Poll(fds, 2000); ready != 1 || err != nil {
			t.Fatalf("wait for request: ready=%d, err=%v", ready, err)
		}
		n, err := unix.Read(fd, read[count:])
		if err != nil || n == 0 {
			t.Fatalf("read request: n=%d, err=%v", n, err)
		}
		count += n
	}
	if !bytes.Equal(read, expected) {
		t.Fatalf("request % x, want % x", read, expected)
	}
}

func writePTYReply(t *testing.T, fd int, data []byte) {
	t.Helper()
	n, err := unix.Write(fd, data)
	if err != nil || n != len(data) {
		t.Fatalf("write reply: n=%d, err=%v", n, err)
	}
}

func TestPortRoundTripAndExclusivity(t *testing.T) {
	master, path, _ := openTestPTY(t)
	port, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { port.Close() })

	duplicate, err := Open(path)
	if !errors.Is(err, ErrBusy) {
		if duplicate != nil {
			duplicate.Close()
		}
		t.Fatalf("second open = %v, want ErrBusy", err)
	}

	type reply struct {
		packet Packet
		err    error
	}
	done := make(chan reply, 1)
	go func() {
		packet, err := port.Call(context.Background(), Packet{ID: 2})
		done <- reply{packet: packet, err: err}
	}()
	readPTYRequest(t, master, []byte{0xaa, 0xaa, 0x02, 0x02, 0x00, 0xfe})

	writePTYReply(t, master, []byte{
		0xaa, 0xaa, 0x02, 0x02, 0x10, 0xee, // Same ID, wrong target.
		0xaa, 0xaa, 0x02, 0x0a, 0x00, 0xf6, // Wrong ID.
		0xaa,
	})
	writePTYReply(t, master, []byte{0xaa, 0x05, 0x02, 0x00, 0x01, 0x02, 0x03, 0xf8})

	result := <-done
	if result.err != nil || !bytes.Equal(result.packet.Params, []byte{1, 2, 3}) {
		t.Fatalf("reply = %#v", result)
	}
	if err := port.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen PTY: %v", err)
	}
	t.Cleanup(func() { reopened.Close() })
}

func TestPortTimeoutRejectsLateReply(t *testing.T) {
	master, path, _ := openTestPTY(t)
	port, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { port.Close() })

	request := Packet{ID: 2}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := port.Call(ctx, request)
		done <- err
	}()
	readPTYRequest(t, master, []byte{0xaa, 0xaa, 0x02, 0x02, 0x00, 0xfe})
	if err := <-done; !errors.Is(err, ErrTimeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("first call = %v, want a timeout", err)
	}

	writePTYReply(t, master, []byte{0xaa, 0xaa, 0x05, 0x02, 0x00, 0x01, 0x02, 0x03, 0xf8})
	if _, err := port.Call(context.Background(), request); !errors.Is(err, ErrDesynchronized) {
		t.Fatalf("second call = %v, want ErrDesynchronized", err)
	}

	fds := []unix.PollFd{{Fd: int32(master), Events: unix.POLLIN}}
	if ready, err := unix.Poll(fds, 0); ready != 0 || err != nil {
		t.Fatalf("unexpected retransmission: ready=%d, err=%v", ready, err)
	}
}

func TestCloseInterruptsRead(t *testing.T) {
	master, path, _ := openTestPTY(t)
	port, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { port.Close() })
	done := make(chan error, 1)
	go func() {
		_, err := port.Call(context.Background(), Packet{ID: 2})
		done <- err
	}()
	readPTYRequest(t, master, []byte{0xaa, 0xaa, 0x02, 0x02, 0x00, 0xfe})

	if err := port.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ErrClosed) {
		t.Fatalf("interrupted call = %v, want ErrClosed", err)
	}
}

func TestDeviceDisconnectInterruptsRead(t *testing.T) {
	master, path, closeMaster := openTestPTY(t)
	port, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { port.Close() })
	done := make(chan error, 1)
	go func() {
		_, err := port.Call(context.Background(), Packet{ID: 2})
		done <- err
	}()
	readPTYRequest(t, master, []byte{0xaa, 0xaa, 0x02, 0x02, 0x00, 0xfe})
	closeMaster()
	if err := <-done; !errors.Is(err, ErrDisconnected) {
		t.Fatalf("disconnected call = %v, want ErrDisconnected", err)
	}
}
