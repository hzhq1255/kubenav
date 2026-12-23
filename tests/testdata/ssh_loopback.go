// 仅供 tests/ssh_loopback.py 离线构建。只响应固定的合成文件请求，不执行远端命令。
package main

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"golang.org/x/crypto/ssh"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func key() (ed25519.PrivateKey, ssh.Signer) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	return private, must(ssh.NewSignerFromKey(must(private, err)))
}

func write(name string, data []byte) {
	if err := os.WriteFile(name, data, 0600); err != nil {
		panic(err)
	}
}

func main() {
	password := must(bufio.NewReader(os.Stdin).ReadString('\n'))
	_, host := key()
	client, identity := key()
	write("identity", pem.EncodeToMemory(must(ssh.MarshalPrivateKey(client, "fixture"))))
	listener := must(net.Listen("tcp4", "127.0.0.1:0"))
	port := listener.Addr().(*net.TCPAddr).Port
	prefix := fmt.Sprintf("[127.0.0.1]:%d ", port)
	write("known", append([]byte(prefix), ssh.MarshalAuthorizedKey(host.PublicKey())...))
	write("changed", append([]byte(prefix), ssh.MarshalAuthorizedKey(identity.PublicKey())...))
	denied := errors.New("denied")
	config := &ssh.ServerConfig{
		PasswordCallback: func(meta ssh.ConnMetadata, supplied []byte) (*ssh.Permissions, error) {
			fmt.Println("password")
			if meta.User() == "fixture" && string(supplied)+"\n" == password {
				return nil, nil
			}
			return nil, denied
		},
		PublicKeyCallback: func(meta ssh.ConnMetadata, public ssh.PublicKey) (*ssh.Permissions, error) {
			if meta.User() == "fixture" && bytes.Equal(public.Marshal(), identity.PublicKey().Marshal()) {
				return nil, nil
			}
			return nil, denied
		},
	}
	config.AddHostKey(host)
	fmt.Println(port)
	for {
		conn := must(listener.Accept())
		fmt.Println("connect")
		go serve(conn, config)
	}
}

func serve(conn net.Conn, config *ssh.ServerConfig) {
	defer fmt.Println("closed")
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
	if _, err := os.Stat("stall"); err == nil {
		_, _ = io.Copy(io.Discard, conn)
		return
	}
	server, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer server.Close()
	fmt.Println("authenticated")
	go ssh.DiscardRequests(requests)
	for incoming := range channels {
		if incoming.ChannelType() != "session" {
			_ = incoming.Reject(ssh.UnknownChannelType, "session only")
			continue
		}
		channel, requests, err := incoming.Accept()
		if err != nil {
			return
		}
		respond(channel, requests)
	}
}

func respond(channel ssh.Channel, requests <-chan *ssh.Request) {
	defer channel.Close()
	for request := range requests {
		var payload struct{ Command string }
		if request.Type != "exec" || ssh.Unmarshal(request.Payload, &payload) != nil {
			_ = request.Reply(false, nil)
			continue
		}
		var data []byte
		switch payload.Command {
		case "cd -P './source/' && pwd -P":
			fmt.Println("directory")
			data = []byte("/physical\n")
		case "cat < '/physical/config'", "cat < '/physical/ca'", "cat < '/physical/token'":
			name := payload.Command[len("cat < '/physical/") : len(payload.Command)-1]
			fmt.Println(name)
			data = must(os.ReadFile(name))
		default:
			fmt.Println("unexpected")
			_ = request.Reply(false, nil)
			return
		}
		_ = request.Reply(true, nil)
		_, _ = channel.Write(data)
		_, _ = channel.SendRequest("exit-status", false, []byte{0, 0, 0, 0})
		return
	}
}
