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
	out    outbox
	done   chan struct{} // closed once the client leaves the room
	once   sync.Once
}

func newClient(conn *websocket.Conn) *client {
	return &client{conn: conn, out: outbox{ready: make(chan struct{}, 1)}, done: make(chan struct{})}
}

// outbox is what a client is still owed, in order. A snapshot that says
// nothing lasting gives way to the next one, so a slow client catches up on
// where things are instead of replaying where they were.
type outbox struct {
	mu    sync.Mutex
	queue []outMsg
	ready chan struct{} // holds one token while the queue may have messages
}

type outMsg struct {
	data  []byte
	stale bool // the next snapshot replaces it
}

// add queues a message and reports whether the client still keeps up.
func (o *outbox) add(m outMsg, snapshot bool) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if n := len(o.queue); snapshot && n > 0 && o.queue[n-1].stale {
		o.queue[n-1] = m
		return true
	}
	if len(o.queue) >= clientBuffer {
		return false
	}
	o.queue = append(o.queue, m)
	select {
	case o.ready <- struct{}{}:
	default:
	}
	return true
}

// take empties the queue.
func (o *outbox) take() []outMsg {
	o.mu.Lock()
	defer o.mu.Unlock()
	q := o.queue
	o.queue = nil
	return q
}

// push queues a message without ever blocking the room. Nothing is dropped: a
// client too far behind loses its socket, and reconnecting catches it up.
func (c *client) push(msg []byte) {
	if !c.out.add(outMsg{data: msg}, false) {
		c.conn.Close()
	}
}

// pushSnapshot queues a snapshot; keep says it must arrive, whatever follows.
func (c *client) pushSnapshot(msg []byte, keep bool) {
	if !c.out.add(outMsg{data: msg, stale: !keep}, true) {
		c.conn.Close()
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
		case <-c.out.ready:
			for _, m := range c.out.take() {
				c.conn.SetWriteDeadline(time.Now().Add(writeWait))
				if err := c.conn.WriteMessage(websocket.TextMessage, m.data); err != nil {
					return
				}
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
