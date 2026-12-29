package main

import (
	"fmt"
	"net"
	"time"
)

func main() {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	go func() {
		defer client.Close()
		_ = WriteFrame(client, []byte("TCP is a byte stream; framing restores message boundaries"))
	}()

	_ = server.SetReadDeadline(time.Now().Add(2 * time.Second))
	message, err := ReadFrame(server, DefaultMaxFrameSize)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(message))
}
