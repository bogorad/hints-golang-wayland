// Package sway speaks the Sway IPC wire protocol directly over $SWAYSOCK. It
// does not shell out to swaymsg.
package sway

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
)

const (
	magic      = "i3-ipc"
	msgGetTree = 4
	headerSize = len(magic) + 4 + 4
)

// Rect is an integer rectangle from the Sway tree.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Node is one node of the Sway IPC GET_TREE reply.
type Node struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	Type             string  `json:"type"`
	Border           string  `json:"border"`
	Output           string  `json:"output"`
	AppID            *string `json:"app_id"`
	Pid              *uint32 `json:"pid"`
	Focused          bool    `json:"focused"`
	Visible          bool    `json:"visible"`
	Rect             Rect    `json:"rect"`
	WindowRect       Rect    `json:"window_rect"`
	WindowProperties *struct {
		Class string `json:"class"`
	} `json:"window_properties"`
	Nodes    []Node `json:"nodes"`
	Floating []Node `json:"floating_nodes"`
}

// Focused is the focused window's details needed by the tool.
type Focused struct {
	ID         int64
	PID        uint32
	AppID      string
	Name       string
	Output     string
	Border     string
	Class      string
	Rect       Rect
	WindowRect Rect
}

// Client is a single Sway IPC connection.
type Client struct {
	conn net.Conn
}

// Dial connects to the Sway IPC socket at path (normally $SWAYSOCK).
func Dial(path string) (*Client, error) {
	if path == "" {
		return nil, fmt.Errorf("sway: empty SWAYSOCK")
	}
	c, err := net.Dial("unix", path)
	if err != nil {
		return nil, fmt.Errorf("sway: dial ipc: %w", err)
	}
	return &Client{conn: c}, nil
}

// DialEnv connects to $SWAYSOCK.
func DialEnv() (*Client, error) { return Dial(os.Getenv("SWAYSOCK")) }

// Close closes the IPC connection.
func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) roundtrip(msgType uint32, payload []byte) ([]byte, error) {
	hdr := make([]byte, headerSize)
	copy(hdr, magic)
	binary.LittleEndian.PutUint32(hdr[6:], uint32(len(payload)))
	binary.LittleEndian.PutUint32(hdr[10:], msgType)
	if _, err := c.conn.Write(append(hdr, payload...)); err != nil {
		return nil, fmt.Errorf("sway: write ipc: %w", err)
	}
	rhdr := make([]byte, headerSize)
	if _, err := io.ReadFull(c.conn, rhdr); err != nil {
		return nil, fmt.Errorf("sway: read ipc header: %w", err)
	}
	if string(rhdr[:6]) != magic {
		return nil, fmt.Errorf("sway: bad ipc magic %q", rhdr[:6])
	}
	n := binary.LittleEndian.Uint32(rhdr[6:])
	body := make([]byte, n)
	if _, err := io.ReadFull(c.conn, body); err != nil {
		return nil, fmt.Errorf("sway: read ipc body: %w", err)
	}
	return body, nil
}

// GetTree returns the full Sway tree root.
func (c *Client) GetTree() (*Node, error) {
	body, err := c.roundtrip(msgGetTree, nil)
	if err != nil {
		return nil, err
	}
	var root Node
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("sway: decode tree: %w", err)
	}
	return &root, nil
}

// FocusedWindow returns the focused view: a con or floating_con with a pid.
func (c *Client) FocusedWindow() (*Focused, error) {
	root, err := c.GetTree()
	if err != nil {
		return nil, err
	}
	var node *Node
	var nodeOutput string
	// Sway sets "output" only on output and workspace nodes, not on cons
	// (verified live 2026-12-08), so carry the nearest output ancestor down.
	var walk func(n *Node, output string)
	walk = func(n *Node, output string) {
		if n == nil || node != nil {
			return
		}
		if n.Type == "output" {
			output = n.Name
		}
		if n.Focused && n.Pid != nil && (n.Type == "con" || n.Type == "floating_con") {
			node = n
			nodeOutput = output
			return
		}
		for i := range n.Nodes {
			walk(&n.Nodes[i], output)
		}
		for i := range n.Floating {
			walk(&n.Floating[i], output)
		}
	}
	walk(root, "")
	if node == nil {
		return nil, fmt.Errorf("sway: no focused window")
	}
	if nodeOutput == "" {
		nodeOutput = node.Output
	}
	f := &Focused{
		ID:         node.ID,
		PID:        *node.Pid,
		Name:       node.Name,
		Output:     nodeOutput,
		Border:     node.Border,
		Rect:       node.Rect,
		WindowRect: node.WindowRect,
	}
	if node.AppID != nil {
		f.AppID = *node.AppID
	}
	if node.WindowProperties != nil {
		f.Class = node.WindowProperties.Class
	}
	return f, nil
}
