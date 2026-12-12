"""Laravel-style validation for the rules this app uses: required, string, array, url, max, items."""
import ipaddress
import re

from app.support.http import ValidationError


def _present(value):
    return value is not None and value != "" and value != []


def _check(field, value, rules, errors):
    """Rules are tuples in Laravel's order: ("required",), ("string",), ("array",), ("url",), ("max", n)."""
    found = []
    names = [r[0] for r in rules]
    if not _present(value):
        if "required" in names:
            found.append(f"The {field} field is required.")
    elif "string" in names and not isinstance(value, str):
        found.append(f"The {field} field must be a string.")
    elif "array" in names and not isinstance(value, list):
        found.append(f"The {field} field must be an array.")
    else:
        for rule in rules:
            if rule[0] == "url" and not is_url(value):
                found.append(f"The {field} field must be a valid URL.")
            elif rule[0] == "email" and not is_email(value):
                found.append(f"The {field} field must be a valid email address.")
            elif rule[0] == "max" and len(value) > rule[1]:
                if isinstance(value, list):
                    found.append(f"The {field} field must not have more than {rule[1]} items.")
                else:
                    found.append(f"The {field} field must not be greater than {rule[1]} characters.")
    if found:
        errors[field] = found


def validate(data, rules):
    """`rules`: list of (field, rules, item_rules or None). Returns only the declared fields."""
    errors, valid = {}, {}
    for field, field_rules, item_rules in rules:
        value = data.get(field)
        _check(field, value, field_rules, errors)
        if item_rules and isinstance(value, list):
            for i, item in enumerate(value):
                _check(f"{field}.{i}", item, item_rules, errors)
        valid[field] = value if _present(value) else None
    if errors:
        raise ValidationError(errors)
    return valid


_LABEL = re.compile(r"(?:[^\W_]|-)+")
_PORT = re.compile(r"[0-9]+")


def is_url(value):
    """http(s)://[user:pass@]host[:port][/path][?query][#fragment], per validation.md."""
    if any(ch.isspace() or ord(ch) < 32 or ord(ch) == 127 for ch in value):
        return False
    scheme, sep, rest = value.partition("://")
    if not sep or scheme.lower() not in ("http", "https"):
        return False
    end = min([i for i in (rest.find(c) for c in "/?#") if i != -1], default=len(rest))
    authority = rest[:end]
    if "@" in authority:
        authority = authority.rpartition("@")[2]
    if authority.startswith("["):
        host, bracket, port = authority[1:].partition("]")
        if not bracket:
            return False
        try:
            ipaddress.IPv6Address(host)
        except ValueError:
            return False
    else:
        host, colon, port = authority.partition(":")
        port = colon + port
        if not host or not all(_LABEL.fullmatch(label) for label in host.split(".")):
            return False
    return port == "" or (port.startswith(":") and bool(_PORT.fullmatch(port[1:])))


def is_email(value):
    local, at, domain = value.rpartition("@")
    return bool(at and local and domain and "@" not in domain and "." not in (domain[0], domain[-1])
                and not any(ch.isspace() for ch in value))
