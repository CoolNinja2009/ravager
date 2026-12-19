"""The name network of DESIGN.md section 9.1, in PyTorch.

An embedding table of 4,096 x 32. A name vector is the mean of the vectors of its trigrams. The path vector is the
weighted mean of the vectors of the last 6 segments (a learned weight for each position, normalised over the
segments that exist). The content vector is the mean of the vectors of the file names. Then 76 -> 64 -> 32 (ReLU)
-> 9 classes. internal/rank/nn.go has the same computation in Go.
"""
import numpy as np
import torch
import torch.nn as tnn
import torch.nn.functional as F

from tokens import BUCKETS, CLASSES, DIM, SAMPLE, SEGMENTS, SHAPES, inputs

NAMES = SEGMENTS + SAMPLE
REMOVABLE = [CLASSES.index(c) for c in ("cache", "build", "log", "temp")]
H1, H2 = 64, 32


class NameNet(tnn.Module):
    def __init__(self):
        super().__init__()
        self.emb = tnn.EmbeddingBag(BUCKETS, DIM, mode="sum")
        self.pos = tnn.Parameter(torch.zeros(SEGMENTS))
        self.l1 = tnn.Linear(2 * DIM + SHAPES, H1)
        self.l2 = tnn.Linear(H1, H2)
        self.l3 = tnn.Linear(H2, len(CLASSES))
        tnn.init.normal_(self.emb.weight, std=0.1)

    def forward(self, tok, offsets, counts, shapes):
        # tok: all trigram buckets of the batch; offsets: the start of each of the B*NAMES names; counts: the
        # number of trigrams of each name (0 for a name that does not exist).
        b = shapes.shape[0]
        sums = self.emb(tok, offsets).view(b, NAMES, DIM)
        cnt = counts.view(b, NAMES).float()
        vec = sums / cnt.clamp(min=1).unsqueeze(-1)
        present = (cnt > 0).float()
        seg, segp = vec[:, :SEGMENTS], present[:, :SEGMENTS]
        w = torch.exp(self.pos).unsqueeze(0) * segp
        w = w / w.sum(1, keepdim=True).clamp(min=1e-12)
        path = (seg * w.unsqueeze(-1)).sum(1)
        fil, filp = vec[:, SEGMENTS:], present[:, SEGMENTS:]
        content = (fil * filp.unsqueeze(-1)).sum(1) / filp.sum(1, keepdim=True).clamp(min=1)
        x = torch.cat([path, content, shapes], 1)
        x = F.relu(self.l1(x))
        x = F.relu(self.l2(x))
        return self.l3(x)


class Encoded:
    """The tokenised inputs of a list of examples, in flat arrays."""

    def __init__(self, examples):
        n = len(examples)
        self.lens = np.zeros((n, NAMES), dtype=np.int64)
        self.shapes = np.zeros((n, SHAPES), dtype=np.float32)
        toks = []
        self.start = np.zeros(n + 1, dtype=np.int64)
        pos = 0
        for i, e in enumerate(examples):
            segs, files, sh = inputs(e["segs"], e["files"])
            names = segs + [[]] * (SEGMENTS - len(segs)) + files + [[]] * (SAMPLE - len(files))
            for k, t in enumerate(names):
                self.lens[i, k] = len(t)
                toks.extend(t)
                pos += len(t)
            self.start[i + 1] = pos
            self.shapes[i] = sh
        self.toks = np.asarray(toks, dtype=np.int64)

    def batch(self, idx, device, drop_files=None):
        """The tensors of the examples idx. drop_files, when given, is a boolean array (len(idx), SAMPLE): True
        removes that file name (data augmentation)."""
        parts, lens = [], []
        for j, i in enumerate(idx):
            t = self.toks[self.start[i]:self.start[i + 1]]
            ln = self.lens[i].copy()
            if drop_files is not None:
                keep = np.ones(len(t), dtype=bool)
                off = int(ln[:SEGMENTS].sum())
                for k in range(SAMPLE):
                    lk = ln[SEGMENTS + k]
                    if drop_files[j, k] and lk:
                        keep[off:off + lk] = False
                        ln[SEGMENTS + k] = 0
                    off += lk
                t = t[keep]
            parts.append(t)
            lens.append(ln)
        lens = np.stack(lens).reshape(-1)
        offsets = np.concatenate([[0], np.cumsum(lens)[:-1]])
        tok = np.concatenate(parts) if parts else np.zeros(0, dtype=np.int64)
        return (torch.from_numpy(tok).to(device), torch.from_numpy(offsets).to(device),
                torch.from_numpy(lens).to(device), torch.from_numpy(self.shapes[idx]).to(device))


