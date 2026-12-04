package slatesdk

import "errors"

// Errors returned by hosts. Compare with errors.Is.
var (
	// ErrNotFound means the item, project or key does not exist or is not visible.
	ErrNotFound = errors.New("slatesdk: not found")
	// ErrForbidden means the caller lacks permission.
	ErrForbidden = errors.New("slatesdk: forbidden")
	// ErrNotDeclared means the plugin used a scope, event or route its manifest does not declare.
	ErrNotDeclared = errors.New("slatesdk: not declared in plugin.json")
	// ErrNoWorkspace means the context carries no caller, so no workspace is known.
	ErrNoWorkspace = errors.New("slatesdk: context has no workspace caller")
	// ErrTooLarge means a storage key or value is over the limit.
	ErrTooLarge = errors.New("slatesdk: key or value too large")
)
