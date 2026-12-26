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
    # The tool must see code created outside the existing path map. Compare
    # arbitrary committed targets, including the pinned tree, without checkout.
    second = git("rev-parse","HEAD")
    source = dict(repository="example/Test", branch="prototype/test", commit=second)
    data.update(source=source, revision=12)
    extra = root / "new file.rs"
    extra.write_text("new")
    git("add",extra.name)
    git("commit","-qm","file outside the map")
    third = git("rev-parse","HEAD")
    result = audit(1)
    assert result["format"] == "wex-grid-audit/1"
    assert result["source"] == source and result["revision"] == 12
    assert result["base"] == second and result["head"] == third
    assert result["project"] == data["title"] and not result["issues"]
    assert result["unmappedChanges"] == [{"path":extra.name,"reason":"added"}]
    assert not result["affected"]
    assert audit(0, "--head",second)["head"] == second
    assert audit(0, "--head",second[:10])["unmappedChanges"] == []
    assert git("rev-parse","HEAD") == third
    source["commit"] = third
    extra.write_text("edited")
    git("commit","-qam","edit")
    assert audit(1)["unmappedChanges"][0]["reason"] == "changed"
    git("rm","-q",extra.name)
    git("commit","-qm","delete")
    assert audit(1)["unmappedChanges"] == [{"path":extra.name,"reason":"deleted"}]
    source["commit"] = second
    restored = audit(1)
    assert restored["head"] != second and not restored["unmappedChanges"] and not restored["issues"]
    for bad in ("HEAD", "main", "a"*41, "0000000", "../repo"):
        data["source"] = dict(source, commit=bad)
        assert audit(2)["error"]
    data["source"] = source
    assert audit(2,"--head","HEAD~1")["error"]
    assert audit(2,"--base",third)["error"]
    # A symlink at a mapped path cannot satisfy a regular-file contract.
    target = git("hash-object", "-w", code.name)
    git("update-index", "--add", "--cacheinfo", f"120000,{target},alias")
    git("commit", "-qm", "add symbolic link")
    cell["paths"] = ["alias"]
    symlinks = audit(1)
    assert symlinks["issues"] == [dict(id="G-01", path="alias", reason="missing")]
    assert symlinks["unmappedChanges"] == []
    cell["paths"] = ["核心.rs"]
    assert audit(1)["unmappedChanges"] == [dict(path="alias", reason="added")]
    data["links"][0]["to"]="unknown"
    assert audit(2)["error"]
