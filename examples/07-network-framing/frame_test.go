package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

func TestFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	want := []byte("first message")
	if err := WriteFrame(&buf, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFrame(&buf, DefaultMaxFrameSize)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestReadFrameHandlesFragmentedTCPStream(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	want := []byte("fragmented payload")
	go func() {
		var frame bytes.Buffer
		_ = WriteFrame(&frame, want)
		for _, b := range frame.Bytes() {
			_, _ = client.Write([]byte{b})
			time.Sleep(time.Millisecond)
		}
	}()

	got, err := ReadFrame(server, DefaultMaxFrameSize)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestReadFrameRejectsOversizedPayloadBeforeAllocation(t *testing.T) {
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], 1024)
	_, err := ReadFrame(bytes.NewReader(header[:]), 128)
	if err == nil {
		t.Fatal("expected oversized frame error")
	}
}

func TestReadFrameReportsTruncatedPayload(t *testing.T) {
	data := []byte{0, 0, 0, 4, 'o', 'k'}
	_, err := ReadFrame(bytes.NewReader(data), 128)
	if err == nil || err == io.EOF {
		t.Fatalf("expected unexpected EOF, got %v", err)
	}
}

func TestReadFrameRejectsZeroLimit(t *testing.T) {
	if _, err := ReadFrame(bytes.NewReader(nil), 0); err == nil {
		t.Fatal("expected invalid limit error")
	}
}
