package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"time"
)

func main() {
	timeout := flag.Duration("timeout", 3*time.Second, "dial timeout")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: pinger [flags] host:port")
		os.Exit(2)
	}
	conn, err := net.DialTimeout("tcp", flag.Arg(0), *timeout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	_ = conn.Close()
	fmt.Println("ok")
}
