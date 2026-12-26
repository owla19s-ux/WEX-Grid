"""Read-only blueprint path audit against committed Git trees (Python 3.9+)."""
import argparse
import json
from pathlib import Path
import re
import subprocess
import sys


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], capture_output=True,
                          check=True, timeout=30).stdout


def snapshot(repo, ref):
    commit = git(repo, "rev-parse", "--verify", ref + "^{commit}").decode().strip()
    files = {}
    for row in git(repo, "ls-tree", "-rz", "--full-tree", commit).split(b"\0"):
        if not row:
            continue
        info, path = row.split(b"\t", 1)
        mode, _, oid = info.split()
        # Never follow symbolic links or descend into submodules.
        if mode in (b"100644", b"100755"):
            files[path.decode("utf-8", "surrogateescape")] = (mode, oid)
    return commit, files


def validate(data):
    if not isinstance(data, dict) or data.get("format") != "wex-grid/1":
        raise ValueError("expected a complete wex-grid/1 blueprint")
    cells, links = data.get("cells"), data.get("links")
    if not isinstance(cells, list) or len(cells) > 500 or not isinstance(links, list) or len(links) > 2000:
        raise ValueError("invalid graph size")
    downstream = {}
    for cell in cells:
        key = cell.get("id") if isinstance(cell, dict) else None
        if not isinstance(key, str) or not re.fullmatch(r"[A-Za-z0-9_.-]{1,64}", key) or key in downstream:
            raise ValueError("invalid or duplicate cell")
        downstream[key] = set()
        paths = cell.get("paths", [])
        if not isinstance(paths, list) or len(paths) > 64:
            raise ValueError("invalid path list")
        for path in paths:
            if (not isinstance(path, str) or len(path) > 256 or re.search(r"[\\:\x00-\x1f]", path)
                    or any(part in ("", ".", "..") for part in path.split("/"))):
                raise ValueError("expected repository-relative paths")
    for link in links:
        if not isinstance(link, dict) or link.get("kind") not in ("依赖", "禁止依赖", "包含", "引用"):
            raise ValueError("invalid relation")
        a, b = link.get("from"), link.get("to")
        if not isinstance(a, str) or not isinstance(b, str) or a not in downstream or b not in downstream or a == b:
            raise ValueError("invalid relation endpoints")
        if link["kind"] == "依赖":
            downstream[b].add(a)
    return downstream


def audit(args):
    if args.blueprint.stat().st_size > 32_000_000:
        raise ValueError("blueprint exceeds 32 MB")
    data = json.loads(args.blueprint.read_text(encoding="utf-8-sig"))
    downstream = validate(data)
    head, files = snapshot(args.repo, "HEAD")
    base, previous = None, {}
    if args.base is not None:
        if not re.fullmatch("[a-fA-F0-9]{7,64}", args.base):
            raise ValueError("expected a Git commit hash")
        base, previous = snapshot(args.repo, args.base)
    issues, unmapped = [], []
    count = 0
    for cell in data["cells"]:
        if not cell.get("paths"):
            unmapped.append(cell["id"])
        for path in sorted(set(cell.get("paths", []))):
            count += 1
            if path not in files:
                reason = "missing"
            elif base and previous.get(path) != files[path]:
                reason = "changed"
            else:
                continue
            issues.append(dict(id=cell["id"], path=path, reason=reason))
    sources = {i["id"] for i in issues}
    visited, queue = sources.copy(), list(sources)
    while queue:
        for child in downstream[queue.pop()] - visited:
            visited.add(child)
            queue.append(child)
    return dict(head=head, base=base, checked=count, unmapped=sorted(unmapped),
                issues=issues, affected=sorted(visited - sources))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("blueprint", type=Path)
    parser.add_argument("--repo", type=Path, required=True)
    parser.add_argument("--base", help="Compare with this commit hash")
    try:
        report = audit(parser.parse_args())
    except (OSError, ValueError, subprocess.SubprocessError) as exc:
        print(json.dumps({"error": str(exc)}))
        sys.exit(2)
    print(json.dumps(report, indent=2))
    sys.exit(1 if report["issues"] or not report["checked"] else 0)
