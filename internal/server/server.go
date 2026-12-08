package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nikhilpatidar/kvlog/internal/store"
)

const maxLine = 1 << 20

type Server struct {
	ln      net.Listener
	st      *store.Store
	mu      sync.Mutex
	conns   map[net.Conn]struct{}
	wg      sync.WaitGroup
	closing bool
}

func New(addr string, st *store.Store) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &Server{ln: ln, st: st, conns: make(map[net.Conn]struct{})}, nil
}
func (s *Server) Addr() string { return s.ln.Addr().String() }
func (s *Server) Serve() error {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			s.mu.Lock()
			closing := s.closing
			s.mu.Unlock()
			if closing {
				return nil
			}
			return err
		}
		s.mu.Lock()
		s.conns[c] = struct{}{}
		s.mu.Unlock()
		s.wg.Add(1)
		go s.handle(c)
	}
}
func (s *Server) handle(c net.Conn) {
	defer s.wg.Done()
	defer func() { s.mu.Lock(); delete(s.conns, c); s.mu.Unlock(); _ = c.Close() }()
	r := bufio.NewReaderSize(c, 64*1024)
	for {
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Minute))
		line, err := readLine(r)
		if err != nil {
			if errors.Is(err, errLineTooLong) {
				_, _ = io.WriteString(c, "-ERR line too long\n")
			}
			return
		}
		if err := s.command(c, r, line); err != nil {
			if errors.Is(err, errQuit) {
				return
			}
			_, _ = fmt.Fprintf(c, "-ERR %v\n", err)
		}
	}
}

var errLineTooLong = errors.New("line too long")
var errQuit = errors.New("quit")

