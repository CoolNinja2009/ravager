"""The label generator (DESIGN.md section 9.4). It makes labelled examples from:

- the dumps of tools/namedump (train/data/dump-*.jsonl): the tags of the rule pack, the project detectors, the
  Protected list, the app install folders and the temporary folder;
- the decisions of the owner (train/data/owner_decisions.tsv): folders that the owner removed or kept;
- the synthetic examples (train/data/synthetic/*.jsonl).

Each example has a class, an app key and a split ("train", "val" or "test"). All examples of one app key are in
the same split, so the test result does not come from names that the network remembers.
"""
import fnmatch
import glob
import hashlib
import json
import os
import zlib

from tokens import CLASSES

DATA = os.path.join(os.path.dirname(os.path.abspath(__file__)), "data")

# The class of a rule: the default of its category, and the rules that differ.
CATEGORY_CLASS = {"shader": "cache", "appcache": "cache", "pkgcache": "cache", "leftover": "temp", "ai": "cache"}
RULE_CLASS = {
    "ollama-models": "model_data", "hf-hub-repos": "model_data", "hf-xet-cache": "cache", "lmstudio-models": "model_data",
    "claude-shell-snapshots": "temp", "claude-legacy": "other", "claude-debug": "log", "claude-paste-cache": "cache",
    "claude-file-history": "other", "claude-temp": "temp", "crash-dumps": "log", "temp-old": "temp",
    "jetbrains-logs": "log", "gradle-daemon": "log", "gradle-jdks": "app_binary", "poetry-virtualenvs": "build",
}

PROT_CLASS = {"system": "app_binary", "user_work": "user_work", "secret": "config", "git": "user_work",
              "game_save": "user_work", "ai_config": "config", "vm_disk": "other"}

# Names of folders inside the app data folders whose class is known (the caches and storage of Chromium and
# Electron apps, logs, crash reports). Lower case.
APPDATA_NAMES = {
    "cache": "cache", "cache_data": "cache", "code cache": "cache", "gpucache": "cache", "grshadercache": "cache",
    "shadercache": "cache", "dawncache": "cache", "dawngraphitecache": "cache", "dawnwebgpucache": "cache",
    "cacheddata": "cache", "cachedextensionvsixs": "cache", "cachestorage": "cache", "scriptcache": "cache",
    "logs": "log", "log": "log", "crashpad": "log", "crashdumps": "log", "crashreports": "log", "reports": "log",
    "temp": "temp", "tmp": "temp",
    "local storage": "config", "indexeddb": "config", "session storage": "config", "databases": "config",
    "sync data": "config", "extension state": "config", "user": "config", "globalstorage": "config",
    "workspacestorage": "config",
}
APPDATA_ROOTS = [("~", "appdata", "local"), ("~", "appdata", "roaming"), ("~", "appdata", "locallow"),
                 ("~", "library", "caches"), ("~", "library", "application support"), ("~", "library", "logs"),
                 ("~", ".cache"), ("~", ".config"), ("~", ".local", "share"), ("~", ".local", "state")]

# Names of generated folders. A user_work example below such a name is not used: the folder may be the output
# of a build that no detector knows.
GENERATED = {"build", "out", "bin", "obj", "target", "dist", "debug", "release", "x64", "x86", ".vs", "node_modules",
             "__pycache__", ".cache", ".gradle", ".next", "cmake-build-debug", "cmake-build-release", "deps",
             "intermediate", "binaries", ".venv", "venv", "site-packages", ".tox", "coverage", "tmp", "temp", "logs",
             "packages", "vendor", ".idea", "cmakefiles"}

CONTAINERS = {"~", "c:", "d:", "appdata", "local", "roaming", "locallow", "program files", "program files (x86)",
              "programdata", "documents", "desktop", "projects", "library", "application support", "caches", "logs",
              ".cache", ".config", ".local", "share", "state", "usr", "lib", "lib64", "opt", "applications", "contents",
              "users", "home", "var", "src", "code", "dev", "repos", "packages", "microsoft", "programs", "temp", "tmp"}


