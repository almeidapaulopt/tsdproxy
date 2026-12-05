// SPDX-FileCopyrightText: 2026 Paulo Almeida <almeidapaulopt@gmail.com>
// SPDX-License-Identifier: MIT

package tailscale

import (
	"crypto/tls"
	"net"
	"net/netip"
	"testing"
	"time"

	"tailscale.com/ipn"
)

// funnelConnsListener hands out a fixed list of conns (then reports closed),
// so tests can shape the exact conn type a Funnel listener would accept.
type funnelConnsListener struct {
	conns []net.Conn
	idx   int
}

func (l *funnelConnsListener) Accept() (net.Conn, error) {
	if l.idx >= len(l.conns) {
		return nil, net.ErrClosed
	}
	c := l.conns[l.idx]
	l.idx++
	return c, nil
}

func (l *funnelConnsListener) Close() error   { return nil }
func (l *funnelConnsListener) Addr() net.Addr { return &net.TCPAddr{} }

// TestFunnelSrcListener_RemoteAddrIsFunnelConnSrc verifies that conns accepted
// from a Funnel listener report the real visitor address (ipn.FunnelConn.Src)
// as RemoteAddr, so X-Forwarded-For/X-Real-IP and rate limiting see the client
// instead of the Tailscale ingress relay address.
//
// Regression test for https://github.com/almeidapaulopt/tsdproxy/issues/571.
func TestFunnelSrcListener_RemoteAddrIsFunnelConnSrc(t *testing.T) {
	t.Parallel()

	src := netip.MustParseAddrPort("203.0.113.7:53211")
	inner, peer := net.Pipe()
	defer peer.Close()

	// Production shape: tsnet wraps the FunnelConn in a *tls.Conn
	// (ListenFunnel returns tls.NewListener over the funnel listener).
	fc := &ipn.FunnelConn{
		Conn:   inner,
		Src:    src,
		Target: "example.ts.net:443",
	}
	tlsConn := tls.Client(fc, &tls.Config{})

	ln := newFunnelSrcListener(&funnelConnsListener{conns: []net.Conn{tlsConn}})
	c, err := ln.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer c.Close()

	if got := c.RemoteAddr().String(); got != src.String() {
		t.Errorf("RemoteAddr = %q, want real client %q", got, src.String())
	}
	if got := c.RemoteAddr().Network(); got != "tcp" {
		t.Errorf("RemoteAddr network = %q, want tcp", got)
	}
	if got := c.LocalAddr().String(); got != inner.LocalAddr().String() {
		t.Errorf("LocalAddr not delegated: got %q, want %q", got, inner.LocalAddr().String())
	}
}

// TestFunnelSrcConn_DelegatesPayload verifies the wrapper conn stays a
// pass-through for payload data (deadline, read and write delegate).
func TestFunnelSrcConn_DelegatesPayload(t *testing.T) {
	t.Parallel()

	src := netip.MustParseAddrPort("203.0.113.7:53211")
	inner, peer := net.Pipe()
	defer peer.Close()

	// Plain FunnelConn (no TLS) so the payload check needs no handshake.
	fc := &ipn.FunnelConn{Conn: inner, Src: src, Target: "example.ts.net:443"}
	ln := newFunnelSrcListener(&funnelConnsListener{conns: []net.Conn{fc}})
	c, err := ln.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer c.Close()

	if got := c.RemoteAddr().String(); got != src.String() {
		t.Errorf("RemoteAddr = %q, want real client %q", got, src.String())
	}

	go func() {
		if _, err := peer.Write([]byte("ping")); err != nil {
			t.Errorf("peer write: %v", err)
		}
	}()
	buf := make([]byte, 4)
	if err := c.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	if _, err := c.Read(buf); err != nil {
		t.Fatalf("read through wrapper: %v", err)
	}
	if string(buf) != "ping" {
		t.Errorf("read %q, want %q", buf, "ping")
	}

	if err := c.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set write deadline: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := c.Write([]byte("pong")) // blocks until peer reads
		done <- err
	}()
	buf2 := make([]byte, 4)
	if err := peer.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("peer deadline: %v", err)
	}
	if _, err := peer.Read(buf2); err != nil {
		t.Fatalf("peer read: %v", err)
	}
	if string(buf2) != "pong" {
		t.Errorf("peer read %q, want %q", buf2, "pong")
	}
	if err := <-done; err != nil {
		t.Errorf("write through wrapper: %v", err)
	}
}

// TestFunnelSrcListener_PassesThroughPlainConns verifies tailnet conns (not
// FunnelConn-shaped, the listenOnBoth case) keep their original RemoteAddr.
func TestFunnelSrcListener_PassesThroughPlainConns(t *testing.T) {
	t.Parallel()

	inner, peer := net.Pipe()
	defer peer.Close()

	ln := newFunnelSrcListener(&funnelConnsListener{conns: []net.Conn{inner}})
	c, err := ln.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer c.Close()

	want := inner.RemoteAddr().String()
	if got := c.RemoteAddr().String(); got != want {
		t.Errorf("RemoteAddr = %q, want original %q", got, want)
	}
}

// TestFunnelSrcListener_ZeroSrcPassthrough verifies a FunnelConn without a
// usable Src (fail-safe) keeps its original RemoteAddr.
func TestFunnelSrcListener_ZeroSrcPassthrough(t *testing.T) {
	t.Parallel()

	inner, peer := net.Pipe()
	defer peer.Close()

	fc := &ipn.FunnelConn{Conn: inner}
	tlsConn := tls.Client(fc, &tls.Config{})

	ln := newFunnelSrcListener(&funnelConnsListener{conns: []net.Conn{tlsConn}})
	c, err := ln.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer c.Close()

	want := tlsConn.RemoteAddr().String()
	if got := c.RemoteAddr().String(); got != want {
		t.Errorf("RemoteAddr = %q, want original %q", got, want)
	}
}
