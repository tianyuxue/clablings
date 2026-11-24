package demo

import (
	"bufio"
	"encoding/json"
	"net"
	"testing"
	"time"
)

func fakeClient(t *testing.T, handler func(Request) Response) *Client {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	go func() {
		enc := json.NewEncoder(serverConn)
		dec := json.NewDecoder(bufio.NewReader(serverConn))
		_ = enc.Encode(map[string]any{"version": 1, "event": "hello"})
		for {
			var req Request
			if err := dec.Decode(&req); err != nil {
				return
			}
			_ = enc.Encode(handler(req))
		}
	}()
	t.Cleanup(func() { _ = clientConn.Close(); _ = serverConn.Close() })
	c := &Client{conn: clientConn, dec: json.NewDecoder(bufio.NewReader(clientConn)), enc: json.NewEncoder(clientConn)}
	var hello map[string]any
	if err := c.dec.Decode(&hello); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestWaitScreenMatchesText(t *testing.T) {
	c := fakeClient(t, func(req Request) Response {
		return Response{Version: 1, ID: req.ID, OK: true, Text: "2 packets transmitted"}
	})
	if err := c.WaitScreen("2 packets transmitted", time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestWaitScreenTimesOut(t *testing.T) {
	c := fakeClient(t, func(req Request) Response {
		return Response{Version: 1, ID: req.ID, OK: true, Text: "still running"}
	})
	if err := c.WaitScreen("never", 200*time.Millisecond); err == nil {
		t.Fatal("expected timeout")
	}
}
