package slatesdk

import "context"

// Plugin is implemented by every Slate plugin.
//
// ID, Name and Version must match the plugin's manifest. SDKVersion is the
// SDK version the plugin was built against (for example "0.1.0").
type Plugin interface {
	// ID is the plugin's unique, lowercase identifier, for example "time-tracker".
	ID() string
	// Name is the human-readable name shown to workspace admins.
	Name() string
	// Version is the plugin's own semantic version.
	Version() string
	// SDKVersion is the SDK version the plugin requires.
	SDKVersion() string
	// Manifest returns the raw contents of the plugin's plugin.json.
	// Compiled-in plugins usually embed the file with go:embed.
	Manifest() []byte
	// Init is called once when Slate loads the plugin. The plugin registers its
	// routes and event handlers here. Returning an error disables the plugin.
	Init(ctx context.Context, host Host) error
	// Shutdown is called once when Slate stops. It should return quickly.
	Shutdown(ctx context.Context) error
}
