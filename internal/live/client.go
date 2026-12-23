package live

import (
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// client is one websocket of one player inside one room.
type client struct {
	conn   *websocket.Conn
	player string
	out    chan []byte
	done   chan struct{} // closed once the client leaves the room
	once   sync.Once
}

// push queues a message without ever blocking the room.
func (c *client) push(msg []byte) {
	select {
	case c.out <- msg:
	default:
	}
}

// closeWith sends the given close code, then ends the socket. The client's
// side reads the code and knows why it was closed.
func (c *client) closeWith(code int, reason string) {
	c.once.Do(func() {
		if code != 0 {
			c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(writeWait))
		}
		c.conn.Close()
		close(c.done)
	})
}

// read applies the client's inputs to the fight, under the room's mutex.
// A silent socket is reaped after pongWait; a pong or an input resets the
// deadline.
func (c *client) read(rm clientRoom) {
	defer rm.leave(c)

	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		rm.input(c, data)
	}
}

// write drains the client's queue into the socket, one message at a time,
// and pings so a dead socket is noticed even when the client is idle.
func (c *client) write(rm clientRoom) {
	defer rm.leave(c)

	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	for {
		select {
		case msg := <-c.out:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ping.C:
			if err := c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait)); err != nil {
				return
			}
		case <-c.done:
			return
		}
	}
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// The proxy signature check in front of this handler is the real gate:
	// it proves the request came through Discord (or, in dev, from a local
	// browser). Whatever Origin it carries is fine.
	CheckOrigin: func(*http.Request) bool { return true },
}
