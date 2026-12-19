"""The export of the models (DESIGN.md sections 9.1 and 9.2). All numbers are little-endian.

RVNN1:
  8 bytes "RVNN1\\0\\0\\0", u32 version (1), u16 length + UTF-8 id,
  u32 buckets, dim, segments, sample, shapes, hidden1, hidden2, classes,
  f32 scale[buckets], i8 emb[buckets*dim] (row = scale * int8),
  f32 pos[segments], f32 w1[hidden1*(2*dim+shapes)], b1[hidden1], w2[hidden2*hidden1], b2[hidden2],
  w3[classes*hidden2], b3[classes]  (a weight matrix is row-major: out x in).

RVGB1:
  8 bytes "RVGB1\\0\\0\\0", u32 version (1), u16 length + UTF-8 id,
  u32 features, then for each feature u16 length + UTF-8 name,
  u32 models, then for each model: u16 length + name, f64 a, f64 b (the calibration sigmoid(a*m+b)),
  u32 trees, then for each tree: u32 nodes, i32 feature[nodes] (-1: leaf), f64 threshold[nodes],
  i32 left[nodes], i32 right[nodes], f64 value[nodes].
  A node goes left when x[feature] <= threshold.
"""
import struct

import numpy as np

from tokens import BUCKETS, CLASSES, DIM, SAMPLE, SEGMENTS, SHAPES


def _str(s):
    b = s.encode("utf-8")
    return struct.pack("<H", len(b)) + b


def quantize(emb):
    scale = np.abs(emb).max(1) / 127.0
    q = np.zeros_like(emb, dtype=np.int8)
    nz = scale > 0
    q[nz] = np.clip(np.round(emb[nz] / scale[nz, None]), -127, 127).astype(np.int8)
    return scale.astype(np.float32), q


def write_nn(path, model_id, model):
    sd = {k: v.detach().cpu().numpy().astype(np.float32) for k, v in model.state_dict().items()}
    scale, q = quantize(sd["emb.weight"])
    h1, h2 = sd["l1.weight"].shape[0], sd["l2.weight"].shape[0]
    with open(path, "wb") as f:
        f.write(b"RVNN1\0\0\0" + struct.pack("<I", 1) + _str(model_id))
        f.write(struct.pack("<8I", BUCKETS, DIM, SEGMENTS, SAMPLE, SHAPES, h1, h2, len(CLASSES)))
        f.write(scale.astype("<f4").tobytes())
        f.write(q.tobytes())
        for k in ["pos", "l1.weight", "l1.bias", "l2.weight", "l2.bias", "l3.weight", "l3.bias"]:
            f.write(sd[k].astype("<f4").tobytes())
    return scale, q


def dequantized(model, scale, q):
    """A copy of the model with the embedding table as the file has it."""
    import copy

    import torch
    m = copy.deepcopy(model).cpu()
    with torch.no_grad():
        m.emb.weight.copy_(torch.from_numpy(q.astype(np.float32) * scale[:, None]))
    return m


def write_gb(path, model_id, feature_names, models):
    """models: list of (name, a, b, trees) with trees from gb.trees_of."""
    with open(path, "wb") as f:
        f.write(b"RVGB1\0\0\0" + struct.pack("<I", 1) + _str(model_id))
        f.write(struct.pack("<I", len(feature_names)))
        for n in feature_names:
            f.write(_str(n))
        f.write(struct.pack("<I", len(models)))
        for name, a, b, trees in models:
            f.write(_str(name) + struct.pack("<dd", a, b) + struct.pack("<I", len(trees)))
            for feat, thr, left, right, val in trees:
                n = len(feat)
                f.write(struct.pack("<I", n))
                f.write(np.asarray(feat, dtype="<i4").tobytes())
                f.write(np.asarray(thr, dtype="<f8").tobytes())
                f.write(np.asarray(left, dtype="<i4").tobytes())
                f.write(np.asarray(right, dtype="<i4").tobytes())
                f.write(np.asarray(val, dtype="<f8").tobytes())
