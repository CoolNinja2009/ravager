"""Train the name network and the tree models, check them, and export them (DESIGN.md section 9.4).

    python train/train.py                    # all steps; writes internal/rank/model/* and the parity file
    python train/train.py --check-synthetic  # only the check of the synthetic examples

The report goes to standard output and to train/data/report.txt (not in git).
"""
import argparse
import datetime
import json
import math
import os
import random
import sys

import numpy as np
import torch

import export
import gb
import labels
import nn
import tokens
from tokens import CLASSES

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
MODEL_DIR = os.path.join(ROOT, "internal", "rank", "model")
PARITY = os.path.join(ROOT, "internal", "rank", "testdata", "parity.json")
REMOVABLE = [CLASSES.index(c) for c in ("cache", "build", "log", "temp")]
UW = CLASSES.index("user_work")

out_lines = []


def log(*a):
    s = " ".join(str(x) for x in a)
    print(s, flush=True)
    out_lines.append(s)


def target(probs, y):
    """The target of section 9.4: the user_work examples with a cache, build, log or temp probability of 0.9 or
    more."""
    uw = y == UW
    worst = probs[uw][:, REMOVABLE].max(1) if uw.any() else np.zeros(0)
    return int(uw.sum()), int((worst >= 0.9).sum()), float(worst.max()) if len(worst) else 0.0, worst


def report_net(name, probs, y):
    pred = probs.argmax(1)
    log("%s: accuracy %.3f, balanced accuracy %.3f" % (
        name, float(np.mean(pred == y)),
        float(np.mean([np.mean(pred[y == c] == c) for c in range(len(CLASSES)) if np.any(y == c)]))))
    log("  class        n   recall  precision")
    for c in range(len(CLASSES)):
        n = int(np.sum(y == c))
        if n == 0:
            continue
        rec = float(np.mean(pred[y == c] == c))
        prec = float(np.mean(y[pred == c] == c)) if np.any(pred == c) else 0.0
        log("  %-10s %6d  %.3f   %.3f" % (CLASSES[c], n, rec, prec))
    n, bad, worst, _ = target(probs, y)
    log("  target: %d user_work examples, %d with a cache/build/log/temp probability >= 0.9 (highest %.3f)" % (
        n, bad, worst))
    return bad


def check_synthetic(ex, enc, y, device):
    """Train a network on the real examples only, and compare its answers with the classes of the synthetic
    examples."""
    real_tr = [i for i, e in enumerate(ex) if e["real"] and e["split"] == "train"]
    syn = [i for i, e in enumerate(ex) if not e["real"]]
    if not syn:
        log("check of the synthetic examples: there are none")
        return
    m = nn.train(ex, enc, real_tr, None, device, epochs=20, seed=7, log=lambda *a: None)
    pr = nn.predict(m, enc, syn, device)
    by_file = {}
    for k, i in enumerate(syn):
        f = ex[i]["source"]
        ok = pr[k].argmax() == y[i]
        agree = by_file.setdefault(f, [0, 0, []])
        agree[0] += 1
        agree[1] += int(ok)
        agree[2].append((float(pr[k][y[i]]), k, i))
    log("check of the synthetic examples (a network that saw only real folders):")
    for f, (n, ok, lst) in sorted(by_file.items()):
        log("  %-32s %4d lines, the network agrees with %3d (%.0f%%)" % (f, n, ok, 100.0 * ok / n))
        lst.sort()
        for p, k, i in lst[:4]:
            e = ex[i]
            log("    lowest: %.2f %s -> %s  %s" % (p, "/".join(e["segs"][-3:]), CLASSES[int(pr[k].argmax())],
                                                ", ".join(e["files"][:4])))


