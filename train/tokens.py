"""The tokenizer and the name inputs of the name network (DESIGN.md section 9.1).

internal/rank/tokens.go has the same code in Go. The parity test (internal/rank/parity_test.go) checks that both
give the same output. Change both files together.
"""
import math

BUCKETS = 4096
DIM = 32
SEGMENTS = 6
SAMPLE = 32
NAME_MAX = 64  # runes of a normalised name that count
SHAPES = 12
CLASSES = ["cache", "build", "log", "temp", "model_data", "user_work", "app_binary", "config", "other"]

HEX_TOK = "\ue000"
GUID_TOK = "\ue001"
EDGE = "\ue002"


def _lower(c):
    lo = c.lower()
    return lo if len(lo) == 1 else c


def _is_hex(c):
    return "0" <= c <= "9" or "a" <= c <= "f"


def _is_digit(c):
    return "0" <= c <= "9"


def _guid_at(a, i):
    if i + 36 > len(a):
        return False
    for k in range(36):
        c = a[i + k]
        if k in (8, 13, 18, 23):
            if c != "-":
                return False
        elif not _is_hex(c):
            return False
    return i + 36 == len(a) or not _is_hex(a[i + 36])


def normalize(name):
    """Lower case, GUIDs to GUID_TOK, hex runs of 8 or more (with a digit and a letter) to HEX_TOK, digit runs of
    4 or more to '#'."""
    a = [_lower(c) for c in name]
    out = []
    i, n = 0, len(a)
    while i < n:
        c = a[i]
        if (i == 0 or not _is_hex(a[i - 1])) and _guid_at(a, i):
            out.append(GUID_TOK)
            i += 36
            continue
        if _is_hex(c) and (i == 0 or not _is_hex(a[i - 1])):
            j = i
            while j < n and _is_hex(a[j]):
                j += 1
            run = a[i:j]
            if j - i >= 8 and any(_is_digit(x) for x in run) and any(not _is_digit(x) for x in run):
                out.append(HEX_TOK)
                i = j
                continue
        if _is_digit(c) and (i == 0 or not _is_digit(a[i - 1])):
            j = i
            while j < n and _is_digit(a[j]):
                j += 1
            if j - i >= 4:
                out.append("#")
                i = j
                continue
        out.append(c)
        i += 1
    return "".join(out[:NAME_MAX])


def fnv32(b):
    h = 2166136261
    for x in b:
        h ^= x
        h = (h * 16777619) & 0xFFFFFFFF
    return h


def trigrams(name):
    """The bucket of each character trigram of the normalised name, with an edge mark at each end."""
    s = normalize(name)
    if not s:
        return []
    s = EDGE + s + EDGE
    return [fnv32(s[k:k + 3].encode("utf-8")) % BUCKETS for k in range(len(s) - 2)]


def extension(name):
    i = name.rfind(".")
    if i <= 0 or i == len(name) - 1:
        return ""
    e = "".join(_lower(c) for c in name[i + 1:])
    return "" if len(e) > 10 else e


def shapes(segments, files):
    """The 12 shape features. segments is the full list of rank.PathSegments, files the sample."""
    base = segments[-1] if segments else ""
    n = len(files)
    norm = [normalize(f) for f in files]
    nb = normalize(base)

    def share(pred):
        return sum(1 for x in pred if x) / n if n else 0.0

    exts = set(extension(f) for f in files) - {""}
    return [
        min(len(base), NAME_MAX) / 32.0,
        (sum(min(len(f), NAME_MAX) for f in files) / n / 32.0) if n else 0.0,
        share(HEX_TOK in x or GUID_TOK in x for x in norm),
        share(extension(f) == "" for f in files),
        len(exts) / 32.0,
        share("#" in x for x in norm),
        n / 32.0,
        share(f.startswith(".") for f in files),
        1.0 if (HEX_TOK in nb or GUID_TOK in nb or "#" in nb) else 0.0,
        share(any("A" <= c <= "Z" for c in f) for f in files),
        share(any(ord(c) >= 0x80 for c in f) for f in files),
        min(len(segments), 16) / 16.0,
    ]


def inputs(segments, files):
    """The inputs of one folder: the trigram buckets of the last 6 segments (the last segment first), the trigram
    buckets of each file name, and the shape features."""
    segs = list(reversed(segments[-SEGMENTS:]))
    return [trigrams(s) for s in segs], [trigrams(f) for f in files[:SAMPLE]], shapes(segments, files[:SAMPLE])
