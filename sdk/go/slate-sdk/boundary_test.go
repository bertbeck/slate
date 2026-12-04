package slatesdk

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestNoCoreImports fails if any file in this module imports anything other
// than the Go standard library or this module's own packages. That keeps the
// SDK free of Slate's core code.
const ownModule = "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"

func TestNoCoreImports(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == ownModule || strings.HasPrefix(p, ownModule+"/") {
				continue
			}
			first := strings.SplitN(p, "/", 2)[0]
			if strings.Contains(first, ".") || p == "slate" || strings.HasPrefix(p, "slate/") {
				t.Errorf("%s imports %q: the SDK may only use the Go standard library", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
