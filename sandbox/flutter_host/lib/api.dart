import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:slate_sdk/slate_sdk.dart';

/// Base URL of the staging server (not including /api/v1).
const String kSandboxUrl = String.fromEnvironment('SANDBOX_URL', defaultValue: 'http://localhost:8040');

/// Talks to the staging API as one sandbox user. Implements [SlateTransport],
/// so plugins get the same client shape they get inside Slate.
class SandboxApi implements SlateTransport {
  SandboxApi(this.token, {http.Client? client}) : _client = client ?? http.Client();

  final String token;
  final http.Client _client;

  Map<String, String> get _headers => {'Authorization': 'Bearer $token', 'Content-Type': 'application/json'};

  /// Sends a request to /api/v1[path].
  @override
  Future<Object?> send(String method, String path, {Object? body}) async {
    final uri = Uri.parse('$kSandboxUrl/api/v1$path');
    final req = http.Request(method, uri)..headers.addAll(_headers);
    if (body != null) req.body = jsonEncode(body);
    late http.Response res;
    try {
      res = await http.Response.fromStream(await _client.send(req));
    } catch (e) {
      throw SlateApiException(0, 'network', 'Cannot reach the sandbox at $kSandboxUrl. Is it running? (make sandbox-up)');
    }
    final decoded = res.body.isEmpty ? null : _tryDecode(res.body);
    if (res.statusCode >= 400) {
      final err = decoded is Map && decoded['error'] is Map ? decoded['error'] as Map : const {};
      throw SlateApiException(res.statusCode, '${err['code'] ?? 'error'}', '${err['message'] ?? 'HTTP ${res.statusCode}: ${res.body}'}');
    }
    return decoded;
  }

  Future<Map<String, dynamic>> getMap(String path) async => asMap(await send('GET', path));
  Future<List<Map<String, dynamic>>> getList(String path) async => asList(asMap(await send('GET', path))['data']);

  static Object? _tryDecode(String s) {
    try {
      return jsonDecode(s);
    } catch (_) {
      return s;
    }
  }
}

/// The sandbox's demo users (GET /_sandbox/users, no sign-in needed).
Future<List<Map<String, dynamic>>> fetchSandboxUsers() async {
  final res = await http.get(Uri.parse('$kSandboxUrl/_sandbox/users'));
  if (res.statusCode != 200) throw SlateApiException(res.statusCode, 'error', 'Sandbox not reachable at $kSandboxUrl');
  return asList(asMap(jsonDecode(res.body))['data']);
}

/// Restores the seed data.
Future<void> resetSandbox() async {
  await http.post(Uri.parse('$kSandboxUrl/_sandbox/reset'));
}

Map<String, dynamic> asMap(Object? v) => v is Map ? Map<String, dynamic>.from(v) : <String, dynamic>{};
List<Map<String, dynamic>> asList(Object? v) => v is List ? [for (final x in v) asMap(x)] : <Map<String, dynamic>>[];
