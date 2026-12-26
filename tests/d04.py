"""Run only against a trusted local checkout. No Grid documents are executed."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile

base = "71752d3123053d76742739b935d0e42fffcc9c56"
with tempfile.TemporaryDirectory() as folder:
    root = Path(folder)
    archive = subprocess.check_output(["git", "-C", sys.argv[1], "archive", base])
    subprocess.run(["tar", "-x", "-C", folder], input=archive, check=True)
    with (root / "Cargo.toml").open("a") as f:
        for name in ("nexus-workflow", "nexus-core", "nexus-capability"):
            f.write(f'\n[dev-dependencies.{name}]\npath = "crates/{name}"\n')
    with (root / "src/composition.rs").open("a") as f:
        f.write('\n#[cfg(test)] mod d04;\n')
    (root / "src/composition/d04.rs").write_bytes(Path(__file__).with_suffix(".rs").read_bytes())
    result = subprocess.run(["cargo", "test", "--offline", "--bin", "wex-nexus", "composition::d04::"],
                   cwd=root, check=False, stdout=subprocess.PIPE, text=True, env={**os.environ, "CARGO_TARGET_DIR":
                       os.environ.get("CARGO_TARGET_DIR", str(root / "target"))})
    print(result.stdout)
    result.check_returncode()
    if "test result: ok. 8 passed;" not in result.stdout:
        raise SystemExit("Expected eight D-04 tests")
