package trust

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStore(t *testing.T) {
	t.Run("a published request's key matches it, and another key does not", func(t *testing.T) {
		store, err := Open("/project", t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()

		id, err := store.Publish("keys", "list-changed", "title", "detail", Binding("list-changed", "keys", "v"))

		if err != nil {
			t.Fatal(err)
		}
		key, err := os.ReadFile(filepath.Join(store.requests, id+".key"))
		if err != nil {
			t.Fatal(err)
		}
		if !store.KeyMatches(id, strings.TrimSpace(string(key))) || store.KeyMatches(id, strings.Repeat("0", 32)) {
			t.Fatal("KeyMatches did not tell the request's key from another")
		}
	})

	t.Run("binds a request to its kind, entry and value", func(t *testing.T) {
		if Binding("k", "e", "v1") == Binding("k", "e", "v2") {
			t.Fatal("two values gave one binding")
		}
	})
}
