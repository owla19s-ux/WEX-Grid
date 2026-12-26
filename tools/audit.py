"""Read-only comparison of blueprint paths against local Git commits (Python 3.9+)."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys


def git(repo, *args):
    # Even an incomplete clone must not trigger a network fetch.
    return subprocess.run(["git", "--no-replace-objects", "-C", repo, *args],
                          env=dict(os.environ, GIT_NO_LAZY_FETCH="1", GIT_ALLOW_PROTOCOL=""),
                          capture_output=True, check=True, timeout=30).stdout


def resolve(repo, ref):
    if ref is None:
        ref = "HEAD"
    elif not re.fullmatch("[a-fA-F0-9]{7,64}", ref):
        raise ValueError("expected a Git commit hash")
    commit = git(repo, "rev-parse", "--verify", ref + "^{commit}").decode().strip()
    if ref != "HEAD" and not commit.startswith(ref.lower()):
        raise ValueError("hash did not resolve to the expected commit")
    return commit


def tree(repo, commit):
    files = {}
    for row in git(repo, "ls-tree", "-rz", "--full-tree", commit).split(b"\0"):
        if row:
            info, path = row.split(b"\t", 1)
            mode, _, oid = info.split()
            # Record entry changes but never follow symlinks or submodules.
            files[path.decode("utf-8", "surrogateescape")] = (mode, oid)
    return files


def validate(data):
    if not isinstance(data, dict) or data.get("format") != "wex-grid/1":
        raise ValueError("expected a complete wex-grid/1 blueprint")
    revision = data.get("revision", 0)
    if (not isinstance(data.get("title"), str) or len(data["title"]) > 100 or
            type(revision) is not int or not 0 <= revision <= 10**12):
        raise ValueError("invalid project title or revision")
    if "source" in data:
        source = data["source"]
        if (not isinstance(source, dict) or set(source) != {"repository", "branch", "commit"} or
                not isinstance(source["commit"], str) or
                not re.fullmatch(r"[0-9a-f]{40}(?:[0-9a-f]{24})?", source["commit"]) or
                not all(isinstance(source[k], str) and re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_./-]{0,199}", source[k])
                        for k in ("repository", "branch"))):
            raise ValueError("invalid source metadata")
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
            if (not isinstance(path, str) or len(path.encode("utf-16-le")) > 512 or re.search(r"[\\:\x00-\x1f]", path)
                    or any(part in ("", ".", "..") for part in path.split("/"))):
                raise ValueError("expected repository-relative paths")
    seen = set()
    for link in links:
        if not isinstance(link, dict) or link.get("kind") not in ("依赖", "禁止依赖", "包含", "引用"):
            raise ValueError("invalid relation")
        a, b = link.get("from"), link.get("to")
        if not isinstance(a, str) or not isinstance(b, str) or a not in downstream or b not in downstream or a == b:
            raise ValueError("invalid relation endpoints")
        edge = (a, b, link["kind"])
        if edge in seen:
            raise ValueError("duplicate relation")
        seen.add(edge)
        if link["kind"] == "依赖":
            downstream[b].add(a)
    return downstream


def audit(args):
    if args.blueprint.stat().st_size > 32_000_000:
        raise ValueError("blueprint exceeds 32 MB")
    data = json.loads(args.blueprint.read_text(encoding="utf-8-sig"))
    downstream = validate(data)
    source = data.get("source")
    pin = source["commit"] if source else None
    head = resolve(args.repo, args.head)
    base = resolve(args.repo, args.base) if args.base is not None else None
    if pin:
        if base and base != pin:
            raise ValueError("--base conflicts with the blueprint commit")
        base = resolve(args.repo, pin)
    files = tree(args.repo, head)
    previous = files if head == base else tree(args.repo, base) if base else {}
    issues, unmapped, mapped = [], [], set()
    count = 0
    for cell in data["cells"]:
        if not cell.get("paths"):
            unmapped.append(cell["id"])
        for path in sorted(set(cell.get("paths", []))):
            count += 1
            mapped.add(path)
            if path not in files or files[path][0] not in (b"100644", b"100755"):
                reason = "missing"
            elif base and previous.get(path) != files[path]:
                reason = "changed"
            else:
                continue
            issues.append(dict(id=cell["id"], path=path, reason=reason))
    other = []
    if base and head != base:
        for path in sorted((files.keys() | previous.keys()) - mapped):
            if previous.get(path) != files.get(path):
                reason = "added" if path not in previous else "deleted" if path not in files else "changed"
                other.append(dict(path=path, reason=reason))
    sources = {i["id"] for i in issues}
    visited, queue = sources.copy(), list(sources)
    while queue:
        for child in downstream[queue.pop()] - visited:
            visited.add(child)
            queue.append(child)
    return dict(format="wex-grid-audit/1", project=data["title"], revision=data.get("revision", 0),
                source=source, head=head, base=base, checked=count, unmapped=sorted(unmapped),
                issues=issues, affected=sorted(visited - sources), unmappedChanges=other)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("blueprint", type=Path)
    parser.add_argument("--repo", type=Path, required=True)
    parser.add_argument("--head", help="Inspect this local commit hash instead of HEAD")
    parser.add_argument("--base", help="Compare with this commit hash (defaults to the blueprint pin)")
    try:
        report = audit(parser.parse_args())
    except (OSError, ValueError, RecursionError, subprocess.SubprocessError) as exc:
        print(json.dumps({"error": str(exc)}))
        sys.exit(2)
    print(json.dumps(report, indent=2))
    moved = report["source"] and report["head"] != report["base"]
    sys.exit(1 if moved or report["issues"] or report["unmappedChanges"] or not report["checked"] else 0)
