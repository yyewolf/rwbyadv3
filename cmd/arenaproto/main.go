// Command arenaproto is a throwaway local prototype of the arena Activity:
// a top-down 2D raid against one Grimm boss, simulated on the server at
// 20 Hz and drawn in the browser. Open several tabs to play together.
//
//	go run ./cmd/arenaproto -cards cards/yml -lag 80
//	open http://localhost:8090
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"io"
	"io/fs"
	"log"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yyewolf/rwbyadv3/internal/cards"
)

//go:embed static
var static embed.FS

type client struct {
	id  int
	out chan []byte
}

type server struct {
	mu      sync.Mutex
	g       *game
	clients map[int]*client
	lag     time.Duration
}

func main() {
	addr := flag.String("addr", ":8090", "listen address")
	cardsDir := flag.String("cards", "cards/yml", "card YAML folder")
	bossID := flag.String("boss", "beowolf", "boss Grimm card id")
	lag := flag.Duration("lag", 0, "simulated one-way network delay, e.g. 80ms")
	flag.Parse()

	cards.ParseCards(*cardsDir)
	if cards.Cards[*bossID] == nil {
		log.Fatalf("unknown boss %q", *bossID)
	}

	s := &server{g: newGame(*bossID), clients: map[int]*client{}, lag: *lag}
	go s.loop()

	sub, _ := fs.Sub(static, "static")
	http.Handle("/", http.FileServer(http.FS(sub)))
	http.HandleFunc("/api/cards", s.cardList)
	http.HandleFunc("/api/boss", s.setBoss)
	http.HandleFunc("/img/", cardImage)
	http.HandleFunc("/ws", s.ws)

	log.Printf("arena prototype on http://localhost%s (lag %s)", *addr, *lag)
	log.Fatal(http.ListenAndServe(*addr, nil))
}

func (s *server) loop() {
	t := time.NewTicker(time.Second / tickRate)
	for range t.C {
		s.mu.Lock()
		s.g.step(1.0 / tickRate)
		msg, _ := json.Marshal(s.g.snapshot())
		// Events raised by inputs between ticks ride this snapshot too.
		s.g.events = s.g.events[:0]
		for _, c := range s.clients {
			select {
			case c.out <- msg:
			default: // a slow client drops snapshots rather than stalling the loop
			}
		}
		s.mu.Unlock()
	}
}

type cardInfo struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Body    string   `json:"body"`
	Palette []string `json:"pal"`
}

func (s *server) cardList(w http.ResponseWriter, r *http.Request) {
	var out []cardInfo
	for _, def := range cards.Cards {
		if def.Parent != nil || len(def.Attacks) == 0 {
			continue
		}
		ci := cardInfo{ID: def.ID, Name: def.Name, Type: string(def.Type)}
		if def.Type == cards.CardTypeGrimm {
			ci.Body = grimmBody(def.ID)
		} else {
			ci.Body = charBody(def)
		}
		out = append(out, ci)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// setBoss swaps the boss and restarts the fight: /api/boss?id=nevermore.
func (s *server) setBoss(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	def := cards.Cards[id]
	if def == nil || def.Type != cards.CardTypeGrimm {
		http.Error(w, "unknown grimm", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.g.bossCard = id
	s.g.reset()
	s.mu.Unlock()
}

func cardImage(w http.ResponseWriter, r *http.Request) {
	// /img/<card>/<icon|battle>
	var id, kind string
	rest := r.URL.Path[len("/img/"):]
	for i := 0; i < len(rest); i++ {
		if rest[i] == '/' {
			id, kind = rest[:i], rest[i+1:]
		}
	}
	format := map[string]string{"icon": "webp", "battle": "png"}[kind]
	if format == "" {
		http.NotFound(w, r)
		return
	}
	img, err := cards.GetEmbeddableImage(id, kind, format)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/"+format)
	w.Header().Set("Cache-Control", "max-age=3600")
	_, _ = io.Copy(w, img)
}

var upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

type inMsg struct {
	T   string  `json:"t"` // mv, sk, roll, sem
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	FX  float64 `json:"fx"`
	FY  float64 `json:"fy"`
	I   int     `json:"i"`
	Seq int     `json:"sq"`
}

func (s *server) ws(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	cardID := q.Get("card")
	def := cards.Cards[cardID]
	if def == nil || len(def.Attacks) == 0 {
		http.Error(w, "unknown card", http.StatusBadRequest)
		return
	}
	name := q.Get("name")
	if name == "" || len(name) > 24 {
		name = def.Name
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	s.mu.Lock()
	p := s.g.addPlayer(name, cardID)
	c := &client{id: p.ID, out: make(chan []byte, 64)}
	s.clients[p.ID] = c
	roster := s.rosterLocked()
	welcome, _ := json.Marshal(map[string]any{
		"t": "welcome", "id": p.ID, "w": worldW, "h": worldH, "wall": wall, "pillars": pillars,
		"skills": p.Skills, "speed": p.speed, "r": playerRadius, "roster": roster,
		"rollCd": rollCooldown, "semFull": semblanceFull,
	})
	s.broadcastLocked(mustJSON(map[string]any{"t": "roster", "roster": roster}))
	s.mu.Unlock()
	log.Printf("player %d joined as %s (%s)", p.ID, name, cardID)

	done := make(chan struct{})
	go s.writer(conn, c, welcome, done)
	defer func() {
		close(done)
		s.mu.Lock()
		delete(s.clients, p.ID)
		s.g.removePlayer(p.ID)
		s.broadcastLocked(mustJSON(map[string]any{"t": "roster", "roster": s.rosterLocked()}))
		s.mu.Unlock()
		log.Printf("player %d left", p.ID)
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var m inMsg
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		if s.lag > 0 {
			time.Sleep(s.lag)
		}
		s.mu.Lock()
		switch m.T {
		case "mv":
			s.g.inputMove(p, vec{m.X, m.Y}, vec{m.FX, m.FY}, m.Seq)
		case "sk":
			s.g.inputSkill(p, m.I, vec{m.FX, m.FY})
		case "roll":
			s.g.inputRoll(p)
		case "sem":
			s.g.inputSemblance(p)
		}
		s.mu.Unlock()
	}
}

// writer sends the welcome then every snapshot, each delayed by the
// simulated lag while keeping their order.
func (s *server) writer(conn *websocket.Conn, c *client, first []byte, done chan struct{}) {
	type timed struct {
		at  time.Time
		msg []byte
	}
	q := make(chan timed, 128)
	go func() {
		for {
			select {
			case <-done:
				return
			case m := <-c.out:
				select {
				case q <- timed{time.Now().Add(s.lag), m}:
				default:
				}
			}
		}
	}()
	_ = conn.WriteMessage(websocket.TextMessage, first)
	for {
		select {
		case <-done:
			return
		case m := <-q:
			time.Sleep(time.Until(m.at))
			if conn.WriteMessage(websocket.TextMessage, m.msg) != nil {
				return
			}
		}
	}
}

type rosterEntry struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Card    string   `json:"card"`
	Body    string   `json:"body"`
	Palette []string `json:"pal"`
	Skills  []skill  `json:"skills"`
}

func (s *server) rosterLocked() []rosterEntry {
	var out []rosterEntry
	for _, p := range s.g.players {
		out = append(out, rosterEntry{p.ID, p.Name, p.Card, p.Body, p.Palette, p.Skills})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *server) broadcastLocked(msg []byte) {
	for _, c := range s.clients {
		select {
		case c.out <- msg:
		default:
		}
	}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
