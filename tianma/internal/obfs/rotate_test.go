package obfs

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func TestRotatingRoundTrip(t *testing.T) {
	server, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	wrappedClient, err := WrapClientKeys(client, [][]byte{[]byte("master")}, 3600*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	wrappedServer, err := WrapServerKeys(server, [][]byte{[]byte("master")})
	if err != nil {
		t.Fatal(err)
	}

	payload := []byte("rotation-ok")
	if _, err := wrappedClient.WriteTo(payload, server.LocalAddr()); err != nil {
		t.Fatal(err)
	}

	buffer := make([]byte, 1024)
	_ = server.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := wrappedServer.ReadFrom(buffer)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buffer[:n], payload) {
		t.Fatalf("got %q", buffer[:n])
	}
}

func TestSalamanderTamperRejected(t *testing.T) {
	ob, err := newSalamanderObfuscator([]byte("master"))
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("authenticated")
	wire := make([]byte, 128)
	n := ob.Obfuscate(payload, wire)
	if n == 0 {
		t.Fatal("obfuscate failed")
	}
	wire[n-1] ^= 0x01
	out := make([]byte, 128)
	if got := ob.Deobfuscate(wire[:n], out); got != 0 {
		t.Fatalf("tampered packet accepted: %d", got)
	}
}
