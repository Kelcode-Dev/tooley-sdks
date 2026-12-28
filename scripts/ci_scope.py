"""Select SDK CI work using the actual checked-out Git tree, never a truncated API diff."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess

LANGUAGES = ("js", "python", "php", "go", "cli")
DOCS = {b"README.md", b"CONTRIBUTING.md", b"SECURITY.md"}
OID = re.compile(r"(?:[0-9a-f]{40}|[0-9a-f]{64})\Z")


def classify(paths):
    selected = set()
    for path in paths:
        if path in DOCS or (path.startswith(b"docs/") and path.endswith(b".md")):
            continue
        for language in LANGUAGES:
            if path.startswith(f"packages/{language}/".encode()):
                selected.add(language)
                if language == "go":
                    selected.add("cli")
                break
        else:
            # Contracts, workflows, shared scripts, licences and unknown paths.
            return set(LANGUAGES)
    return selected


def git(*args, cwd):
    return subprocess.check_output(["git", *args], cwd=cwd, stderr=subprocess.DEVNULL)


def select(event_name, event, ref, sha, cwd):
    all_sdks = set(LANGUAGES)
    if event_name not in {"pull_request", "push"} or ref.startswith("refs/tags/"):
        return all_sdks, "manual, tag or unsupported event: full CI"
    if event_name == "pull_request":
        base = event.get("pull_request", {}).get("base", {}).get("sha", "")
    elif ref == "refs/heads/main":
        base = event.get("before", "")
        if event.get("after") != sha:
            return all_sdks, "push revision mismatch: full CI"
    else:
        return all_sdks, "unexpected push ref: full CI"
    if not isinstance(base, str) or not OID.fullmatch(base) or not OID.fullmatch(sha):
        return all_sdks, "missing or invalid comparison revision: full CI"
    try:
        if git("rev-parse", "HEAD", cwd=cwd).decode().strip() != sha:
            return all_sdks, "checkout revision mismatch: full CI"
        git("merge-base", "--is-ancestor", base, sha, cwd=cwd)
        raw = git("diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", base, sha, "--", cwd=cwd)
    except subprocess.CalledProcessError:
        return all_sdks, "comparison unavailable: full CI"
    if not raw:
        return all_sdks, "empty comparison: full CI"
    if not raw.endswith(b"\0"):
        raise ValueError("Unexpected Git diff output")
    return classify(raw[:-1].split(b"\0")), "complete Git tree comparison"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("language", choices=LANGUAGES)
    args = parser.parse_args()
    with open(os.environ["GITHUB_EVENT_PATH"], encoding="utf-8") as source:
        event = json.load(source)
    selected, reason = select(os.environ["GITHUB_EVENT_NAME"], event,
                              os.environ["GITHUB_REF"], os.environ["GITHUB_SHA"], Path.cwd())
    decision = "true" if args.language in selected else "false"
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as output:
        output.write(f"run_tests={decision}\n")
    print(f"{args.language}: run_tests={decision} ({reason}); selected: {', '.join(sorted(selected)) or 'none'}")


if __name__ == "__main__":
    main()
