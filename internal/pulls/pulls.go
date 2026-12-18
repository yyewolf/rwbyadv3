// Package pulls is the in-process feed behind the public /stats page: it
// holds the latest pulls and the running stats, learns of new opens through
// Publish after their transaction commits, and releases each open as one
// update a random 10 to 20 seconds later, so the page cannot tell who
// pulled. One UTC day change resets today's numbers. Visitors read it over
// web/stats; nothing here is written back to the database.
package pulls

import "time"

// Pull is one released pull on the wall.
type Pull struct {
	// Key names the pull on the page, the same one live and in the older
	// pages. It is the card id encrypted, so it says nothing about the card.
	Key      string    `json:"key"`
	CardType string    `json:"cardType"`
	Name     string    `json:"name"`
	Rarity   int       `json:"rarity"`
	Grimm    bool      `json:"grimm"`
	IV       float64   `json:"iv"`
	At       time.Time `json:"at"`
}

// Stats are the numbers beside the wall. Days are UTC.
type Stats struct {
	Today int `json:"today"`
	Week  int `json:"week"`
	// ByRarity is today's count for rarities 0 to 5.
	ByRarity [6]int `json:"byRarity"`
	// BestToday is today's highest IV pull, earliest winning a tie.
	BestToday *Pull `json:"bestToday"`
	// LastCollector is the last rarity 5 pull, any day.
	LastCollector *Pull `json:"lastCollector"`
}

// Update is one message for the stream: the new pulls and the totals after
// them. Pulls is never null in JSON.
type Update struct {
	Pulls []Pull `json:"pulls"`
	Stats Stats  `json:"stats"`
}
