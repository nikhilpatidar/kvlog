package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nikhilpatidar/kvlog"
	"github.com/nikhilpatidar/kvlog/internal/server"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: kvlog serve|client")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "serve":
		serve(os.Args[2:])
	case "client":
		client(os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, "usage: kvlog serve|client")
		os.Exit(2)
	}
}

func serve(args []string) {
	f := flag.NewFlagSet("serve", flag.ExitOnError)
	dir := f.String("dir", ".", "data directory")
	addr := f.String("addr", "127.0.0.1:6380", "listen address")
	fs := f.String("fsync", "interval", "fsync mode")
	_ = f.Parse(args)
	m, err := kvlog.ParseFsyncMode(*fs)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	st, err := kvlog.Open(*dir, kvlog.Options{Fsync: m})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer st.Close()
	s, err := server.New(*addr, st)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, s.Addr())
	go s.Serve()
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	_ = s.Shutdown(context.Background())
}

func client(args []string) {
	f := flag.NewFlagSet("client", flag.ExitOnError)
	addr := f.String("addr", "127.0.0.1:6380", "server address")
	_ = f.Parse(args)
	c, err := net.DialTimeout("tcp", *addr, 5*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer c.Close()
	r := bufio.NewReader(c)
	lines := []string{}
	if f.NArg() > 0 {
		lines = []string{strings.Join(f.Args(), " ")}
	} else {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			lines = append(lines, sc.Text())
		}
	}
	for _, line := range lines {
		fmt.Fprintln(c, line)
		h, err := r.ReadString('\n')
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		h = strings.TrimSuffix(h, "\n")
		fmt.Println(h)
		if strings.HasPrefix(h, "+VALUE ") {
			n, _ := strconv.Atoi(strings.TrimPrefix(h, "+VALUE "))
			v := make([]byte, n)
			if _, err := io.ReadFull(r, v); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			_, _ = r.ReadString('\n')
			fmt.Println(string(v))
		} else if strings.HasPrefix(h, "+KEYS ") {
			n, _ := strconv.Atoi(strings.TrimPrefix(h, "+KEYS "))
			for i := 0; i < n; i++ {
				line, err := r.ReadString('\n')
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				klen, err := strconv.Atoi(strings.TrimSpace(line))
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				k := make([]byte, klen)
				if _, err := io.ReadFull(r, k); err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				_, _ = r.ReadString('\n')
				fmt.Println(string(k))
			}
		}
	}
}
