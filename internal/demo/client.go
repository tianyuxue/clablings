package demo

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

type Request struct {
	Version   int    `json:"version"`
	ID        string `json:"id"`
	Command   string `json:"command"`
	Node      string `json:"node,omitempty"`
	Interface string `json:"interface,omitempty"`
	Target    string `json:"target,omitempty"`
	Action    string `json:"action,omitempty"`
	Tab       int    `json:"tab,omitempty"`
	Text      string `json:"text,omitempty"`
}

type Response struct {
	Version int    `json:"version"`
	ID      string `json:"id"`
	OK      bool   `json:"ok"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type Client struct {
	conn net.Conn
	dec  *json.Decoder
	enc  *json.Encoder
}

func Dial(path string, timeout time.Duration) (*Client, error) {
	deadline := time.Now().Add(timeout)
	for {
		conn, err := net.DialTimeout("unix", path, 250*time.Millisecond)
		if err == nil {
			c := &Client{conn: conn, dec: json.NewDecoder(bufio.NewReader(conn)), enc: json.NewEncoder(conn)}
			var hello map[string]any
			if err := c.dec.Decode(&hello); err != nil {
				conn.Close()
				return nil, err
			}
			if hello["event"] != "hello" {
				conn.Close()
				return nil, fmt.Errorf("unexpected control handshake: %v", hello)
			}
			return c, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("connect control socket: %w", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) WaitEvent(want string, timeout time.Duration) error {
	_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
	defer c.conn.SetReadDeadline(time.Time{})
	for {
		var event struct {
			Event string `json:"event"`
		}
		if err := c.dec.Decode(&event); err != nil {
			return err
		}
		if event.Event == want {
			return nil
		}
	}
}

func (c *Client) Command(req Request) error {
	_ = c.conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	defer c.conn.SetReadDeadline(time.Time{})
	if err := c.enc.Encode(req); err != nil {
		return err
	}
	for {
		var raw json.RawMessage
		if err := c.dec.Decode(&raw); err != nil {
			return err
		}
		var event struct {
			Event string `json:"event"`
		}
		if json.Unmarshal(raw, &event) == nil && event.Event != "" {
			continue
		}
		var response Response
		if err := json.Unmarshal(raw, &response); err != nil {
			return err
		}
		if response.ID != req.ID {
			continue
		}
		if !response.OK {
			if response.Error != nil {
				return fmt.Errorf("%s: %s", response.Error.Code, response.Error.Message)
			}
			return fmt.Errorf("control command %s failed", req.Command)
		}
		return nil
	}
}