def load_decisions():
    out = []
    p = os.path.join(DATA, "owner_decisions.tsv")
    if not os.path.exists(p):
        return out
    for line in open(p, encoding="utf-8"):
        line = line.rstrip("\n")
        if not line or line.startswith("#"):
            continue
        pat, cls = line.split("\t")
        out.append(([s.lower() for s in pat.split("/")], cls, pat))
    return out


def match_decision(segs_lower, decisions):
    for pat, cls, raw in decisions:
        if len(segs_lower) >= len(pat) and all(fnmatch.fnmatchcase(s, p) for s, p in zip(segs_lower, pat)):
            return cls, raw
    return None, None


def app_key(os_name, segs, hint=""):
    if hint:
        return os_name + ":" + hint.lower()
    for s in segs:
        s = s.lower()
        if s not in CONTAINERS:
            return os_name + ":" + s
    return os_name + ":" + "/".join(segs).lower()


def split_of(key):
    h = zlib.crc32(key.encode("utf-8")) % 10
    return "test" if h == 0 else ("val" if h == 1 else "train")


def under_root(segs_lower, roots):
    for r in roots:
        if len(segs_lower) > len(r) and tuple(segs_lower[:len(r)]) == r:
            return True
    return False


def label_dump(o, decisions):
    """The class, the app hint and the source of one example of a dump. The class is None when no source
    gives one."""
    segs = o["path"].split("/")
    low = [s.lower() for s in segs]
    cls, pat = match_decision(low, decisions)
    if cls:
        return cls, pat, "owner"
    if o.get("rule"):
        return RULE_CLASS.get(o["rule"], CATEGORY_CLASS.get(o.get("rule_cat"), "other")), o.get("rule_app") or o["rule"], "rule"
    if o.get("det"):
        return "build", o.get("project", ""), "detector"
    prot = o.get("prot", "")
    generated = any(s in GENERATED or s.startswith("build") or s.startswith("cmake-build") or s.startswith("node_modules")
                    or s.endswith(".dist-info") or s.endswith(".egg-info") or (s.startswith(".") and s != "~")
                    for s in low[1:])
    files = o.get("files") or []
    if files and sum(f.endswith(".pyc") for f in files) * 2 >= len(files):
        generated = True
    app_area = any(s in ("appdata", "library", "program files", "program files (x86)", "programdata", "usr", "opt",
                         "applications", "snap", "flatpak") for s in low)
    project = o.get("in_project") and not prot and low[0] == "~" and not app_area
    if prot == "user_work" or project:
        if generated:
            return None, "", ""
        return "user_work", "", "protect" if prot else "project"
    if prot in PROT_CLASS:
        return PROT_CLASS[prot], "", "protect"
    if o.get("app_root"):
        return "app_binary", o["app_root"], "apps"
    if o.get("in_temp"):
        return "temp", "", "temp"
    if under_root(low, APPDATA_ROOTS) and low[-1] in APPDATA_NAMES:
        return APPDATA_NAMES[low[-1]], "", "appdata_name"
    return None, "", ""


