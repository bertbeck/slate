/// The SDK version implemented by this package.
const String slateSdkVersion = '0.1.0';

final RegExp _semver = RegExp(r'^(\d+)\.(\d+)\.(\d+)$');

/// Returns null when a plugin built for [required] can run on this SDK,
/// otherwise a reason. Same policy as the Go SDK: same major version; for 0.x
/// also the same minor; and [required] must not be newer than this SDK.
String? checkSdkCompatible(String required) {
  final r = _semver.firstMatch(required);
  final h = _semver.firstMatch(slateSdkVersion)!;
  if (r == null) return 'sdkVersion "$required" must be MAJOR.MINOR.PATCH';
  final rq = [for (var i = 1; i <= 3; i++) int.parse(r.group(i)!)];
  final hv = [for (var i = 1; i <= 3; i++) int.parse(h.group(i)!)];
  if (rq[0] != hv[0]) return 'sdkVersion $required has a different major version than $slateSdkVersion';
  if (rq[0] == 0 && rq[1] != hv[1]) return 'sdkVersion $required: 0.x minor versions are not compatible with $slateSdkVersion';
  if (rq[1] > hv[1] || (rq[1] == hv[1] && rq[2] > hv[2])) return 'sdkVersion $required is newer than $slateSdkVersion';
  return null;
}
