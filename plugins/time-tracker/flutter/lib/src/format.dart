/// Formats [seconds] as "2h 05m", "12m 30s" or "45s".
String formatDuration(int seconds) {
  if (seconds < 0) seconds = 0;
  final h = seconds ~/ 3600;
  final m = (seconds % 3600) ~/ 60;
  final s = seconds % 60;
  if (h > 0) return '${h}h ${m.toString().padLeft(2, '0')}m';
  if (m > 0) return '${m}m ${s.toString().padLeft(2, '0')}s';
  return '${s}s';
}

/// Reads an integer from decoded JSON (numbers arrive as int or double).
int jsonInt(Object? v) => v is num ? v.toInt() : 0;