def fold_of(app, k=4):
    import zlib
    return zlib.crc32(("fold" + app).encode()) % k


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--check-synthetic", action="store_true")
    ap.add_argument("--epochs", type=int, default=30)
    args = ap.parse_args()
    device = "cuda" if torch.cuda.is_available() else "cpu"
    log("device:", device, torch.cuda.get_device_name(0) if device == "cuda" else "")
    random.seed(1)
    np.random.seed(1)
    ex = labels.load()
    log(len(ex), "examples (%d real, %d synthetic)" % (sum(e["real"] for e in ex), sum(not e["real"] for e in ex)))
    log(labels.summary(ex))
    y = np.array([CLASSES.index(e["cls"]) for e in ex])
    enc = nn.Encoded(ex)
    check_synthetic(ex, enc, y, device)
    if args.check_synthetic:
        return
    tr = np.array([i for i, e in enumerate(ex) if e["split"] == "train"])
    va = np.array([i for i, e in enumerate(ex) if e["split"] == "val"])
    te = np.array([i for i, e in enumerate(ex) if e["split"] == "test"])

    # The network outputs for the tree rows of the train part come from networks that did not see the app
    # (4 folds by app), so the trees do not learn a too good network.
    probs = np.zeros((len(ex), len(CLASSES)), dtype=np.float32)
    real_tr = np.array([i for i in tr if ex[i]["real"]])
    for k in range(4):
        hold = np.array([i for i in tr if fold_of(ex[i]["app"]) == k])
        keep = np.array([i for i in tr if fold_of(ex[i]["app"]) != k])
        m = nn.train(ex, enc, keep, None, device, epochs=args.epochs, seed=10 + k, log=lambda *a: None)
        hold_real = np.array([i for i in hold if ex[i]["real"]])
        if len(hold_real):
            probs[hold_real] = nn.predict(m, enc, hold_real, device)
        log("fold %d done (%d held out)" % (k, len(hold)))

    log("final network:")
    net = nn.train(ex, enc, tr, va, device, epochs=args.epochs, seed=1, log=log)
    model_id = "nn-" + datetime.date.today().strftime("%Y%m%d")
    os.makedirs(MODEL_DIR, exist_ok=True)
    scale, q = export.write_nn(os.path.join(MODEL_DIR, "names.rvnn"), model_id, net)
    netq = export.dequantized(net, scale, q)
    pv = nn.predict(netq, enc, va, "cpu")
    pt = nn.predict(netq, enc, te, "cpu")
    pt_f = nn.predict(net, enc, te, device)
    probs[va], probs[te] = pv, pt
    log("")
    report_net("test part, float weights", pt_f, y[te])
    bad = report_net("test part, 8-bit weights (the exported file)", pt, y[te])
    for os_name in ("windows", "darwin", "linux"):
        sel = np.array([k for k, i in enumerate(te) if ex[i]["os"] == os_name])
        if len(sel):
            n, b, w, _ = target(pt[sel], y[te][sel])
            log("  %s: %d test examples, user_work %d, over 0.9: %d (highest %.3f)" % (os_name, len(sel), n, b, w))
    cache_te = te[y[te] == CLASSES.index("cache")]
    pc = pt[y[te] == CLASSES.index("cache")]
    log("  cache test examples that the network puts in another class:")
    import collections
    miss = collections.Counter()
    for k, i in enumerate(cache_te):
        if pc[k].argmax() != CLASSES.index("cache"):
            miss[(ex[i]["app"], ex[i]["source"], CLASSES[int(pc[k].argmax())])] += 1
    for (app, src, got), n in miss.most_common(10):
        log("    %4d %s (%s) -> %s" % (n, app, src, got))
    _, _, _, worst = target(pt, y[te])
    uw_idx = te[y[te] == UW]
    order = np.argsort(-worst)[:8]
    log("  the user_work test examples with the highest cache/build/log/temp probability:")
    for k in order:
        e = ex[uw_idx[k]]
        log("    %.3f %s (%s) %s" % (worst[k], "/".join(e["segs"][-3:]), e["source"], ", ".join(e["files"][:3])))

    # The tree models.
    rng = np.random.default_rng(3)
    real = lambda idx: [i for i in idx if ex[i]["real"]]
    trr, var, ter = real(tr), real(va), real(te)
    Xt, yst, ywt, wt, _, _ = gb.build_rows([ex[i] for i in trr], probs[trr], rng)
    Xv, ysv, ywv, _, _, _ = gb.build_rows([ex[i] for i in var], probs[var], rng)
    Xe, yse, ywe, _, se, bwe = gb.build_rows([ex[i] for i in ter], probs[ter], np.random.default_rng(4))
    log("")
    log("tree rows: train %d, val %d, test %d" % (len(Xt), len(Xv), len(Xe)))
    # The safe model never sees the feedback: its 8 feedback columns are 0. The want model sees them, with
    # monotone constraints (keep lowers, clean raises).
    bs = gb.fit(gb.without_feedback(Xt), yst, wt, gb.without_feedback(Xv), ysv, "binary")
    bw = gb.fit(Xt, ywt, wt, Xv, ywv, "cross_entropy", monotone=gb.want_constraints())
    ts, tw = gb.trees_of(bs), gb.trees_of(bw)
    Xv0, Xe0 = gb.without_feedback(Xv), gb.without_feedback(Xe)
    mv = np.array([gb.margin(ts, x) for x in Xv0])
    a, b = gb.platt(mv, ysv)
    log("score_safe: %d trees, score_want: %d trees, calibration a=%.4f b=%.4f" % (len(ts), len(tw), a, b))
    me = np.array([gb.margin(ts, x) for x in Xe0])
    ps = 1 / (1 + np.exp(-(a * me + b)))
    log("test part, score_safe: log loss %.4f, accuracy at 0.5 %.3f" % (
        float(-np.mean(yse * np.log(ps + 1e-12) + (1 - yse) * np.log(1 - ps + 1e-12))), float(np.mean((ps >= 0.5) == yse))))
    flagged_safe = (Xe[:, gb.FEATURES.index("source_safe")] == 1) & (yse == 1)
    log("  rows of safe rules and detectors with score_safe < 0.5 (model_doubt): %d of %d" % (
        int(np.sum(ps[flagged_safe] < 0.5)), int(flagged_safe.sum())))
    import glob as _g
    import yaml
    pkg = set()
    for f in _g.glob(os.path.join(ROOT, "internal", "rules", "pack", "*.yaml")):
        for d in yaml.safe_load_all(open(f, encoding="utf-8")):
            for r in (d or {}).get("rules", []) if isinstance(d, dict) else []:
                if r.get("packages"):
                    pkg.add(r["id"])
    is_pkg = np.array([se[r] >= 0 and ex[ter[se[r]]].get("rule_id", "") in pkg for r in range(len(Xe))])
    # Only the folders that a rule or a detector names are candidates (not the folders below them).
    flagged_safe &= np.array([se[r] >= 0 and ex[ter[se[r]]]["top"] and not ex[ter[se[r]]]["source"].startswith("pair")
                              for r in range(len(Xe))])
    log("  the same without the rules with packages: true (gate 2 does not apply to them): %d of %d" % (
        int(np.sum(ps[flagged_safe & ~is_pkg] < 0.5)), int(np.sum(flagged_safe & ~is_pkg))))
    for r in np.where(flagged_safe & ~is_pkg & (ps < 0.5))[0][:10]:
        e = ex[ter[se[r]]]
        log("    doubt %.2f %s [%s] p=%s" % (ps[r], "/".join(e["segs"][-4:]), e["cls"],
                                         CLASSES[int(np.argmax(Xe[r, :9]))]))
    uwrow = Xe[:, gb.FEATURES.index("p_user_work")] >= 0
    notsafe = yse == 0
    log("  rows that are not removable with score_safe >= 0.5: %d of %d" % (int(np.sum(ps[notsafe] >= 0.5)), int(notsafe.sum())))
    mw = np.array([gb.margin(tw, x) for x in Xe])
    pw = 1 / (1 + np.exp(-mw))
    log("test part, score_want: mean absolute difference from the simulated preference %.4f" % float(np.mean(np.abs(pw - ywe))))
    check_feedback(ts, tw, a, b, Xe, bwe, pw, ps)
    gb_id = "gb-" + datetime.date.today().strftime("%Y%m%d")
    export.write_gb(os.path.join(MODEL_DIR, "trees.rvgb"), gb_id, gb.FEATURES,
                    [("safe", a, b, ts), ("want", 1.0, 0.0, tw)])
    write_parity(ex, netq, ts, tw, a, b, rng)
    log("wrote", MODEL_DIR, "and", PARITY)
    with open(os.path.join(labels.DATA, "report.txt"), "w", encoding="utf-8") as f:
        f.write("\n".join(out_lines) + "\n")
    if bad:
        log("THE TARGET OF SECTION 9.4 FAILED")
        sys.exit(2)


