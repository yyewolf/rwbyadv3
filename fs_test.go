package rwbyadv3

import (
	"io/fs"
	"os"
	"testing"
)

// TestWwwFSEmbedsEveryBuiltFile walks the frontend build on disk and checks
// every file made it into the binary, names starting with _ or . included.
func TestWwwFSEmbedsEveryBuiltFile(t *testing.T) {
	if _, err := os.Stat("www/build"); err != nil {
		t.Skip("www/build is not built")
	}
	n := 0
	err := fs.WalkDir(os.DirFS("."), "www/build", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		n++
		if _, err := fs.Stat(wwwFS, path); err != nil {
			t.Errorf("%s is built but not embedded", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("www/build holds no files")
	}
}
