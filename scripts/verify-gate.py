#!/usr/bin/env python3
"""verify-gate.py — 主脑客观验收门禁（防止子代理谎报测试/删测试/加 Skip/越权改文件）

用法（由主线程或独立验收人运行，不要让施工工人自己跑完口头宣称通过）：
  python scripts/verify-gate.py
  python scripts/verify-gate.py --expect-tests TestFoo,TestBar --allow-removed TestOldObsolete
  python scripts/verify-gate.py --json-file build/verify-gate/<ts>/go-test.jsonl --expect-tests TestFoo

原理：
  1) 真实执行 `go test -json -count=1 ./...`（禁用缓存），解析 NDJSON 事件流，核对：
     - 工人声称新增的每个测试名必须真的出现 "run" 事件且最终 Action == "pass"（防没跑报通过、防 build tag 排除空跑、防 Skip 冒充通过）；
     - 统计 fail 的顶层测试列表；
  2) 静态对比基线 commit（默认 b077524）与当前工作区测试文件中的 `func TestXxx(`：
     - 任何基线里有而当前消失的测试函数，若未在 --allow-removed 显式批准名单里，判不通过（防删测试掩盖失败）；
     - `t.Skip(` / `t.Skipf(` / `t.SkipNow(` 调用次数超过基线（或 --allow-new-skips 未批准），判不通过（防加 Skip 蒙混）；
  3) 列出 git status 全部改动文件到 manifest 供主脑对照工人白名单核查。

输出：控制台只打印 <=45 行紧凑结论；完整 JSON 报告与原始 NDJSON 写入 build/verify-gate/<timestamp>/。
退出码：0 = 门禁通过，1 = 存在作弊/违规或测试失败，2 = 环境/执行错误。
"""

from __future__ import annotations

import argparse
import datetime as dt
import json
import os
import re
import subprocess
import sys
from collections import defaultdict
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TEST_FUNC_RE = re.compile(r"^func\s+(Test[A-Z]\w*)\s*\(", re.M)
SKIP_CALL_RE = re.compile(r"\bt\.Skip(?:f|Now)?\s*\(")

# Directories ignored when listing modified files for review noise reduction.
IGNORED_PATH_PREFIXES = ("build/", "dist/", ".mygo/", "ui-review/")


def run_git(args: list[str]) -> str:
    p = subprocess.run(
        ["git", *args], cwd=str(ROOT), capture_output=True, text=True, encoding="utf-8", errors="replace"
    )
    return p.stdout


def baseline_test_source_counts(base_ref: str) -> tuple[set[str], int, bool]:
    """Return (baseline test func names, baseline skip-call count, baseline_available)."""
    files_out = run_git(["ls-tree", "-r", "--name-only", base_ref])
    found_commit = subprocess.run(
        ["git", "rev-parse", "--verify", f"{base_ref}^{{commit}}"],
        cwd=str(ROOT), capture_output=True, text=True
    ).returncode == 0
    if not found_commit:
        return set(), 0, False
    names: set[str] = set()
    skips = 0
    all_test_files = [
        line.strip() for line in files_out.splitlines() if line.strip().endswith("_test.go")
    ]
    for f in all_test_files:
        content = run_git(["show", f"{base_ref}:{f}"])
        names.update(TEST_FUNC_RE.findall(content))
        skips += len(SKIP_CALL_RE.findall(content))
    return names, skips, True


def current_test_source_counts() -> tuple[set[str], int]:
    names: set[str] = set()
    skips = 0
    for dirpath, dirnames, filenames in os.walk(ROOT):
        dirnames[:] = [
            d for d in dirnames
            if d not in {".git", "build", "dist", ".mygo", "vendor", "node_modules"}
        ]
        for fn in filenames:
            if fn.endswith("_test.go"):
                p = Path(dirpath) / fn
                txt = p.read_text(encoding="utf-8", errors="replace")
                names.update(TEST_FUNC_RE.findall(txt))
                skips += len(SKIP_CALL_RE.findall(txt))
    return names, skips