def check_feedback(ts, tw, a, b, Xe, base, pw, ps):
    """The three checks of the feedback inputs (step 7): (a) with no feedback score_want stays near the table
    target of step 6; (b) more clean counts never lower score_want and more keep counts never raise it; (c) the
    safe model does not change with the feedback columns."""
    fbcols = slice(len(gb.FEATURES) - gb.N_FB, None)
    nofb = ~np.any(Xe[:, fbcols] > 0, axis=1)
    log("check (a): %d test rows with no feedback: mean score_want %.4f, mean table target %.4f, mean absolute difference %.4f" % (
        int(nofb.sum()), float(pw[nofb].mean()), float(base[nofb].mean()), float(np.mean(np.abs(pw[nofb] - base[nofb])))))
    rng = np.random.default_rng(11)
    idx = rng.choice(len(Xe), size=min(300, len(Xe)), replace=False)
    n_fb = len(gb.FEATURES) - gb.N_FB
    viol, tested = 0, 0
    for i in idx:
        for k in range(4):
            for n in (1, 5, 30, 200):
                x0 = Xe[i].copy()
                for d, sign in ((1, 1), (0, -1)):  # d=1 clean (raises), d=0 keep (lowers)
                    j = n_fb + 2 * k + d
                    x1 = x0.copy()
                    x1[j] += n
                    m0, m1 = gb.margin(tw, x0), gb.margin(tw, x1)
                    tested += 1
                    if sign * (m1 - m0) < -1e-12:
                        viol += 1
    log("check (b): %d monotone tests (counts added to %d rows), %d violations" % (tested, len(idx), viol))
    diff = 0.0
    for i in idx:
        x1 = Xe[i].copy()
        x1[n_fb:] = rng.integers(0, 60, size=gb.N_FB)
        diff = max(diff, abs(gb.margin(ts, x1) - gb.margin(ts, gb.without_feedback(Xe[i:i + 1])[0])))
    uses = any(f >= n_fb for feat, *_ in ts for f in feat)
    log("check (c): safe model: largest margin change with random feedback counts %.3g, trees that split on a feedback feature: %s" % (
        diff, "yes (the program ignores them)" if uses else "none"))
    if viol:
        log("THE MONOTONE CHECK FAILED")


