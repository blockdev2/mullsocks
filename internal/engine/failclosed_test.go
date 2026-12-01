package engine

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/blockdev2/mullsocks/internal/config"
)

// These tests run the real sing-box engine against a fake Mullvad SOCKS5
// server and a fake website, all on loopback. They prove the central
// promise: traffic only ever leaves through the program's exit, and when
// that exit (or the VPN interface) is gone it fails instead of going direct.

// website counts every request that reaches it, through any path.
type website struct {
	addr string
	hits atomic.Int32
}

func newWebsite(t *testing.T) *website {
	w := &website{}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	w.addr = l.Addr().String()
	srv := &http.Server{Handler: http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		w.hits.Add(1)
		io.WriteString(rw, "ok")
	})}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	return w
}

// socksServer is a minimal SOCKS5 server (no auth, CONNECT to IPv4) standing
// in for a Mullvad exit. It counts the connections it relays.
type socksServer struct {
	l     net.Listener
	conns atomic.Int32
}

func newSocks(t *testing.T) *socksServer { return newSocksOn(t, "127.0.0.1") }

func newSocksOn(t *testing.T, ip string) *socksServer {
	l, err := net.Listen("tcp", net.JoinHostPort(ip, "0"))
	if err != nil {
		t.Fatal(err)
	}
	s := &socksServer{l: l}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	t.Cleanup(func() { l.Close() })
	return s
}

func (s *socksServer) serve(c net.Conn) {
	defer c.Close()
	buf := make([]byte, 262)
	// greeting: VER NMETHODS METHODS...
	if _, err := io.ReadFull(c, buf[:2]); err != nil {
		return
	}
	if _, err := io.ReadFull(c, buf[:buf[1]]); err != nil {
		return
	}
	c.Write([]byte{5, 0})
	// request: VER CMD RSV ATYP(1=IPv4) ADDR(4) PORT(2)
	if _, err := io.ReadFull(c, buf[:4]); err != nil || buf[1] != 1 || buf[3] != 1 {
		return
	}
	if _, err := io.ReadFull(c, buf[:6]); err != nil {
		return
	}
	ip := netip.AddrFrom4([4]byte(buf[:4]))
	dst, err := net.Dial("tcp", netip.AddrPortFrom(ip, binary.BigEndian.Uint16(buf[4:6])).String())
	if err != nil {
		c.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	defer dst.Close()
	s.conns.Add(1)
	c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	go io.Copy(dst, c)
	io.Copy(c, dst)
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// startEngine runs the engine with one program whose exit is socksAddr, bound
// to iface ("" = no binding), and returns that program's local proxy port.
func startEngine(t *testing.T, socksAddr, iface string) int {
	t.Helper()
	ap := netip.MustParseAddrPort(socksAddr)
	port := freePort(t)
	c := config.Default()
	c.VPNInterface = iface
	c.Apps = []config.App{{Name: "app", Path: "app.exe", Exit: "de", Port: port, Method: config.MethodNone}}
	raw, err := Build(c, map[string]Exit{"app": {Host: "test", IP: ap.Addr(), Port: int(ap.Port())}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready, done := make(chan struct{}), make(chan error, 1)
	go func() { done <- Run(ctx, raw, func() { close(ready) }) }()
	select {
	case <-ready:
	case err := <-done:
		cancel()
		t.Fatalf("engine did not start: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("engine did not start in time")
	}
	t.Cleanup(func() { cancel(); <-done })
	return port
}

// get fetches the website through the program's local port, like the
// program itself would.
func get(port int, site string) error {
	proxy, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(port))
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
	resp, err := c.Get("http://" + site + "/")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func TestTrafficGoesThroughTheExit(t *testing.T) {
	site, socks := newWebsite(t), newSocks(t)
	port := startEngine(t, socks.l.Addr().String(), "")
	if err := get(port, site.addr); err != nil {
		t.Fatalf("request through a working exit failed: %v", err)
	}
	if socks.conns.Load() != 1 || site.hits.Load() != 1 {
		t.Fatalf("want 1 connection via the exit and 1 hit, got %d and %d", socks.conns.Load(), site.hits.Load())
	}
}

func TestExitDownFailsClosed(t *testing.T) {
	site, socks := newWebsite(t), newSocks(t)
	addr := socks.l.Addr().String()
	socks.l.Close() // the Mullvad exit is unreachable
	port := startEngine(t, addr, "")
	if err := get(port, site.addr); err == nil {
		t.Fatal("request succeeded with the exit down")
	}
	if n := site.hits.Load(); n != 0 {
		t.Fatalf("the website was reached %d time(s) without the exit: traffic went direct", n)
	}
}

// hostIPv4 is a non-loopback address of this machine. sing-box deliberately
// skips interface binding for loopback destinations, and real Mullvad exits
// (10.124.x.x) are never loopback, so the binding test needs a real one.
func hostIPv4(t *testing.T) string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
			return n.IP.String()
		}
	}
	t.Skip("no non-loopback IPv4 address on this machine")
	return ""
}

func TestVPNInterfaceGoneFailsClosed(t *testing.T) {
	site, socks := newWebsite(t), newSocksOn(t, hostIPv4(t))
	// The exit is reachable, but the interface the engine must leave through
	// (the Mullvad adapter) does not exist, as when the VPN drops.
	port := startEngine(t, socks.l.Addr().String(), "mullsocks-test-no-such-adapter")
	if err := get(port, site.addr); err == nil {
		t.Fatalf("request succeeded without the VPN interface (%d hit(s), %d exit connection(s))", site.hits.Load(), socks.conns.Load())
	}
	if site.hits.Load() != 0 || socks.conns.Load() != 0 {
		t.Fatalf("traffic left without the VPN interface: %d hit(s), %d exit connection(s)", site.hits.Load(), socks.conns.Load())
	}
}

func TestExitReachableOnlyWithItsInterface(t *testing.T) {
	// Control for the test above: the same non-loopback exit works when no
	// binding is required, so the failure there is the binding, not the setup.
	site, socks := newWebsite(t), newSocksOn(t, hostIPv4(t))
	port := startEngine(t, socks.l.Addr().String(), "")
	if err := get(port, site.addr); err != nil || socks.conns.Load() != 1 {
		t.Fatalf("exit on %s unreachable even without binding: %v", socks.l.Addr(), err)
	}
}
