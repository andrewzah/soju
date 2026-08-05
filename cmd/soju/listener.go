package main

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
)

// multiListener is a net.Listener which combines several underlying listeners.
//
// Provides a unified interface across kernels with traditional single-family
// sockets and kernels with sockets which allow listening on multiple addresses
// with a single socket.
type multiListener struct {
	listeners []net.Listener

	ch        chan acceptResult
	done      chan struct{}
	closeOnce sync.Once
	closeErr  error
	wg        sync.WaitGroup
}

type acceptResult struct {
	conn net.Conn
	err  error
}

func newMultiListener(listeners []net.Listener) net.Listener {
	ln := &multiListener{
		listeners: listeners,
		ch:        make(chan acceptResult),
		done:      make(chan struct{}),
	}
	ln.wg.Add(len(listeners))
	for _, sub := range listeners {
		go ln.accept(sub)
	}
	return ln
}

func (ln *multiListener) accept(sub net.Listener) {
	defer ln.wg.Done()
	for {
		conn, err := sub.Accept()
		if err != nil {
			ln.closeListeners()
			select {
			case ln.ch <- acceptResult{err: err}:
			case <-ln.done:
			}
			return
		}
		select {
		case ln.ch <- acceptResult{conn: conn}:
		case <-ln.done:
			conn.Close()
			return
		}
	}
}

func (ln *multiListener) Accept() (net.Conn, error) {
	select {
	case <-ln.done:
		return nil, net.ErrClosed
	case res := <-ln.ch:
		return res.conn, res.err
	}
}

// closeListeners closes done and every sub-listener exactly once.
func (ln *multiListener) closeListeners() {
	ln.closeOnce.Do(func() {
		close(ln.done)
		var errs []error
		for _, sub := range ln.listeners {
			if err := sub.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		ln.closeErr = errors.Join(errs...)
	})
}

func (ln *multiListener) Close() error {
	ln.closeListeners()
	ln.wg.Wait()
	return ln.closeErr
}

func (ln *multiListener) Addr() net.Addr {
	addrs := make([]net.Addr, len(ln.listeners))
	for i, sub := range ln.listeners {
		addrs[i] = sub.Addr()
	}
	return multiAddr(addrs)
}

// multiAddr combines the addresses of all underlying listeners.
// It is only meant for display and is not a valid target for Dial.
type multiAddr []net.Addr

func (a multiAddr) Network() string {
	networks := make([]string, len(a))
	for i, addr := range a {
		networks[i] = addr.Network()
	}
	return strings.Join(networks, "+")
}

func (a multiAddr) String() string {
	addrs := make([]string, len(a))
	for i, addr := range a {
		addrs[i] = addr.String()
	}
	return strings.Join(addrs, ", ")
}

// listenAll binds a listener for the provided network and address.
//
// Network "tcp" here is taken to mean "tcp4"+"tcp6", regardless of the
// current kernel's convention. A separate inner listener is set up for each
// matching address family and address.
func listenAll(ctx context.Context, lc *net.ListenConfig, network, address string) (net.Listener, error) {
	if network != "tcp" {
		return lc.Listen(ctx, network, address)
	}

	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}

	type target struct {
		network string
		host    string
	}
	var targets []target

	if host == "" {
		// Wildcard: bind both address families explicitly.
		targets = []target{
			{"tcp4", "0.0.0.0"},
			{"tcp6", "::"},
		}
	} else if ip := net.ParseIP(host); ip != nil {
		targets = []target{{tcpNetworkForIP(ip), host}}
	} else {
		// Hostname: resolve it and bind every returned address.
		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		seen := make(map[string]struct{}) // Set of seen addresses.
		for _, addr := range addrs {
			ip := addr.String()
			if _, ok := seen[ip]; ok {
				continue
			}
			seen[ip] = struct{}{}
			targets = append(targets, target{tcpNetworkForIP(addr.IP), ip})
		}
	}

	var listeners []net.Listener
	for _, t := range targets {
		ln, err := lc.Listen(ctx, t.network, net.JoinHostPort(t.host, port))
		if err != nil {
			for _, ln := range listeners {
				ln.Close()
			}
			return nil, err
		}
		listeners = append(listeners, ln)
	}

	if len(listeners) == 1 {
		return listeners[0], nil
	}
	return newMultiListener(listeners), nil
}

// tcpNetworkForIP returns "tcp4" or "tcp6" acording to the provided IP address.
func tcpNetworkForIP(ip net.IP) string {
	if ip.To4() != nil {
		return "tcp4"
	}
	return "tcp6"
}
