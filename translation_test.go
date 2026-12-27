package filago_test

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/itbm-labs/filago"
)

// The catalogue lists every interface text, so that a translator can find them all, and the
// fallback in the React code must be the same English text.
func TestTheCatalogueHasEveryInterfaceText(t *testing.T) {
	t.Parallel()

	catalogue := filago.NewMapTranslator().Catalog("en")
	call := regexp.MustCompile(`\bt\(\s*'([a-z0-9_.]+)',\s*(?:'((?:[^'\\]|\\.)*)'|"([^"]*)")`)
	used := map[string]bool{}
	err := filepath.WalkDir("packages/react/src", func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range call.FindAllStringSubmatch(string(source), -1) {
			key, fallback := match[1], match[2]+match[3]
			used[key] = true
			if text, ok := catalogue["ui."+key]; !ok || text != fallback {
				t.Errorf("%s: the text of ui.%s is %q, but the catalogue has %q", path, key, fallback, text)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(used) == 0 {
		t.Fatal("found no interface texts")
	}
}