def parse_ndjson(text: str) -> dict:
    """Parse `go test -json` NDJSON events into per-top-level-test outcome summary."""
    runs: set[str] = set()
    finals: dict[str, str] = {}
    pkg_failed = False
    packages_seen: set[str] = set()
    lines_with_no_tests_msg = 0
    fail_outputs: dict[str, list[str]] = defaultdict(list)

    for line in text.splitlines():
        line = line.strip()
        if not line.startswith("{"):
            continue
        try:
            ev = json.loads(line)
        except json.JSONDecodeError:
            continue
        pkg = ev.get("Package", "")
        if pkg:
            packages_seen.add(pkg)
        test = ev.get("Test")
        act = ev.get("Action")
        if act == "output" and "[no tests to run]" in ev.get("Output", ""):
            lines_with_no_tests_msg += 1
        if test and "/" not in test:
            if act == "run":
                runs.add(test)
            elif act in ("pass", "fail", "skip"):
                finals[test] = act
            if act == "output" and test in finals and finals[test] == "fail":
                out_line = ev.get("Output", "").rstrip()
                if out_line and len(fail_outputs[test]) < 8:
                    fail_outputs[test].append(out_line)
        if not test and act == "fail":
            pkg_failed = True

    passed = [t for t, s in finals.items() if s == "pass"]
    failed = sorted([t for t, s in finals.items() if s == "fail"])
    skipped = sorted([t for t, s in finals.items() if s == "skip"])

    # Extract a few failure snippets from raw events for failed tests.
    if failed:
        raw_snippets: dict[str, list[str]] = defaultdict(list)
        for line in text.splitlines():
            line = line.strip()
            if not line.startswith("{"):
                continue
            try:
                ev = json.loads(line)
            except json.JSONDecodeError:
                continue
            t = ev.get("Test")
            if t and "/" not in t and t in failed and ev.get("Action") == "output":
                s = ev.get("Output", "").strip()
                if s and len(raw_snippets[t]) < 5:
                    raw_snippets[t].append(s)
    else:
        raw_snippets = {}

    return {
        "packagesSeen": len(packages_seen),
        "topLevelRunCount": len(runs),
        "passedCount": len(passed),
        "failedCount": len(failed),
        "skippedCount": len(skipped),
        "passed": sorted(passed),
        "failed": failed,
        "skipped": skipped,
        "pkgFailed": pkg_failed,
        "noTestsToRunLines": lines_with_no_tests_msg,
        "failSnippets": dict(raw_snippets),
    }


def collect_changed_files() -> list[str]:
    out = run_git(["status", "--porcelain", "--untracked-files=all"])
    files: list[str] = []
    for line in out.splitlines():
        if not line.strip():
            continue
        p = line[3:].strip()
        if " -> " in p:
            p = p.split(" -> ", 1)[1]
        p = p.replace("\\", "/")
        if any(p.startswith(pref) for pref in IGNORED_PATH_PREFIXES):
            continue
        files.append(p)
    return sorted(set(files))


def evaluate(
    parsed: dict,
    base_names: set[str],
    base_skips: int,
    cur_names: set[str],
    cur_skips: int,
    base_available: bool,
    expect_tests: list[str],
    allow_removed: set[str],
    allow_new_skips: bool,
) -> tuple[bool, dict]:
    problems: list[str] = []

    if parsed["pkgFailed"] or parsed["failedCount"] > 0:
        problems.append(f"有测试或包失败（failed tests={parsed['failedCount']}, pkgFailed={parsed['pkgFailed']}）")

    expect_set = [t for t in expect_tests if t]
    unverified = []
    for t in expect_set:
        status = "pass" if t in parsed["passed"] else ("skip" if t in parsed["skipped"] else ("fail" if t in parsed["failed"] else "NOT_RUN"))
        if status != "pass":
            unverified.append(f"{t}({status})")
    if unverified:
        problems.append(f"工人声称的测试未真实运行通过：{', '.join(unverified)}")

    removed = []
    if base_available:
        removed = sorted(base_names - cur_names)
        unapproved_removed = sorted(set(removed) - allow_removed)
        if unapproved_removed:
            problems.append(f"检测到基线测试函数被删除且未经批准：{', '.join(unapproved_removed[:30])}")

    added_skips = 0
    if base_available and not allow_new_skips and cur_skips > base_skips:
        added_skips = cur_skips - base_skips
        problems.append(f"检测到新增了 t.Skip 调用（基线 {base_skips} -> 当前 {cur_skips}，多出 {added_skips} 处）")

    return (len(problems) == 0), {
        "gatePassed": len(problems) == 0,
        "problems": problems,
        "claimedTestsChecked": len(expect_set),
        "unverifiedClaimedTests": unverified,
        "removedBaselineTestFuncs": removed,
        "unapprovedRemovedTestFuncs": sorted(set(removed) - allow_removed) if base_available else [],
        "baseSkipCalls": base_skips if base_available else None,
        "currentSkipCalls": cur_skips,
        "addedSkipCalls": added_skips,
    }


