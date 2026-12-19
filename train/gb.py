"""The tree models of DESIGN.md section 9.2 (LightGBM): score_safe and score_want.

internal/rank/features.go builds the same feature vector in Go, and internal/rank/gb.go evaluates the trees.
"""
import math

import lightgbm as lgb
import numpy as np

from tokens import CLASSES

GROUPS = ["other", "image", "video", "audio", "doc", "archive", "code", "exe", "vmdisk"]  # scan.GroupNames
FEATURES = (["p_" + c for c in CLASSES] +
            ["log_size", "log_files", "log_mean_file", "days_write", "depth"] +
            ["ext_" + g for g in GROUPS] +
            ["rule", "regenerable", "detector", "source_safe"] +
            ["fb_" + k + "_" + d for k in ("rule", "app", "cat", "parent") for d in ("keep", "clean")])
N_FB = 8  # the feedback inputs are the last 8 features: for each of rule, app, category, parent: keep, clean
FB_CAP = 1000.0
FB_LAM = (0.8, 0.7, 0.5, 0.9)  # how much the keys rule, app, category and parent say of the true preference
FB_K = 4.0  # the Beta concentration of the true preference
REMOVABLE = {"cache", "build", "log", "temp"}


def features(probs, size, n_files, days, depth, ext, rule, regen, det, source_safe, fb=None):
    """One feature vector. days is -1 when the time of the newest write is not known. fb is the 8 feedback counts
    (rule keep, rule clean, app keep, ...); None means 8 zeros."""
    f = list(map(float, probs))
    f.append(math.log10(size + 1.0))
    f.append(math.log10(n_files + 1.0))
    f.append(math.log10(size / max(n_files, 1) + 1.0))
    f.append(min(float(days), 3650.0) if days >= 0 else -1.0)
    f.append(float(min(depth, 64)))
    for g in range(len(GROUPS)):
        f.append(ext[g] / n_files if n_files > 0 else 0.0)
    f += [1.0 if rule else 0.0, 1.0 if regen else 0.0, 1.0 if det else 0.0, 1.0 if source_safe else 0.0]
    f += [min(float(c), FB_CAP) for c in (fb if fb is not None else [0] * N_FB)]
    return f


def table_want(size, days):
    """score_want of the fixed table (internal/rank/table.go), without the rounding."""
    size_part = 0.0 if size <= 0 else min(1.0, math.log10(size / (1 << 20) + 1) / math.log10(1025))
    age_part = min(1.0, max(0.0, days) / 180.0)
    return min(1.0, 0.1 + 0.5 * size_part + 0.4 * age_part)


def simulate_feedback(base, has_rule, rng):
    """The simulated feedback of one row (DESIGN.md section 9.6). base is the mean preference of the row. Returns
    the true preference pi (the target of score_want) and the 8 counts. 50 percent of the rows have no feedback. A
    row without a rule has no rule counts."""
    b = min(max(base, 0.02), 0.98)
    pi = float(rng.beta(b * FB_K, (1.0 - b) * FB_K))
    fb = [0] * N_FB
    if rng.random() < 0.5:
        return pi, fb
    for k, lam in enumerate(FB_LAM):
        if k == 0 and not has_rule:
            continue
        n = int(rng.poisson(1.5)) if rng.random() < 0.9 else int(rng.integers(5, 51))
        pk = lam * pi + (1.0 - lam) * float(rng.random())
        clean = int(rng.binomial(n, min(max(pk, 0.0), 1.0)))
        fb[2 * k], fb[2 * k + 1] = n - clean, clean
    return pi, fb


def build_rows(examples, probs, rng, mix=0.15):
    """The rows of the tree models. Each real example gives two rows: one with the flags of its rule or detector,
    and one without them (the view of a folder that only the network found). Some rows with flags get the
    network output of a user_work example: such a row has the label "not safe", so a
    rule folder whose names look like user work gets a low score_safe. Each row also gets simulated feedback counts
    (simulate_feedback). The sixth result is the table score_want of each row (the mean of the target)."""
    X, ys, yw, w, src, base_w = [], [], [], [], [], []
    uw = [i for i, e in enumerate(examples) if e["cls"] == "user_work"]
    for i, e in enumerate(examples):
        safe = 1.0 if e["cls"] in REMOVABLE else 0.0
        days = e["days"]
        want = table_want(e["size"], max(days, 0.0)) * (1.0 if safe else 0.2)
        flagged = e["rule"] or e["det"]
        src_safe = e["rule_group"] == "safe" or e["det"]
        views = [(False, False, False, False)]
        if flagged:
            views.append((e["rule"], e["regen"] or e["det"], e["det"], src_safe))
        for v in views:
            pi, fb = simulate_feedback(want, v[0], rng)
            X.append(features(probs[i], e["size"], e["n_files"], days, e["depth"], e["ext"], *v, fb=fb))
            ys.append(safe)
            yw.append(pi)
            base_w.append(want)
            w.append(1.0)
            src.append(i)
        if flagged and uw and rng.random() < mix:
            j = uw[rng.integers(len(uw))]
            o = examples[j]
            base = table_want(e["size"], max(days, 0.0)) * 0.2
            pi, fb = simulate_feedback(base, e["rule"], rng)
            X.append(features(probs[j], e["size"], e["n_files"], days, e["depth"], e["ext"], e["rule"], e["regen"] or e["det"],
                              e["det"], src_safe, fb=fb))
            ys.append(0.0)
            yw.append(pi)
            base_w.append(base)
            w.append(1.0)
            src.append(-1 - j)  # a mixed row: -1 - the index of the user_work example
    return np.array(X, dtype=np.float64), np.array(ys), np.array(yw), np.array(w), np.array(src), np.array(base_w)


