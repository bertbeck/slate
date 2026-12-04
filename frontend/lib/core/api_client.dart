import 'package:dio/dio.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:uuid/uuid.dart';

const String kApiBase = String.fromEnvironment('API_BASE_URL', defaultValue: 'http://localhost:8030/api/v1');

/// Error from the API envelope `{"error":{"code","message"}}`.
class ApiException implements Exception {
  ApiException(this.code, this.message, {this.status = 0});
  final String code;
  final String message;
  final int status;

  @override
  String toString() => message;
}

/// Thin dio wrapper: bearer + device id interceptors, envelope mapping.
class ApiClient {
  ApiClient._(this._dio, this._prefs);

  final Dio _dio;
  final SharedPreferences _prefs;
  String? _token;
  void Function()? onUnauthorized;

  static const _tokenKey = 'slate.token';
  static const _deviceKey = 'slate.device';

  static Future<ApiClient> create() async {
    final prefs = await SharedPreferences.getInstance();
    var device = prefs.getString(_deviceKey);
    if (device == null) {
      device = const Uuid().v4();
      await prefs.setString(_deviceKey, device);
    }
    final dio = Dio(BaseOptions(
      baseUrl: kApiBase,
      connectTimeout: const Duration(seconds: 15),
      receiveTimeout: const Duration(seconds: 60),
      headers: {'X-Device-Id': device},
    ));
    final c = ApiClient._(dio, prefs);
    c._token = prefs.getString(_tokenKey);
    dio.interceptors.add(InterceptorsWrapper(onRequest: (o, h) {
      final t = c._token;
      if (t != null) o.headers['Authorization'] = 'Bearer $t';
      h.next(o);
    }));
    return c;
  }

  String get baseUrl => _dio.options.baseUrl;
  bool get hasToken => _token != null;

  Future<void> setToken(String? t) async {
    _token = t;
    if (t == null) {
      await _prefs.remove(_tokenKey);
    } else {
      await _prefs.setString(_tokenKey, t);
    }
  }

  String? get pendingRoute => _prefs.getString('slate.next');
  Future<void> setPendingRoute(String? r) =>
      r == null ? _prefs.remove('slate.next') : _prefs.setString('slate.next', r);

  String? get lastWorkspace => _prefs.getString('slate.ws');
  Future<void> setLastWorkspace(String slug) => _prefs.setString('slate.ws', slug);

  /// Absolute URL for a server-relative path such as /api/v1/files/…
  String absolute(String path) {
    if (path.startsWith('http')) return path;
    final u = Uri.parse(baseUrl);
    return '${u.scheme}://${u.authority}$path';
  }

  Future<dynamic> get(String path, {Map<String, dynamic>? query}) =>
      _send(() => _dio.get(path, queryParameters: _clean(query)));
  Future<dynamic> post(String path, [Object? body]) => _send(() => _dio.post(path, data: body ?? {}));
  Future<dynamic> patch(String path, Object body) => _send(() => _dio.patch(path, data: body));
  Future<dynamic> put(String path, Object body) => _send(() => _dio.put(path, data: body));
  Future<dynamic> delete(String path) => _send(() => _dio.delete(path));

  Future<dynamic> upload(String path, String filename, List<int> bytes) => _send(() => _dio.post(
        path,
        data: FormData.fromMap({'file': MultipartFile.fromBytes(bytes, filename: filename)}),
      ));

  Future<List<int>> getBytes(String path) async {
    try {
      final r = await _dio.get<List<int>>(path, options: Options(responseType: ResponseType.bytes));
      return r.data ?? <int>[];
    } on DioException catch (e) {
      throw ApiException('network', 'Could not download that file.', status: e.response?.statusCode ?? 0);
    }
  }

  Future<dynamic> postForm(String path, Map<String, String> fields, String filename, List<int> bytes) =>
      _send(() => _dio.post(
            path,
            data: FormData.fromMap({...fields, 'file': MultipartFile.fromBytes(bytes, filename: filename)}),
          ));

  Map<String, dynamic>? _clean(Map<String, dynamic>? q) {
    if (q == null) return null;
    final out = <String, dynamic>{};
    q.forEach((k, v) {
      if (v != null && v.toString().isNotEmpty) out[k] = v;
    });
    return out;
  }

  Future<dynamic> _send(Future<Response<dynamic>> Function() fn) async {
    try {
      final r = await fn();
      return r.data;
    } on DioException catch (e) {
      final status = e.response?.statusCode ?? 0;
      final data = e.response?.data;
      if (data is Map && data['error'] is Map) {
        final err = data['error'] as Map;
        if (status == 401) onUnauthorized?.call();
        throw ApiException('${err['code']}', '${err['message']}', status: status);
      }
      if (status == 401) onUnauthorized?.call();
      throw ApiException('network', 'Could not reach the server. Check your connection.', status: status);
    }
  }
}
