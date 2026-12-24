# -*- coding: utf-8 -*-
"""
合并条件校验：读取 refs/notes/charles-coding-verify 上的独立验证证据，校验非作者验证与实跑结果
创建日期：2026-12-01
修改日期：2026-12-02
"""

import argparse
import json
import subprocess
import sys
from typing import Any

NOTES_REF = "refs/notes/charles-coding-verify"


def run_git(*args: str) -> str:
    """
    执行 git 并返回标准输出
    """
    return subprocess.run(["git", *args], capture_output=True, text=True, check=True).stdout.strip()


def read_note(sha: str) -> dict[str, Any] | None:
    """
    读取提交上的证据，不存在或不是合法 JSON 时返回 None
    """
    proc = subprocess.run(["git", "notes", "--ref", NOTES_REF, "show", sha], capture_output=True, text=True)
    if proc.returncode != 0:
        return None
    try:
        return json.loads(proc.stdout)
    except json.JSONDecodeError:
        return None


def check_common(note: dict[str, Any], sha: str, role: str, problems: list[str]) -> None:
    """
    所有证据都要满足的条件：角色、绑定的提交、结论、CI 实跑结果
    """
    if note.get("role") != role:
        problems.append(f"{sha[:8]}: 证据角色为 {note.get('role')}，应为 {role}")
    if note.get("verified_sha") != sha:
        problems.append(f"{sha[:8]}: 证据绑定的提交 {str(note.get('verified_sha'))[:8]} 与被检查提交不一致")
    if note.get("verdict") != "pass":
        problems.append(f"{sha[:8]}: 证据结论为 {note.get('verdict')}")
    ci = note.get("ci") or {}
    if ci.get("exit_code") != 0:
        problems.append(f"{sha[:8]}: 证据中 CI 实跑退出码为 {ci.get('exit_code')}")
    if not (note.get("verifier") or {}).get("agent_id"):
        problems.append(f"{sha[:8]}: 证据缺少验证者身份")
    for item in note.get("commands", []):
        if item.get("replayed") and (item.get("exit_code") == 0) != (item.get("claimed_exit") == 0):
            problems.append(f"{sha[:8]}: 命令 {item.get('cmd')} 声称与重放结果不一致")
    blocking = []
    for finding in note.get("findings", []):
        if finding.get("severity") == "blocking":
            blocking.append(finding)
    if blocking:
        problems.append(f"{sha[:8]}: 存在 {len(blocking)} 条 blocking 问题")


def patch_id(old: str, new: str) -> str:
    """
    计算 old 到 new 的 diff 的稳定 patch-id，diff 为空时返回空串
    """
    diff = subprocess.run(["git", "diff", old, new], capture_output=True, text=True).stdout
    output = subprocess.run(["git", "patch-id", "--stable"], input=diff, capture_output=True, text=True).stdout
    return output.split()[0] if output.split() else ""


def check_revert(note: dict[str, Any], head: str, problems: list[str]) -> None:
    """
    revert 证据：重新计算 patch-id，确认是被回滚提交的精确逆
    """
    check_common(note, head, "revert-verifier", problems)
    target = str(note.get("reverts", ""))
    resolved = subprocess.run(["git", "rev-parse", "--verify", "--quiet", f"{target}^{{commit}}"], capture_output=True, text=True)
    if not target or resolved.returncode != 0:
        problems.append(f"{head[:8]}: 证据中被回滚的提交 {target[:8]} 不存在")
        return
    original = patch_id(resolved.stdout.strip() + "^", resolved.stdout.strip())
    inverse = patch_id(head, head + "^")
    if not original or original != inverse:
        problems.append(f"{head[:8]}: 不是 {target[:8]} 的精确逆")


def check_pr(base: str, head: str, problems: list[str]) -> list[str]:
    """
    PR 证据：PR 级审查 + 集成分支上每个子任务合并都有非作者验证
    """
    head_note = read_note(head)
    if head_note is None:
        problems.append(f"{head[:8]}: 缺少 PR 级独立验证证据")
        return []
    if head_note.get("role") == "revert-verifier":
        check_revert(head_note, head, problems)
        return ["revert"]
    if head_note.get("role") == "task-verifier":
        # 子任务直接对 main 开 PR：证据绑定 PR 头提交，且验证的 diff 必须从 main 的分叉点开始，覆盖 base..head 的全部改动
        check_common(head_note, head, "task-verifier", problems)
        fork_point = run_git("merge-base", base, head)
        if head_note.get("base_sha") != fork_point:
            problems.append(f"{head[:8]}: 子任务证据验证的 diff 起点 {str(head_note.get('base_sha'))[:8]} 不是 main 的分叉点 {fork_point[:8]}，不能作为 PR 级证据")
        author_id = (head_note.get("author") or {}).get("agent_id", "")
        if not author_id or author_id == (head_note.get("verifier") or {}).get("agent_id"):
            problems.append(f"{head[:8]}: 验证者与作者相同或作者缺失")
        return ["task-pr"]
    check_common(head_note, head, "pr-reviewer", problems)
    checked: list[str] = []
    authors: set[str] = set()
    for sha in run_git("rev-list", "--first-parent", f"{base}..{head}").split():
        parents = run_git("rev-list", "--parents", "-n", "1", sha).split()[1:]
        subject = run_git("log", "-1", "--format=%s", sha)
        if len(parents) == 2 and subject.startswith("merge: "):
            task_sha = parents[1]
            note = read_note(task_sha)
            if note is None:
                problems.append(f"{sha[:8]} ({subject}): 子任务提交 {task_sha[:8]} 缺少独立验证证据")
                continue
            check_common(note, task_sha, "task-verifier", problems)
            author_id = (note.get("author") or {}).get("agent_id", "")
            verifier_id = (note.get("verifier") or {}).get("agent_id", "")
            if not author_id or author_id == verifier_id:
                problems.append(f"{task_sha[:8]}: 验证者与作者相同或作者缺失")
            authors.add(author_id)
            checked.append(subject)
        elif len(parents) == 2 and subject.startswith("sync: ") and subprocess.run(["git", "merge-base", "--is-ancestor", parents[1], base]).returncode == 0:
            checked.append(subject)
        else:
            problems.append(f"{sha[:8]} ({subject}): 集成分支上出现未经子任务流程的直接提交")
    if (head_note.get("verifier") or {}).get("agent_id") in authors:
        problems.append("PR 审查者与某个子任务作者是同一 Agent")
    if not checked:
        problems.append("PR 中没有任何经过验证的子任务合并")
    return checked


def main() -> int:
    """
    命令行入口：校验通过返回 0
    """
    parser = argparse.ArgumentParser()
    parser.add_argument("--base", required=True)
    parser.add_argument("--head", required=True)
    parser.add_argument("--rerun", default="", help="由校验方重新执行的 CI 命令，为空则不重跑")
    args = parser.parse_args()
    base = run_git("rev-parse", args.base)
    head = run_git("rev-parse", args.head)
    problems: list[str] = []
    checked = check_pr(base, head, problems)
    for item in checked:
        sys.stdout.write(f"[OK] {item}\n")
    if args.rerun and not problems:
        proc = subprocess.run(args.rerun, shell=True, capture_output=True, text=True)
        sys.stdout.write(proc.stdout[-2000:] + proc.stderr[-2000:])
        if proc.returncode != 0:
            problems.append(f"校验方重跑 `{args.rerun}` 退出码 {proc.returncode}")
    for line in problems:
        sys.stdout.write(f"[NG] {line}\n")
    if problems:
        return 1
    sys.stdout.write("[OK] 合并条件满足\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
