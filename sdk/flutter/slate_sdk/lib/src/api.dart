/// How the SDK reaches the Slate API. The Slate app (or the sandbox host)
/// provides the implementation, so the SDK carries no HTTP dependency.
abstract class SlateTransport {
  /// Sends [method] to [path] (relative to /api/v1, for example
  /// "/workspaces/acme/plugins/time-tracker/me/running") and returns the
  /// decoded JSON body. Throws [SlateApiException] on an error response.
  Future<Object?> send(String method, String path, {Object? body});
}

/// An error response from Slate or from a plugin route.
class SlateApiException implements Exception {
  /// Creates an exception.
  SlateApiException(this.status, this.code, this.message);

  /// HTTP status (0 when the server could not be reached).
  final int status;

  /// Machine-readable code, for example "not_found" or "conflict".
  final String code;

  /// Human-readable message, safe to show to the user.
  final String message;

  @override
  String toString() => message;
}

/// A typed client for one plugin's own backend routes:
/// /api/v1/workspaces/{workspace}/plugins/{pluginId}/...
///
/// It can only reach that prefix. Paths passed in must start with "/".
class PluginApi {
  /// Creates a client for [pluginId] in [workspaceSlug].
  PluginApi(this._transport, this.workspaceSlug, this.pluginId);

  final SlateTransport _transport;

  /// The workspace the client is bound to.
  final String workspaceSlug;

  /// The plugin whose routes this client calls.
  final String pluginId;

  /// The URL prefix every call goes under.
  String get prefix => '/workspaces/$workspaceSlug/plugins/$pluginId';

  String _path(String path) {
    if (!path.startsWith('/') || path.contains('..')) {
      throw ArgumentError.value(path, 'path', 'must start with / and stay under the plugin prefix');
    }
    return '$prefix$path';
  }

  /// GET [path] and return the JSON object.
  Future<Map<String, dynamic>> get(String path) async => _asMap(await _transport.send('GET', _path(path)));

  /// POST [body] to [path] and return the JSON object.
  Future<Map<String, dynamic>> post(String path, [Object? body]) async =>
      _asMap(await _transport.send('POST', _path(path), body: body ?? const <String, dynamic>{}));

  /// PUT [body] to [path] and return the JSON object.
  Future<Map<String, dynamic>> put(String path, Object body) async => _asMap(await _transport.send('PUT', _path(path), body: body));

  /// DELETE [path] and return the JSON object (empty when there is no body).
  Future<Map<String, dynamic>> delete(String path) async => _asMap(await _transport.send('DELETE', _path(path)));

  /// Reads this plugin's admin settings: {"schema": [...], "values": {...}}.
  Future<Map<String, dynamic>> settings() => get('/_settings');

  /// Saves admin settings (workspace admins only).
  Future<Map<String, dynamic>> saveSettings(Map<String, dynamic> values) => put('/_settings', values);

  static Map<String, dynamic> _asMap(Object? v) => v is Map ? Map<String, dynamic>.from(v) : <String, dynamic>{};
}
