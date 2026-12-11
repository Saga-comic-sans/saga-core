package main

import (
	"bufio"
	"crypto/tls"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/platform/mtls"
)

var out string

func files(node, svc string) (chain, key, root string) {
	d := filepath.Join(out, node)
	return filepath.Join(d, svc+".chain.crt"), filepath.Join(d, svc+".key"), filepath.Join(out, "root.crt")
}

func serve(node string) string {
	chain, key, root := files(node, "grpc")
	cfg, err := mtls.ServerConfig(chain, key, root, mtls.WithPeerCheck(mtls.RequireService("grpc")))
	if err != nil {
		fmt.Println("server config", node, err)
		os.Exit(1)
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		fmt.Println("listen", node, err)
		os.Exit(1)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				tc := c.(*tls.Conn)
				if err := tc.Handshake(); err != nil {
					fmt.Printf("       [%s server] rejected: %v\n", node, err)
					return
				}
				peer, svc, _ := mtls.PeerNodeID(tc.ConnectionState().PeerCertificates[0])
				fmt.Fprintf(tc, "hello %s/%s, this is %s\n", peer, svc, node)
			}(c)
		}
	}()
	return ln.Addr().String()
}

func call(label, from, svc, addr, serverName string) {
	defer settle()
	chain, key, root := files(from, svc)
	cfg, err := mtls.ClientConfig(chain, key, root, serverName)
	if err != nil {
		fmt.Printf("  FAIL %s: client config: %v\n", label, err)
		return
	}
	c, err := tls.Dial("tcp", addr, cfg)
	if err != nil {
		fmt.Printf("  FAIL %s: %v\n", label, err)
		return
	}
	defer c.Close()
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		fmt.Printf("  FAIL %s: rejected by server: %v\n", label, err)
		return
	}
	serial := c.ConnectionState().PeerCertificates[0].SerialNumber
	fmt.Printf("  OK   %s: %q (server cert serial %x)\n", label, strings.TrimSpace(line), serial)
}

func settle() { time.Sleep(100 * time.Millisecond) }

func main() {
	flag.StringVar(&out, "pki", filepath.Join("..", "deploy", "pki", "out"), "PKI output directory")
	flag.Parse()
	nodes := flag.Args()
	if len(nodes) < 3 {
		nodes = []string{"node-a", "node-b", "node-c"}
	}
	addr := map[string]string{}
	for _, n := range nodes {
		addr[n] = serve(n)
	}
	a, b, c := nodes[0], nodes[1], nodes[2]

	fmt.Println("1. full mesh, grpc -> grpc (expect all OK)")
	for _, from := range nodes {
		for _, to := range nodes {
			if from != to {
				call(from+" -> "+to, from, "grpc", addr[to], "grpc."+to+".saga")
			}
		}
	}

	fmt.Println("\n2. wrong service: backup identity calls a grpc server (expect FAIL)")
	call(a+"/backup -> "+b, a, "backup", addr[b], "grpc."+b+".saga")

	fmt.Println("\n3. wrong expected name: talk to b but expect c's name (expect FAIL)")
	call(a+" -> "+b+" as "+c, a, "grpc", addr[b], "grpc."+c+".saga")

	fmt.Println("\n4. renewal: run `make certs-renew` in another terminal, then press Enter")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	fmt.Println("   (expect OK with a NEW server cert serial, same running server)")
	call(b+" -> "+a, b, "grpc", addr[a], "grpc."+a+".saga")
}
