import 'package:flutter_test/flutter_test.dart';
import 'package:slate/core/models.dart';

void main() {
  test('Item parses core fields', () {
    final i = Item({'key': 'BAG-1', 'title': 'x', 'status': 'doing', 'points': 3, 'blocked': true});
    expect(i.key, 'BAG-1');
    expect(i.points, 3);
    expect(i.blocked, isTrue);
  });
}
