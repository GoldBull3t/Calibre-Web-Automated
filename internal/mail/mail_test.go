package mail

import (
	"bufio"
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestSendTestEmailPlainAndSTARTTLSRequirement(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 2; i++ {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = c.Write([]byte("220 localhost ESMTP\r\n"))
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					up := strings.ToUpper(strings.TrimSpace(line))
					switch {
					case strings.HasPrefix(up, "EHLO"), strings.HasPrefix(up, "HELO"):
						_, _ = c.Write([]byte("250-localhost\r\n250 SIZE 10240000\r\n"))
					case strings.HasPrefix(up, "MAIL FROM:"), strings.HasPrefix(up, "RCPT TO:"):
						_, _ = c.Write([]byte("250 OK\r\n"))
					case up == "DATA":
						_, _ = c.Write([]byte("354 End data with <CR><LF>.<CR><LF>\r\n"))
						for {
							dline, derr := r.ReadString('\n')
							if derr != nil || strings.TrimRight(dline, "\r\n") == "." {
								break
							}
						}
						_, _ = c.Write([]byte("250 OK\r\n"))
					case up == "QUIT":
						_, _ = c.Write([]byte("221 Bye\r\n"))
						return
					default:
						_, _ = c.Write([]byte("250 OK\r\n"))
					}
				}
			}(conn)
		}
	}()

	// UseSSL == 0 (plain) should succeed
	if err := SendTestEmail(SMTPSettings{Server: "127.0.0.1", Port: port, UseSSL: 0, From: "a@example.com"}, "b@example.com"); err != nil {
		t.Fatalf("UseSSL=0 falhou: %v", err)
	}

	// UseSSL == 1 (STARTTLS) against server without STARTTLS must fail
	if err := SendTestEmail(SMTPSettings{Server: "127.0.0.1", Port: port, UseSSL: 1, From: "a@example.com"}, "b@example.com"); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("UseSSL=1 devia exigir STARTTLS, obteve: %v", err)
	}
}
