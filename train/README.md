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
