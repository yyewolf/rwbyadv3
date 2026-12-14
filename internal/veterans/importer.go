package veterans

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// importHeader is the CSV's first line: the import refuses anything else.
var importHeader = []string{"discord_id", "set_id", "card_name"}

// ImportCounts is what one import run reports, printed for the owner and
// never carrying an id.
type ImportCounts struct {
	// Read is how many data rows the CSV held, header excluded.
	Read int

	// Inserted is how many rows were new.
	Inserted int

	// Present is how many rows were already in the table: the import
	// leaves them exactly as they are, claims included.
	Present int
}

// Import fills the veterans table from r. The CSV is a
// discord_id,set_id,card_name header then one row per veteran; an empty
// card_name means the set was picked at random. Everything lands in one
// transaction with ON CONFLICT DO NOTHING, so running the import twice
// changes nothing and never resets a claim, and the database stamps
// imported_at. A row whose discord_id is not a bare number, or whose set is
// not one of the main sets, fails the whole import: nothing is written and
// the error names the line, never the id.
func Import(ctx context.Context, db *models.DB, r io.Reader) (ImportCounts, error) {
	rows, err := readImport(r)
	if err != nil {
		return ImportCounts{}, err
	}

	var counts ImportCounts
	counts.Read = len(rows)

	err = db.Tx(ctx, func(tx *models.DB) error {
		for _, row := range rows {
			inserted, err := tx.Veterans.
				Upsert(ctx, row, ant.OnConflict(&models.Veterans.DiscordID).DoNothing())
			if err != nil {
				return err
			}
			if inserted {
				counts.Inserted++
			} else {
				counts.Present++
			}
		}
		return nil
	})
	if err != nil {
		return ImportCounts{}, err
	}

	return counts, nil
}

// readImport parses and validates the whole CSV before anything is written,
// so a bad row anywhere leaves the table untouched.
func readImport(r io.Reader) ([]*models.Veteran, error) {
	cr := csv.NewReader(r)

	header, err := cr.Read()
	if err == io.EOF {
		return nil, fmt.Errorf("veterans: the CSV is empty, want a %s header", strings.Join(importHeader, ","))
	}
	if err != nil {
		return nil, fmt.Errorf("veterans: %w", err)
	}
	if !slices.Equal(header, importHeader) {
		return nil, fmt.Errorf("veterans: the header must be %s, got %s",
			strings.Join(importHeader, ","), strings.Join(header, ","))
	}

	var rows []*models.Veteran
	for {
		record, err := cr.Read()
		if err == io.EOF {
			return rows, nil
		}
		if err != nil {
			// The csv package's own errors already name the line.
			return nil, fmt.Errorf("veterans: %w", err)
		}

		line, _ := cr.FieldPos(0)
		discordID, setID, cardName := record[0], record[1], record[2]

		if !allDigits(discordID) {
			return nil, fmt.Errorf("veterans: line %d: discord_id must be a bare number", line)
		}
		if !slices.Contains(MainSets, setID) {
			return nil, fmt.Errorf("veterans: line %d: set_id is not one of the main sets", line)
		}

		row := &models.Veteran{
			DiscordID: discordID,
			SetID:     &setID,
		}
		if cardName != "" {
			row.CardName = &cardName
		}
		rows = append(rows, row)
	}
}

// allDigits reports whether s is a non-empty run of 0-9, as Discord ids are.
func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