def without_feedback(X):
    """A copy of the rows with the 8 feedback columns set to 0 (the input of the safe model)."""
    Xs = np.array(X, copy=True)
    Xs[:, -N_FB:] = 0.0
    return Xs


def want_constraints():
    """LightGBM monotone constraints of score_want: a keep count can only lower it, a clean count can only raise it."""
    c = [0] * len(FEATURES)
    for k in range(4):
        c[len(FEATURES) - N_FB + 2 * k] = -1
        c[len(FEATURES) - N_FB + 2 * k + 1] = 1
    return c


PARAMS = dict(max_depth=6, num_leaves=48, learning_rate=0.08, min_data_in_leaf=30, feature_fraction=0.9,
              bagging_fraction=0.8, bagging_freq=1, lambda_l2=1.0, use_missing=False, verbose=-1, seed=1,
              deterministic=True, force_row_wise=True)


def fit(X, y, w, Xv, yv, objective, monotone=None):
    params = dict(PARAMS, objective=objective)
    if monotone is not None:
        params["monotone_constraints"] = monotone
    ds = lgb.Dataset(X, y, weight=w, free_raw_data=False)
    dv = lgb.Dataset(Xv, yv, reference=ds)
    return lgb.train(params, ds, num_boost_round=200, valid_sets=[dv],
                     callbacks=[lgb.early_stopping(25, verbose=False)])


def platt(margin, y, iters=200):
    """Fit a and b of sigmoid(a*m+b) by Newton steps on the log loss."""
    a, b = 1.0, 0.0
    m = np.asarray(margin, dtype=np.float64)
    y = np.asarray(y, dtype=np.float64)
    for _ in range(iters):
        p = 1 / (1 + np.exp(-(a * m + b)))
        g = np.array([np.sum((p - y) * m), np.sum(p - y)])
        s = p * (1 - p)
        H = np.array([[np.sum(s * m * m), np.sum(s * m)], [np.sum(s * m), np.sum(s)]]) + 1e-9 * np.eye(2)
        step = np.linalg.solve(H, g)
        a, b = a - step[0], b - step[1]
        if np.max(np.abs(step)) < 1e-10:
            break
    return float(a), float(b)


def trees_of(booster):
    """The trees as flat arrays: feature (-1 for a leaf), threshold, left, right, value (the leaf value, or the
    internal value of a split node for the Saabas reasons)."""
    out = []
    for t in booster.dump_model()["tree_info"]:
        feat, thr, left, right, val = [], [], [], [], []

        def add(node):
            i = len(feat)
            feat.append(-1)
            thr.append(0.0)
            left.append(-1)
            right.append(-1)
            val.append(0.0)
            if "leaf_value" in node:
                val[i] = node["leaf_value"]
                return i
            if node["decision_type"] != "<=":
                raise ValueError("decision type " + node["decision_type"])
            feat[i] = node["split_feature"]
            thr[i] = node["threshold"]
            val[i] = node["internal_value"]
            left[i] = add(node["left_child"])
            right[i] = add(node["right_child"])
            return i

        add(t["tree_structure"])
        out.append((feat, thr, left, right, val))
    return out


def margin(trees, x):
    m = 0.0
    for feat, thr, left, right, val in trees:
        i = 0
        while feat[i] >= 0:
            i = left[i] if x[feat[i]] <= thr[i] else right[i]
        m += val[i]
    return m


def contributions(trees, x):
    """The Saabas contribution of each feature to the margin, and the sum of the root values."""
    c = np.zeros(len(FEATURES))
    bias = 0.0
    for feat, thr, left, right, val in trees:
        i = 0
        bias += val[0]
        while feat[i] >= 0:
            j = left[i] if x[feat[i]] <= thr[i] else right[i]
            c[feat[i]] += val[j] - val[i]
            i = j
    return c, bias