def write_parity(ex, netq, ts, tw, a, b, rng):
    """200 examples for the Go parity test. Only synthetic examples and made names: no name of the PC of the
    owner goes in git."""
    syn = [e for e in ex if not e["real"]]
    random.Random(5).shuffle(syn)
    cases = syn[:190]
    made = [
        (["~", "AppData", "Local", "{3F2504E0-4F89-11D3-9A0C-0305E82C3301}", "Cache"], ["f_0001a2", "index", "data_0"]),
        (["C:", "Program Files", "Ünïcödé App", "日本語"], ["ファイル.txt", "ΣΑΣ.dat", "İstanbul.log", "ß.bin"]),
        (["~", ".cache", "deadbeef01234567abcdef"], ["a1b2c3d4e5f6a7b8.tmp", "12345678", "x"]),
        (["~"], []),
        (["/", "x"], ["", ".", "..", "a.", ".gitignore", "README.MD", "archive.tar.gz", "noext"]),
        (["~", "Documents", "Projects", "app", "src", "cache"], ["lru.rs", "mod.rs", "store.rs", "Cargo.toml"]),
        (["~", "Library", "Caches", "com.apple.Safari", "WebKitCache", "Version 16", "Blobs", "x", "y"],
         ["%s" % ("a" * 100), "😀.png", "tab\tname", "space name .txt"]),
        (["~", "x"], ["n%04d.dat" % i for i in range(40)]),
        (["~", "y"], ["1234", "123", "12345", "abc1234def", "0123456789abcdef0123", "ABCDEF12"]),
        (["~", "z"], ["{01234567-89ab-cdef-0123-456789abcdef}x", "01234567-89ab-cdef-0123-456789abcdefa"]),
    ]
    all_cases = [(e["segs"], e["files"]) for e in cases] + made
    enc = nn.Encoded([dict(segs=s, files=f) for s, f in all_cases])
    probs = nn.predict(netq, enc, np.arange(len(all_cases)), "cpu")
    out = {"tokens": [], "cases": []}
    names = set()
    for s, f in all_cases:
        names.update(s)
        names.update(f)
    for n in sorted(names)[:400]:
        out["tokens"].append({"name": n, "norm": tokens.normalize(n), "tri": tokens.trigrams(n)})
    for k, (s, f) in enumerate(all_cases):
        size = int(rng.integers(0, 50_000_000_000))
        nf = int(rng.integers(0, 200_000))
        days = float(rng.choice([-1.0, float(rng.integers(0, 4000)) + 0.5]))
        ext = [int(rng.integers(0, nf + 1) // 9) for _ in gb.GROUPS]
        flags = [bool(rng.integers(0, 2)) for _ in range(4)]
        # Half of the cases have feedback counts: pairs (keep, clean) for rule, app, category, parent.
        fb = [[int(rng.integers(0, 40)), int(rng.integers(0, 40))] for _ in range(4)] if k % 2 else [[0, 0]] * 4
        if k % 10 == 1:
            fb[0] = [1500, 3]  # a count over the cap
        flat = [v for pair in fb for v in pair]
        x = gb.features(probs[k], size, nf, days, len(s), ext, *flags, fb=flat)
        xs = gb.features(probs[k], size, nf, days, len(s), ext, *flags)  # the safe model: all feedback 0
        ms, mw = gb.margin(ts, xs), gb.margin(tw, x)
        c, bias = gb.contributions(ts, xs)
        out["cases"].append({
            "segs": s, "files": f, "shapes": tokens.shapes(s, f[:tokens.SAMPLE]), "probs": probs[k].tolist(),
            "size": size, "n_files": nf, "days": days, "ext": ext, "flags": flags, "fb": fb, "x": x,
            "safe": 1 / (1 + math.exp(-(a * ms + b))), "want": 1 / (1 + math.exp(-mw)),
            "margin_safe": ms, "contrib": c.tolist(), "bias": bias})
    os.makedirs(os.path.dirname(PARITY), exist_ok=True)
    with open(PARITY, "w", encoding="utf-8") as fh:
        json.dump(out, fh, ensure_ascii=False, indent=0)


if __name__ == "__main__":
    main()
