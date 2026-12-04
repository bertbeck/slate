// Package slatesdk is the Slate plugin SDK for Go (v0.1.0).
//
// A plugin implements [Plugin]. Slate calls [Plugin.Init] once with a [Host],
// which is the only way a plugin can reach Slate: read-only data access,
// event subscriptions, plugin-scoped key-value storage, HTTP routes under the
// plugin's own prefix, a logger and admin-configured settings.
//
// Everything a plugin may do must be declared in its manifest (plugin.json,
// see [Manifest]). The host refuses any call, event subscription or route the
// manifest does not declare.
//
// This module depends only on the Go standard library and must never import
// Slate's core packages. The boundary test in this module enforces that.
package slatesdk

// Version is the SDK version implemented by this module.
const Version = "0.1.0"
