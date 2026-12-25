// Command smtpserver runs the test email service (internal/smtptest) for the integration tests:
// STARTTLS on -addr, TLS from the first byte on -tls-addr, with a certificate for -name signed by
// the CA it writes to -ca-out.
package main

import (
	"crypto/tls"
	"flag"
	"log"
	"net"
	"os"

	"github.com/pragadeesh-seekahost/vps-panel/internal/smtptest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:2587", "STARTTLS listen address")
	tlsAddr := flag.String("tls-addr", "127.0.0.1:2465", "TLS listen address")
	name := flag.String("name", "smtp.ci-test.example", "host name on the certificate")
	caOut := flag.String("ca-out", "smtp-ca.pem", "where to write the CA certificate (PEM)")
	user := flag.String("user", "ci-user@ci-test.example", "the one account that may send")
	pass := flag.String("pass", "", "its password")
	dir := flag.String("dir", "mail", "where accepted messages are written")
	busy := flag.String("busy-file", "", "while this file exists, later… addresses are asked to try again")
	flag.Parse()
	if *pass == "" {
		log.Fatal("-pass is required")
	}
	cfg, ca, err := smtptest.Certificate(*name)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*caOut, ca, 0o644); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*dir, 0o755); err != nil {
		log.Fatal(err)
	}
	s := &smtptest.Server{Name: *name, User: *user, Pass: *pass, Dir: *dir, TLS: cfg, Busy: *busy}
	plain, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	wrapped, err := tls.Listen("tcp", *tlsAddr, cfg)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("test email service: STARTTLS on %s, TLS on %s", *addr, *tlsAddr)
	go func() { log.Fatal(s.Serve(wrapped, true)) }()
	log.Fatal(s.Serve(plain, false))
}
