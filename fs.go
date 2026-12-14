package rwbyadv3

import (
	"embed"
)

//go:embed cards/img/*
var cardFS embed.FS

func GetCardFS() embed.FS {
	return cardFS
}

// all: keeps the files whose names start with _ or ., which a plain
// pattern skips inside directories: Vite names chunks from a hash, and a
// chunk like _app/immutable/chunks/_ATn58YT.js went missing, failing the
// whole Activity with SvelteKit's 500 page.
//
//go:embed all:www/build
var wwwFS embed.FS

func GetWwwFS() embed.FS {
	return wwwFS
}
