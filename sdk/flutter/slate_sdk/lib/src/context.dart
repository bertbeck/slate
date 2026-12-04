import 'api.dart';

/// What a plugin knows about where it is running. Slate builds one per slot.
class SlateContext {
  /// Creates a context.
  const SlateContext({
    required this.workspaceSlug,
    required this.userId,
    required this.role,
    required this.transport,
  });

  /// The current workspace, for example "acme".
  final String workspaceSlug;

  /// The signed-in user's id.
  final String userId;

  /// The user's workspace role: owner, admin, member or guest.
  final String role;

  /// The transport Slate provides; use [apiFor] rather than calling it directly.
  final SlateTransport transport;

  /// True for workspace owners and admins.
  bool get isAdmin => role == 'owner' || role == 'admin';

  /// True for everyone except guests.
  bool get canWrite => role != 'guest';

  /// A client for [pluginId]'s backend routes in this workspace.
  PluginApi apiFor(String pluginId) => PluginApi(transport, workspaceSlug, pluginId);
}

/// The item shown on the item detail page.
class SlateItemRef {
  /// Creates an item reference.
  const SlateItemRef({required this.key, required this.projectKey, required this.title, required this.status});

  /// Item key, for example "BAG-12".
  final String key;

  /// Project key, for example "BAG".
  final String projectKey;

  /// Item title.
  final String title;

  /// Status: backlog, todo, doing, review or done.
  final String status;
}
