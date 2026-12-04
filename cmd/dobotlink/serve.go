package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dobotlink-linux/internal/bridge"

	"golang.org/x/sys/unix"
)

type portList []string

func (p *portList) String() string { return strings.Join(*p, ":") }

func (p *portList) Set(path string) error {
	if !filepath.IsAbs(path) || !strings.HasPrefix(filepath.Clean(path), "/dev/") {
		return errors.New("serial device must be an absolute path under /dev")
	}
	*p = append(*p, filepath.Clean(path))
	return nil
}

func serve(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	socket := flags.String("socket", defaultSocket(), "private Unix control socket")
	robotPort := flags.Int("rpc-port", 9090, "loopback robot WebSocket port")
	setupPort := flags.Int("setup-port", 8088, "loopback setup WebSocket port")
	version := flags.String("lab-version", bridge.LabVersion, "advertised DobotLab setup compatibility version")
	initWrites := flags.Bool("initialization-writes", os.Getenv("DOBOTLINK_INITIALIZATION_WRITES") == "1", "allow queue initialization on explicitly listed devices")
	var paths portList
	for path := range strings.SplitSeq(os.Getenv("DOBOTLINK_PORTS"), ":") {
		if path != "" {
			if err := paths.Set(path); err != nil {
				return fmt.Errorf("DOBOTLINK_PORTS: %w", err)
			}
		}
	}
	flags.Var(&paths, "port", "approved device path, repeat for multiple devices")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *robotPort <= 0 || *robotPort > 65535 || *setupPort <= 0 || *setupPort > 65535 || *robotPort == *setupPort {
		return errors.New("expected two distinct loopback ports in the range 1–65535")
	}
	if *initWrites && len(paths) == 0 {
		return errors.New("initialization writes require explicitly approved serial devices")
	}
	if *version == "" || len(*version) > 128 {
		return errors.New("invalid Lab compatibility version")
	}

	control, lock, err := listenControl(*socket)
	if err != nil {
		return err
	}
	defer lock.Close()
	defer control.Close()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	service := bridge.New(ctx, bridge.Config{
		Ports: paths, Version: *version, InitializationWrites: *initWrites,
	})
	service.SetStop(cancel)
	var listeners []net.Listener
	var servers []*http.Server
	for _, endpoint := range []struct {
		port      int
		setupOnly bool
	}{{*robotPort, false}, {*setupPort, true}} {
		port := strconv.Itoa(endpoint.port)
		for _, host := range []struct{ network, address string }{{"tcp4", "127.0.0.1"}, {"tcp6", "::1"}} {
			address := net.JoinHostPort(host.address, port)
			listener, err := net.Listen(host.network, address)
			if host.network == "tcp6" && (errors.Is(err, unix.EADDRNOTAVAIL) || errors.Is(err, unix.EAFNOSUPPORT)) {
				continue
			}
			if err != nil {
				return fmt.Errorf("listen on %s: %w", address, err)
			}
			defer listener.Close()
			listeners = append(listeners, listener)
			servers = append(servers, httpServer(service.WebSocket(port, endpoint.setupOnly)))
		}
	}
	listeners = append(listeners, control)
	servers = append(servers, httpServer(service.Control()))
	errChannel := make(chan error, len(servers))
	for i, server := range servers {
		go func() { errChannel <- server.Serve(listeners[i]) }()
	}
	slog.Info("DobotLink Linux listening", "robot", *robotPort, "setup", *setupPort, "initialization_writes", *initWrites)
	select {
	case <-ctx.Done():
		err = nil
	case err = <-errChannel:
	}
	cancel()
	for _, server := range servers {
		server.Close()
	}
	return err
}

func httpServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler: handler, MaxHeaderBytes: 16 * 1024,
		ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 5 * time.Second, IdleTimeout: 10 * time.Second,
	}
}

func listenControl(path string) (*net.UnixListener, *os.File, error) {
	if !filepath.IsAbs(path) {
		return nil, nil, errors.New("control socket path must be absolute")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, nil, err
	}
	var info unix.Stat_t
	if err := unix.Lstat(dir, &info); err != nil {
		return nil, nil, err
	}
	if info.Uid != uint32(os.Getuid()) || info.Mode&unix.S_IFMT != unix.S_IFDIR || info.Mode&0077 != 0 {
		return nil, nil, fmt.Errorf("control socket directory %s must be a private directory owned by this user", dir)
	}
	lock, err := os.OpenFile(filepath.Join(dir, "bridge.lock"), os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, nil, err
	}
	if err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		lock.Close()
		return nil, nil, fmt.Errorf("acquire bridge lock: %w", err)
	}
	listener, err := createControlSocket(path)
	if err != nil {
		lock.Close()
	}
	return listener, lock, err
}

func createControlSocket(path string) (*net.UnixListener, error) {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("control socket path %s is already in use", path)
		}
		probe, err := net.DialTimeout("unix", path, 200*time.Millisecond)
		if err == nil {
			probe.Close()
			return nil, fmt.Errorf("control socket %s already has a listener", path)
		}
		if !errors.Is(err, unix.ECONNREFUSED) && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("check existing control socket: %w", err)
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0600); err != nil {
		listener.Close()
		return nil, err
	}
	return listener, nil
}
