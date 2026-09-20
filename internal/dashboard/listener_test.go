package dashboard

import (
	"net"
	"testing"
)

func TestListenerIsLoopbackOnly(t *testing.T) {
	p, _, _ := fixture(t)
	s, err := New(p, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.listener.Close()

	addr, ok := s.listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener address is %T, want *net.TCPAddr", s.listener.Addr())
	}
	if !addr.IP.IsLoopback() {
		t.Fatalf("listener address = %s, want a loopback address", addr.IP)
	}
	if addr.IP.String() != "127.0.0.1" {
		t.Errorf("listener address = %s, want 127.0.0.1 specifically", addr.IP)
	}
}