def load(include_unlabelled=False):
    """All examples. Each is a dict with os, segs, files, cls, app, split, source, and for a dump example the
    numbers of the tree model."""
    decisions = load_decisions()
    out = []
    seen = set()
    for path in sorted(glob.glob(os.path.join(DATA, "dump-*.jsonl"))):
        t_dump = os.path.getmtime(path)
        for line in open(path, encoding="utf-8"):
            o = json.loads(line)
            cls, hint, src = label_dump(o, decisions)
            if cls is None and not include_unlabelled:
                continue
            segs = o["path"].split("/")
            key = ("|".join(segs[-6:]).lower(), tuple(sorted(o["files"])))
            if key in seen:
                continue
            seen.add(key)
            app = app_key(o["os"], segs, hint)
            ex = dict(os=o["os"], segs=segs, files=o["files"], cls=cls, app=app, split=split_of(app), source=src,
                      size=o["size"], n_files=o["n_files"], n_dirs=o["n_dirs"], ext=o["ext"], depth=len(segs),
                      days=max(0.0, (t_dump - o["newest"]) / 86400.0) if o["newest"] else -1.0,
                      rule=bool(o.get("rule")), regen=bool(o.get("regen")), det=bool(o.get("det")),
                      rule_cat=o.get("rule_cat", ""), rule_id=o.get("rule", ""),
                      top=bool(o.get("rule") and not o.get("rule_depth")) or bool(o.get("det") and not o.get("det_depth")), rule_group=o.get("rule_group", ""), real=True)
            out.append(ex)
    out += hard_pairs(out)
    for path in sorted(glob.glob(os.path.join(DATA, "synthetic", "*.jsonl"))):
        for n, line in enumerate(open(path, encoding="utf-8")):
            line = line.strip()
            if not line:
                continue
            try:
                o = json.loads(line)
            except json.JSONDecodeError:
                continue
            stem = os.path.splitext(os.path.basename(path))[0]
            if o.get("class") not in CLASSES and stem in CLASSES:
                o["class"] = stem  # the class of the file (an agent wrote its own sub classes)
            if not check_synthetic(o):
                continue
            segs = [s for s in o["path"].split("/") if s]
            if o["path"].startswith("/"):
                segs = segs  # an absolute path of macOS or Linux: the names after the root
            key = ("|".join(segs[-6:]).lower(), tuple(sorted(o["files"])))
            if key in seen:
                continue
            seen.add(key)
            app = app_key(o["os"], segs, "syn-" + o.get("app", ""))
            out.append(dict(os=o["os"], segs=segs, files=o["files"][:32], cls=o["class"], app=app, split=split_of(app),
                            source="synthetic:" + os.path.basename(path), real=False))
    return out


TRAP_NAMES = ["build", "cache", "temp", "logs", "dist", "out", "tmp", "Cache", "Build", "log"]
PLAIN_NAMES = ["data", "files", "storage", "store", "content", "Data"]
CODE_DOC = {"code": 6, "doc": 4, "image": 1, "audio": 3, "video": 2}


def hard_pairs(examples, n_user=2500, n_removable=0):
    """The hard cases of section 9.4, made from real examples: a folder of user work (code, documents, media)
    under a name of a removable folder, and a removable folder under a plain name. The copy keeps the files, the
    app key and the split of the example, so the names of the files decide the class."""
    import random
    rnd = random.Random(11)
    uw = [e for e in examples if e["cls"] == "user_work" and e["real"] and e["n_files"] > 0 and
          sum(e["ext"][g] for g in CODE_DOC.values()) * 2 >= e["n_files"]]
    rm = [e for e in examples if e["cls"] in ("cache", "build", "temp") and e["real"]]
    out = []
    for src, n, names in ((uw, n_user, TRAP_NAMES), (rm, n_removable, PLAIN_NAMES)):
        rnd.shuffle(src)
        for e in src[:n]:
            c = dict(e)
            c["segs"] = e["segs"][:-1] + [rnd.choice(names)]
            c["source"] = "pair:" + e["source"]
            out.append(c)
    return out


def check_synthetic(o):
    """The checks of a synthetic example: the fields, the class, the system, the names."""
    try:
        if o.get("class") not in CLASSES or o.get("os") not in ("windows", "darwin", "linux"):
            return False
        files = o.get("files")
        if not isinstance(files, list) or not (1 <= len(files) <= 64) or not all(isinstance(f, str) and f for f in files):
            return False
        if any("/" in f or "\\" in f for f in files):
            return False
        p = o.get("path")
        if not isinstance(p, str) or not p or "\\" in p:
            return False
        if "/users/" in p.lower() and not p.startswith("~") and "/Users/Shared" not in p:
            return False  # a home folder written with a user name
        return True
    except Exception:
        return False


def summary(examples):
    import collections
    c = collections.Counter((e["split"], e["cls"]) for e in examples)
    lines = []
    for cls in CLASSES:
        lines.append("%-11s train %6d  val %5d  test %5d" % (cls, c[("train", cls)], c[("val", cls)], c[("test", cls)]))
    return "\n".join(lines)


if __name__ == "__main__":
    ex = load()
    print(len(ex), "examples")
    print(summary(ex))