func readLine(r *bufio.Reader) ([]byte, error) {
	b, err := r.ReadBytes('\n')
	if len(b) > maxLine {
		return nil, errLineTooLong
	}
	if err != nil {
		return nil, err
	}
	return bytesTrimCRLF(b), nil
}
func bytesTrimCRLF(b []byte) []byte {
	if len(b) > 0 && b[len(b)-1] == '\n' {
		b = b[:len(b)-1]
	}
	if len(b) > 0 && b[len(b)-1] == '\r' {
		b = b[:len(b)-1]
	}
	return b
}
func readN(r *bufio.Reader, n int) ([]byte, error) {
	if n < 0 || n > 64*1024*1024 {
		return nil, errors.New("invalid payload length")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	sep, err := r.ReadByte()
	if err != nil {
		return nil, err
	}
	if sep != '\n' {
		return nil, errors.New("payload missing delimiter")
	}
	return b, nil
}
func parseLen(v string) (int, error) {
	n, e := strconv.Atoi(v)
	if e != nil || n < 0 {
		return 0, errors.New("invalid payload length")
	}
	return n, nil
}

func (s *Server) command(c net.Conn, r *bufio.Reader, raw []byte) error {
	line := string(raw)
	fields := strings.Fields(line)
	if len(fields) == 0 {
		_, _ = io.WriteString(c, "-ERR empty command\n")
		return nil
	}
	if fields[0] == "KV2" {
		return s.commandV2(c, r, fields)
	}
	switch strings.ToUpper(fields[0]) {
	case "PING":
		_, _ = io.WriteString(c, "+PONG\n")
	case "QUIT":
		_, _ = io.WriteString(c, "+BYE\n")
		return errQuit
	case "SET":
		if len(fields) < 3 {
			return errors.New("usage: SET key value [EX seconds]")
		}
		ttl := time.Duration(0)
		end := len(fields)
		if len(fields) >= 5 && strings.EqualFold(fields[len(fields)-2], "EX") {
			n, e := strconv.Atoi(fields[len(fields)-1])
			if e != nil || n <= 0 {
				return errors.New("EX must be positive")
			}
			ttl = time.Duration(n) * time.Second
			end -= 2
		}
		if err := s.st.PutWithTTL([]byte(fields[1]), []byte(strings.Join(fields[2:end], " ")), ttl); err != nil {
			return err
		}
		_, _ = io.WriteString(c, "+OK\n")
	case "GET":
		if len(fields) != 2 {
			return errors.New("usage: GET key")
		}
		return s.writeGet(c, []byte(fields[1]))
	case "DEL":
		if len(fields) != 2 {
			return errors.New("usage: DEL key")
		}
		if err := s.st.Delete([]byte(fields[1])); err != nil {
			return err
		}
		_, _ = io.WriteString(c, "+OK\n")
	case "KEYS":
		if len(fields) > 2 {
			return errors.New("usage: KEYS prefix")
		}
		p := []byte{}
		if len(fields) == 2 {
			p = []byte(fields[1])
		}
		return s.writeKeys(c, p)
	case "COMPACT":
		if err := s.st.Compact(); err != nil {
			return err
		}
		_, _ = io.WriteString(c, "+OK\n")
	default:
		return errors.New("unknown command")
	}
	return nil
}
func (s *Server) commandV2(c net.Conn, r *bufio.Reader, f []string) error {
	if len(f) < 2 {
		return errors.New("missing command")
	}
	cmd := strings.ToUpper(f[1])
	switch cmd {
	case "PING":
		_, _ = io.WriteString(c, "+PONG\n")
	case "QUIT":
		_, _ = io.WriteString(c, "+BYE\n")
		return errQuit
	case "SET":
		if len(f) < 4 || len(f) > 6 {
			return errors.New("usage: KV2 SET keylen vallen [EX seconds]")
		}
		kl, e := parseLen(f[2])
		if e != nil {
			return e
		}
		vl, e := parseLen(f[3])
		if e != nil {
			return e
		}
		ttl := time.Duration(0)
		if len(f) == 6 {
			if !strings.EqualFold(f[4], "EX") {
				return errors.New("invalid SET options")
			}
			n, e := strconv.Atoi(f[5])
			if e != nil || n <= 0 {
				return errors.New("EX must be positive")
			}
			ttl = time.Duration(n) * time.Second
		}
		k, e := readN(r, kl)
		if e != nil {
			return e
		}
		v, e := readN(r, vl)
		if e != nil {
			return e
		}
		if e = s.st.PutWithTTL(k, v, ttl); e != nil {
			return e
		}
		_, _ = io.WriteString(c, "+OK\n")
	case "GET", "DEL":
		if len(f) != 3 {
			return errors.New("usage: KV2 GET|DEL keylen")
		}
		n, e := parseLen(f[2])
		if e != nil {
			return e
		}
		k, e := readN(r, n)
		if e != nil {
			return e
		}
		if cmd == "GET" {
			return s.writeGet(c, k)
		}
		if e = s.st.Delete(k); e != nil {
			return e
		}
		_, _ = io.WriteString(c, "+OK\n")
	case "KEYS":
		if len(f) != 3 {
			return errors.New("usage: KV2 KEYS prefixlen")
		}
		n, e := parseLen(f[2])
		if e != nil {
			return e
		}
		p, e := readN(r, n)
		if e != nil {
			return e
		}
		return s.writeKeys(c, p)
	case "COMPACT":
		if e := s.st.Compact(); e != nil {
			return e
		}
		_, _ = io.WriteString(c, "+OK\n")
	default:
		return errors.New("unknown command")
	}
	return nil
}
func (s *Server) writeGet(c net.Conn, k []byte) error {
	v, ok := s.st.Get(k)
	if !ok {
		_, _ = io.WriteString(c, "-NOTFOUND\n")
		return nil
	}
	fmt.Fprintf(c, "+VALUE %d\n", len(v))
	_, _ = c.Write(v)
	_, _ = io.WriteString(c, "\n")
	return nil
}
func (s *Server) writeKeys(c net.Conn, p []byte) error {
	ks := s.st.Keys(p)
	fmt.Fprintf(c, "+KEYS %d\n", len(ks))
	for _, k := range ks {
		fmt.Fprintf(c, "%d\n", len(k))
		_, _ = c.Write(k)
		_, _ = io.WriteString(c, "\n")
	}
	return nil
}
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
	_ = s.ln.Close()
	s.mu.Lock()
	for c := range s.conns {
		_ = c.SetReadDeadline(time.Now())
	}
	s.mu.Unlock()
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
