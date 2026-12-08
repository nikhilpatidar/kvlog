package server

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/nikhilpatidar/kvlog/internal/store"
)

func TestTCPProtocolAndBinaryV2(t *testing.T) {
	st, err := store.Open(t.TempDir(), store.Options{Fsync: store.FsyncAlways})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s, err := New("127.0.0.1:0", st)
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve()
	defer s.Shutdown(context.Background())
	c, err := net.Dial("tcp", s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := bufio.NewReader(c)
	send := func(line string) string { _, _ = fmt.Fprint(c, line, "\n"); v, _ := r.ReadString('\n'); return v }
	if got := send("PING"); got != "+PONG\n" {
		t.Fatal(got)
	}
	if got := send("KV2 SET nope"); !strings.HasPrefix(got, "-ERR") {
		t.Fatal(got)
	}
	// The framed payload follows the command header; use a fresh connection for deterministic framing.
	_ = c.Close()
	c, _ = net.Dial("tcp", s.Addr())
	r = bufio.NewReader(c)
	_, _ = fmt.Fprint(c, "KV2 SET 3 4\nkey\na \nb\n")
	if got, _ := r.ReadString('\n'); got != "+OK\n" {
		t.Fatal(got)
	}
	_, _ = fmt.Fprint(c, "KV2 GET 3\nkey\n")
	header, _ := r.ReadString('\n')
	if header != "+VALUE 4\n" {
		t.Fatal(header)
	}
	value := make([]byte, 4)
	_, _ = r.Read(value)
	if string(value) != "a \nb" {
		t.Fatalf("%q", value)
	}
	_, _ = r.ReadString('\n')
	if got := send("DEL key"); got != "+OK\n" {
		t.Fatal(got)
	}
	if got := send("KEYS"); !strings.HasPrefix(got, "+KEYS ") {
		t.Fatal(got)
	}
	if got := send("COMPACT"); got != "+OK\n" {
		t.Fatal(got)
	}
	if got := send("NOPE"); !strings.HasPrefix(got, "-ERR") {
		t.Fatal(got)
	}
	if got := send("SET only"); !strings.HasPrefix(got, "-ERR") {
		t.Fatal(got)
	}
	_, _ = fmt.Fprint(c, strings.Repeat("x", maxLine+10), "\n")
	if got, _ := r.ReadString('\n'); got != "-ERR line too long\n" {
		t.Fatal(got)
	}
}

func TestGracefulShutdownPersistence(t *testing.T) {
	d := t.TempDir()
	st, err := store.Open(d, store.Options{Fsync: store.FsyncAlways})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("127.0.0.1:0", st)
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve()
	c, err := net.DialTimeout("tcp", s.Addr(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fmt.Fprint(c, "SET durable value\n")
	response, _ := bufio.NewReader(c).ReadString('\n')
	if response != "+OK\n" {
		t.Fatal(response)
	}
	_ = c.Close()
	if err = s.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	st, err = store.Open(d, store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	v, ok := st.Get([]byte("durable"))
	if !ok || string(v) != "value" {
		t.Fatalf("%q %v", v, ok)
	}
}
