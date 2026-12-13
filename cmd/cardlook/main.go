// Command cardlook writes the guessed arena look and attack kinds into the
// card YAML files, so the owner can correct them by hand:
//
//	go run ./cmd/cardlook -dir cards/yml [-write]
//
// Each top-level card file gains a `look:` (after `semblance:` or at the end)
// when missing, and every attack gains its guessed `kind:` (after `name:`).
// Editing happens on the yaml.v3 node tree, so comments and key order
// survive. Without -write it only prints the files it would change.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"gopkg.in/yaml.v3"
)

func main() {
	dir := flag.String("dir", "cards/yml", "directory containing the card YAML files")
	write := flag.Bool("write", false, "write the changes back to the files")
	flag.Parse()

	changed, err := run(*dir, *write)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cardlook:", err)
		os.Exit(1)
	}
	for _, path := range changed {
		fmt.Println(path)
	}
}

// run edits every top-level card YAML in dir. With write the changed files
// are rewritten; the returned paths are the files changed, or that would
// change.
func run(dir string, write bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}

	var changed []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		switch ext := filepath.Ext(entry.Name()); ext {
		case ".yml", ".yaml":
		default:
			continue
		}

		path := filepath.Join(dir, entry.Name())
		did, err := editFile(path, write)
		if err != nil {
			return changed, fmt.Errorf("%s: %w", path, err)
		}
		if did {
			changed = append(changed, path)
		}
	}

	return changed, nil
}

// editFile adds the guessed look: and attack kind: nodes to one card file.
// It reports whether the file changed (or would change).
func editFile(path string, write bool) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return false, fmt.Errorf("parse: %w", err)
	}
	if len(doc.Content) == 0 {
		return false, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return false, nil
	}

	var card cards.Card
	if err := yaml.Unmarshal(data, &card); err != nil {
		return false, fmt.Errorf("parse card: %w", err)
	}
	if card.ID == "" {
		return false, nil // not a card file
	}

	changed := false

	if keyIndex(root, "look") < 0 {
		setKey(root, "look", lookNode(cards.BodyOf(&card), cards.PaletteOf(&card)), "semblance")
		changed = true
	}

	if addKinds(root) > 0 {
		changed = true
	}
	if i := keyIndex(root, "variants"); i >= 0 {
		for _, variant := range root.Content[i+1].Content {
			if variant.Kind != yaml.MappingNode {
				continue
			}
			if addKinds(variant) > 0 {
				changed = true
			}
		}
	}

	if !changed || !write {
		return changed, nil
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return false, err
	}
	if err := enc.Close(); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return false, err
	}

	return true, nil
}

func keyIndex(m *yaml.Node, key string) int {
	if m.Kind != yaml.MappingNode {
		return -1
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// setKey inserts key/value into a mapping after the after key, or at the end
// when after is absent.
func setKey(m *yaml.Node, key string, value *yaml.Node, after string) {
	pos := len(m.Content)
	if after != "" {
		if i := keyIndex(m, after); i >= 0 {
			pos = i + 2
		}
	}

	m.Content = append(m.Content, nil, nil)
	copy(m.Content[pos+2:], m.Content[pos:])
	m.Content[pos] = scalar(key)
	m.Content[pos+1] = value
}

func lookNode(body string, palette []string) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	m.Content = append(m.Content, scalar("body"), scalar(body))

	pal := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, c := range palette {
		pal.Content = append(pal.Content, scalar(c))
	}
	m.Content = append(m.Content, scalar("palette"), pal)

	return m
}

// addKinds adds the guessed kind: after name: to every attack of a card
// mapping. It returns how many attacks were changed.
func addKinds(card *yaml.Node) int {
	i := keyIndex(card, "attacks")
	if i < 0 {
		return 0
	}
	seq := card.Content[i+1]
	if seq.Kind != yaml.SequenceNode {
		return 0
	}

	added := 0
	for _, attack := range seq.Content {
		if attack.Kind != yaml.MappingNode {
			continue
		}
		if keyIndex(attack, "kind") >= 0 {
			continue
		}

		name := ""
		if j := keyIndex(attack, "name"); j >= 0 {
			name = attack.Content[j+1].Value
		}
		kind := cards.AttackKind(&cards.Attack{Name: name})
		setKey(attack, "kind", scalar(string(kind)), "name")
		added++
	}

	return added
}

func scalar(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}
