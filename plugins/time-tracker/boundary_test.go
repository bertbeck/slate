package timetracker

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestOnlySDKImports fails if the plugin imports anything except the Go
// standard library and the Slate SDK.
func TestOnlySDKImports(t *testing.T) {
	const sdkModule = "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// Skip nested modules (contract/) and the Flutter package.
			if path != "." {
				if _, statErr := os.Stat(filepath.Join(path, "go.mod")); statErr == nil || d.Name() == "flutter" {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == sdkModule || strings.HasPrefix(p, sdkModule+"/") {
				continue
			}
			if first := strings.SplitN(p, "/", 2)[0]; strings.Contains(first, ".") || p == "slate" || strings.HasPrefix(p, "slate/") {
				t.Errorf("%s imports %q: plugins may only use the standard library and the Slate SDK", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
