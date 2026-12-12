import 'http.dart';

/// Laravel's validation behaviour for the rules this app uses. Each method checks one field,
/// records its errors (rule order: required, type, format, size) and returns the value.
class Validator {
  final Map<String, Object?> input;
  final Map<String, List<String>> errors = {};

  Validator(this.input);

  /// `[required|nullable]|string|url?|max:n`
  String? string(String field, {bool required = false, bool url = false, int? max}) {
    final value = input[field];
    if (_absent(value)) {
      if (required) _add(field, 'The $field field is required.');
      return null;
    }
    return _string(field, value, url: url, max: max);
  }

  /// `nullable|array|max:items`, and `field.*` => `required|string|max:itemMax`.
  List<String> stringList(String field, {required int maxItems, required int itemMax}) {
    final value = input[field];
    if (_absent(value)) return [];
    if (value is! List) {
      _add(field, 'The $field field must be an array.');
      return [];
    }
    if (value.length > maxItems) _add(field, 'The $field field must not have more than $maxItems items.');
    final out = <String>[];
    for (var i = 0; i < value.length; i++) {
      final name = '$field.$i';
      if (value[i] == null) {
        _add(name, 'The $name field is required.');
      } else {
        final s = _string(name, value[i], max: itemMax);
        if (s != null) out.add(s);
      }
    }
    return out;
  }

  /// Throws the 422 if any rule failed.
  void validate() {
    if (errors.isNotEmpty) throw ValidationException(errors);
  }

  String? _string(String field, Object? value, {bool url = false, int? max}) {
    if (value is! String) {
      _add(field, 'The $field field must be a string.');
      return null;
    }
    final before = errors[field]?.length ?? 0;
    if (url && !isValidUrl(value)) _add(field, 'The $field field must be a valid URL.');
    if (max != null && value.runes.length > max) {
      _add(field, 'The $field field must not be greater than $max characters.');
    }
    return (errors[field]?.length ?? 0) == before ? value : null;
  }

  bool _absent(Object? v) => v == null || (v is String && v.isEmpty) || (v is List && v.isEmpty);

  void _add(String field, String message) => (errors[field] ??= []).add(message);
}

final _url = RegExp(
  r'^https?://'
  r'(?:[^\s/?#@]+@)?'
  r'(?:[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)*|\[[0-9A-Fa-f:.]+\])'
  r'(?::[0-9]+)?'
  r'(?:[/?#]\S*)?$',
  caseSensitive: false,
  unicode: true,
);

/// Laravel's `url:http,https`, as `validation.md` spells it out.
bool isValidUrl(String v) => !v.contains(RegExp(r'[\s\x00-\x1F\x7F]')) && _url.hasMatch(v);
