package topgg

import (
	"github.com/danielgtaylor/huma/v2"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

// NewTopGgHandler serves the top.gg vote webhook under prefix.
func NewTopGgHandler(deps *deps.Deps, humaAPI huma.API, prefix string) {
	g := huma.NewGroup(humaAPI, prefix)
	huma.Post(g, "/webhook", HandleTopGg(deps), func(o *huma.Operation) {
		o.Tags = []string{"Top.gg"}
		o.Summary = "Receive a vote"
	})
}
