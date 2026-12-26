"""Use only an isolated Git repository and synthetic files."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile

tool = Path(__file__).resolve().parents[1] / "tools/audit.py"
with tempfile.TemporaryDirectory() as temp:
    root = Path(temp)
    def git(*args):
        return subprocess.check_output(["git", "-C", root, *args], text=True).strip()

    def audit(expected, *args):
        file = root / "blueprint.json"
        file.write_text(json.dumps(data), encoding="utf8")
        r = subprocess.run([sys.executable, tool, file, "--repo", root, *args],
                           text=True, capture_output=True)
        assert r.returncode == expected, r
        return json.loads(r.stdout)

    git("init", "-q")
    git("config","user.name","Grid Test")
    git("config","user.email","test@example.invalid")
    code = root / "核心.rs"
    code.write_text("first")
    git("add",".")
    git("commit","-qm","first")
    base = git("rev-parse","HEAD")
    data = json.loads(tool.parents[1].joinpath("examples/nexus.json").read_text(encoding="utf8"))
    for item in data["cells"]:
        item.pop("paths", None)
    cell = data["cells"][4]
    cell["paths"] = ["核心.rs"]
    assert audit(0)["checked"] == 1
    assert len(audit(0)["unmapped"]) == 5
    code.write_text("second")
    assert audit(0,"--base",base)["issues"] == []
    git("commit","-qam","second")
    result = audit(1,"--base",base)
    assert result["issues"][0]["reason"] == "changed"
    assert result["affected"] == ["C-02","D-02","D-03","E-01"]
    cell["paths"] = ["missing"]
    assert audit(1)["issues"][0]["reason"] == "missing"
    cell["paths"] = ["../outside"]
    assert audit(2)["error"]
    cell["paths"] = ["核心.rs"]
    assert audit(2,"--base","deadbeef")["error"]
    data["links"][0]["to"]="unknown"
    assert audit(2)["error"]
