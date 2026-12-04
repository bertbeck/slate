import 'package:flutter_test/flutter_test.dart';
import 'package:slate_sdk/slate_sdk.dart';

class _Plugin extends SlatePlugin {
  const _Plugin(this.id, [this.sdkVersion = slateSdkVersion]);
  @override
  final String id;
  @override
  final String sdkVersion;
  @override
  String get name => 'Test';
  @override
  String get version => '1.0.0';
}

class _Recorder implements SlateTransport {
  final calls = <String>[];
  @override
  Future<Object?> send(String method, String path, {Object? body}) async {
    calls.add('$method $path');
    return {'ok': true};
  }
}

void main() {
  test('registry validates and filters', () {
    final r = SlatePluginRegistry()..register(const _Plugin('alpha'))..register(const _Plugin('beta'));
    expect(r.enabled({'beta'}).map((p) => p.id), ['beta']);
    expect(() => r.register(const _Plugin('alpha')), throwsArgumentError);
    expect(() => r.register(const _Plugin('Bad Id')), throwsArgumentError);
    expect(() => r.register(const _Plugin('gamma', '0.2.0')), throwsArgumentError);
  });

  test('sdk compatibility policy', () {
    expect(checkSdkCompatible('0.1.0'), isNull);
    expect(checkSdkCompatible('0.1.1'), isNotNull);
    expect(checkSdkCompatible('1.0.0'), isNotNull);
    expect(checkSdkCompatible('x'), isNotNull);
  });

  test('PluginApi stays under its prefix', () async {
    final t = _Recorder();
    final api = PluginApi(t, 'acme', 'time-tracker');
    await api.get('/me/running');
    await api.post('/items/BAG-1/start');
    expect(t.calls, ['GET /workspaces/acme/plugins/time-tracker/me/running', 'POST /workspaces/acme/plugins/time-tracker/items/BAG-1/start']);
    expect(() => api.get('me'), throwsArgumentError);
    expect(() => api.get('/../../members'), throwsArgumentError);
  });

  test('default slots are empty', () {
    const p = _Plugin('alpha');
    final host = SlateContext(workspaceSlug: 'acme', userId: 'u1', role: 'member', transport: _Recorder());
    expect(p.projectTabs(host), isEmpty);
    expect(p.navEntries(host), isEmpty);
    expect(host.canWrite, isTrue);
    expect(host.isAdmin, isFalse);
    expect(const SlateItemRef(key: 'A-1', projectKey: 'A', title: 't', status: 'todo').key, 'A-1');
  });
}