def train(examples, enc, idx_train, idx_val, device, epochs=30, seed=0, log=print):
    torch.manual_seed(seed)
    rng = np.random.default_rng(seed)
    y = np.array([CLASSES.index(e["cls"]) for e in examples])
    # Weights: each class has the same total weight, and one app gives at most a small part of its class.
    apps = np.array([e["app"] for e in examples])
    w = np.zeros(len(examples))
    tr = np.asarray(idx_train)
    cls_count = np.bincount(y[tr], minlength=len(CLASSES)).astype(float)
    app_count = {}
    for i in tr:
        app_count[apps[i]] = app_count.get(apps[i], 0) + 1
    cap = 150
    for i in tr:
        w[i] = (1.0 / max(cls_count[y[i]], 1)) * min(1.0, cap / app_count[apps[i]])
    # A synthetic example counts three times: there are few of them, and they cover names that the PCs lack.
    w[tr[np.array([not examples[i]["real"] for i in tr])]] *= 3.0
    # The class user_work counts two times: the target of section 9.4 is about it.
    w[tr[y[tr] == CLASSES.index("user_work")]] *= 2.0
    p = w[tr] / w[tr].sum()
    model = NameNet().to(device)
    opt = torch.optim.AdamW(model.parameters(), lr=3e-3, weight_decay=1e-4)
    steps = max(1, len(tr) // 256)
    sched = torch.optim.lr_scheduler.OneCycleLR(opt, max_lr=3e-3, total_steps=epochs * steps)
    for ep in range(epochs):
        model.train()
        total = 0.0
        for _ in range(steps):
            idx = rng.choice(tr, size=256, p=p)
            drop = rng.random((256, SAMPLE)) < np.where(rng.random((256, 1)) < 0.3, 0.6, 0.0)
            tok, off, cnt, sh = enc.batch(idx, device, drop)
            logits = model(tok, off, cnt, sh)
            yt = torch.from_numpy(y[idx]).to(device)
            loss = F.cross_entropy(logits, yt, label_smoothing=0.05)
            # The penalty of section 9.4: a user_work example must not look removable.
            uw = yt == CLASSES.index("user_work")
            if uw.any():
                pr = F.softmax(logits[uw], 1)[:, REMOVABLE].sum(1)
                loss = loss + 2.0 * (F.relu(pr - 0.5) ** 2).mean() * uw.float().mean()
            opt.zero_grad()
            loss.backward()
            opt.step()
            sched.step()
            total += loss.item()
        if idx_val is not None and len(idx_val) and (ep % 5 == 4 or ep == epochs - 1):
            acc = accuracy(model, enc, y, idx_val, device)
            log("epoch %2d loss %.4f val balanced accuracy %.3f" % (ep + 1, total / steps, acc))
    return model


@torch.no_grad()
def predict(model, enc, idx, device, bs=2048):
    model.eval()
    out = []
    idx = np.asarray(idx)
    for s in range(0, len(idx), bs):
        tok, off, cnt, sh = enc.batch(idx[s:s + bs], device)
        out.append(F.softmax(model(tok, off, cnt, sh), 1).cpu().numpy())
    return np.concatenate(out) if out else np.zeros((0, len(CLASSES)))


def accuracy(model, enc, y, idx, device):
    pr = predict(model, enc, idx, device).argmax(1)
    yy = y[np.asarray(idx)]
    accs = [np.mean(pr[yy == c] == c) for c in range(len(CLASSES)) if np.any(yy == c)]
    return float(np.mean(accs))
