# Training of the models

This folder trains the two models of Ravager (`DESIGN.md` section 9). It is not part of the program.

Requirements: Python 3.12, PyTorch with CUDA (a CPU also works, but it is slow), LightGBM, NumPy and PyYAML.

## The data

All data is in `train/data/`. Git ignores this folder, because it has the folder names of the owner. Never
copy it off the PC.

1. Write the names of a scan. `namedump` only reads:

   ```powershell
   go build -o bin/namedump.exe ./tools/namedump
   bin\namedump.exe -out train\data\dump-windows.jsonl
   ```

   On the macOS and Linux VMs, build `GOOS=darwin` or `GOOS=linux` binaries, run them there with `-roots`, and
   copy the file to `train/data/dump-darwin.jsonl` or `train/data/dump-linux.jsonl`.
2. Optional: `train/data/synthetic/<class>.jsonl` (one folder on each line: `path`, `files`) and
   `train/data/owner_decisions.tsv` (a path pattern and a class on each line).

## The training

```powershell
$env:PYTHONIOENCODING = "utf-8"
python train/train.py
go test ./internal/rank
```

`train.py` writes `internal/rank/model/names.rvnn`, `internal/rank/model/trees.rvgb`,
`internal/rank/testdata/parity.json` and the report `train/data/report.txt`. It stops with exit code 2 when a
`user_work` example of the test part gets a cache, build, log or temp probability of 0.9 or more. Then do not
commit the model files. `--check-synthetic` only checks the synthetic folders. `--epochs` sets the number of
epochs of the network (30).

The parity file has only made names: the synthetic folders and 10 edge cases. The Go test
(`internal/rank/parity_test.go`) must pass after each training.

## Publish new models

1. Upload `names.rvnn` and `trees.rvgb` to https://huggingface.co/Cool2009/ravager-models. Correct the numbers in its
   model card. Do not upload `train/data/`, because it has the folder names of the owner.
2. Put the new revision and the SHA-256 of both files in `tools/getmodels/models.json`.
3. Run `go run ./tools/getmodels --check`.

## The feedback inputs of the trees (step 7)

The tree models have 8 more inputs at the end of `FEATURES` (`gb.py`): `fb_<key>_keep` and `fb_<key>_clean` for the
keys rule, app, category and parent folder (each count is capped at 1000). No real feedback exists yet, so
`gb.simulate_feedback` makes it: a true preference for each row, and counts that follow it (half of the rows have
no feedback; a row without a rule has no rule counts). The target of `score_want` is the true preference. The
`score_want` trees use LightGBM monotone constraints: a keep count can only lower the score, and a clean count
can only raise it. The `score_safe` trees train with the 8 columns at 0, and `rank.Rank` gives them 0 too, so
feedback never changes `score_safe`, gate 2 or the reasons. `train.py` writes three checks in the report: (a) the
mean `score_want` of the rows with no feedback against the table target, (b) the monotone test, (c) the safe
model with changed feedback columns. The parity file has feedback counts for half of the cases.
