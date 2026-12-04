package main

import (
	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"

	timetracker "github.com/bertbeck/slate_dev/plugins/time-tracker"
)

// compiledIn lists the plugins the staging server can run.
//
// To try your own plugin: add a require + replace for its module to
// sandbox/staging/go.mod, import it here and add its constructor below.
// See docs/plugin-sdk/03-sandbox-guide.md.
var compiledIn = map[string]func() sdk.Plugin{
	"time-tracker": func() sdk.Plugin { return timetracker.New() },
}
