package plugins

import (
	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"

	// plugin-imports:begin (scripts/link-plugin.sh edits between these markers)
	timetracker "github.com/bertbeck/slate_dev/plugins/time-tracker"
	// plugin-imports:end
)

// Available lists the plugins compiled into this build. A plugin is only
// loaded when its ID is also listed in the PLUGINS environment variable.
// There is no dynamic loading in v0.1.
func Available() map[string]func() sdk.Plugin {
	return map[string]func() sdk.Plugin{
		// plugin-registry:begin (scripts/link-plugin.sh edits between these markers)
		"time-tracker": func() sdk.Plugin { return timetracker.New() },
		// plugin-registry:end
	}
}