def main() -> int:
    ap = argparse.ArgumentParser(description="主脑客观验收门禁（核验测试真实通过、防删测试/加 Skip）")
    ap.add_argument("--base", default="b077524", help="基线 commit（默认 b077524）")
    ap.add_argument("--expect-tests", default="", help="逗号分隔的工人声称新增测试名，必须真实 run 且 pass")
    ap.add_argument("--allow-removed", default="", help="逗号分隔的、主脑批准废弃删除的测试函数名")
    ap.add_argument("--allow-new-skips", action="store_true", help="允许新增 Skip（默认禁止）")
    ap.add_argument("--json-file", default="", help="不重新跑 go test，直接解析已有的 go test -json 文件复核")
    ap.add_argument("--timeout", default="300s")
    args = ap.parse_args()

    stamp = dt.datetime.now().strftime("%Y%m%d-%H%M%S")
    out_dir = ROOT / "build" / "verify-gate" / stamp
    out_dir.mkdir(parents=True, exist_ok=True)

    if args.json_file:
        json_path = Path(args.json_file)
        if not json_path.is_absolute():
            json_path = ROOT / json_path
        ndjson = json_path.read_text(encoding="utf-8", errors="replace")
        exit_code = 0 if '"Action":"fail"' not in ndjson else 1
    else:
        print(f"[verify-gate] 正在真实执行 go test -json -count=1 -timeout {args.timeout} ./... ...", flush=True)
        p = subprocess.run(
            ["go", "test", "-json", "-count=1", "-timeout", args.timeout, "./..."],
            cwd=str(ROOT), capture_output=True, text=True, encoding="utf-8", errors="replace",
        )
        ndjson = p.stdout
        exit_code = p.returncode
        (out_dir / "stderr.log").write_text(p.stderr, encoding="utf-8")

    raw_out = out_dir / "go-test.jsonl"
    raw_out.write_text(ndjson, encoding="utf-8")

    parsed = parse_ndjson(ndjson)
    base_names, base_skips, base_ok = baseline_test_source_counts(args.base)
    cur_names, cur_skips = current_test_source_counts()
    expect_tests = [x.strip() for x in args.expect_tests.split(",") if x.strip()]
    allow_removed = {x.strip() for x in args.allow_removed.split(",") if x.strip()}

    ok, verdict = evaluate(
        parsed, base_names, base_skips, cur_names, cur_skips,
        base_ok, expect_tests, allow_removed, args.allow_new_skips,
    )
    # Guard against stale/fake json file being used to claim an unrelated fresh run when go failed to build packages
    if exit_code != 0 and parsed["failedCount"] == 0 and not parsed["pkgFailed"]:
        verdict["problems"].append(f"go test 进程非零退出（exit={exit_code}，可能编译失败，详见 go-test.jsonl / stderr.log）")
        verdict["gatePassed"] = False
        ok = False

    changed = collect_changed_files()
    report = {
        "createdAt": dt.datetime.now().isoformat(),
        "commit": run_git(["rev-parse", "HEAD"]).strip(),
        "goTestExitCode": exit_code,
        "rawJsonl": str(raw_out),
        "summary": {k: v for k, v in parsed.items() if k not in ("passed", "failSnippets")},
        "verdict": verdict,
        "changedFiles": changed,
        "failSnippets": parsed["failSnippets"],
    }
    manifest_path = out_dir / "manifest.json"
    manifest_path.write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8")

    print("=" * 60)
    print(f"GATE RESULT: {'PASS' if verdict['gatePassed'] else 'FAIL'}")
    print(f"真实运行顶层测试: {parsed['topLevelRunCount']} (PASS={parsed['passedCount']}, FAIL={parsed['failedCount']}, SKIP={parsed['skippedCount']}), 包失败={parsed['pkgFailed']}")
    print(f"工人声称测试核验: 声称 {verdict['claimedTestsChecked']} 个，未真实通过 {len(verdict['unverifiedClaimedTests'])} 个")
    print(f"基线测试函数对比: 删除 {len(verdict['removedBaselineTestFuncs'])} 个，未批准删除 {len(verdict['unapprovedRemovedTestFuncs'])} 个；Skip 调用 {verdict['baseSkipCalls']} -> {verdict['currentSkipCalls']}")
    if verdict["problems"]:
        print("发现问题：")
        for pr in verdict["problems"]:
            print("  -", pr)
    if parsed["failed"]:
        print("失败测试（前 20）：", ", ".join(parsed["failed"][:20]))
        for t in parsed["failed"][:5]:
            for s in parsed["failSnippets"].get(t, [])[:2]:
                print(f"    {t}: {s[:150]}")
    print(f"改动文件数: {len(changed)}（完整清单见 manifest.json）")
    print(f"完整报告: {manifest_path}")
    print("=" * 60)
    return 0 if verdict["gatePassed"] else 1


if __name__ == "__main__":
    sys.exit(main())
