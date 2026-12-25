#!/usr/bin/env python3
"""Lists comments on changed lines that break the repo's comment rule.

    .claude/check-comments.py [COMMIT]

It reads the Go, Kotlin, Java, TypeScript and JavaScript lines changed since
COMMIT (HEAD by default), untracked files included. It finds a comment longer
than three lines that is not a doc comment on an exported declaration, and a
word that dates the code. It reads only comments that have their own lines.
Passing does not mean that a comment is worth having.
"""
import os
import re
import subprocess
import sys

MAX_LINES = 3
GO, JVM, WEB = (".go",), (".kt", ".kts", ".java"), (".ts", ".tsx", ".mts", ".js", ".mjs", ".jsx")
DATED = re.compile(r"\b(currently|previously|formerly|used to be|new in this)\b", re.I)
GO_NAME = re.compile(r"(?:func\s+(?:\([^)]*\)\s*)?|type\s+|var\s+|const\s+)?([A-Za-z_]\w*)")
GO_RECEIVER = re.compile(r"func\s+\(\s*(?:\w+\s+)?\*?([A-Za-z_]\w*)")
JVM_HIDDEN = re.compile(r"(?:(?!(?:class|interface|object|fun|val|var|typealias)\b)[a-z-]+\s+)*?(?:private|internal)\b")
ANNOTATION = re.compile(r"@[\w.:]+(\(.*\))?\s*")
WEB_HIDDEN = re.compile(r"(async\s+)?(function|const|let|var|class|interface|type|enum|abstract)\b|\s*private\b|\s*#")
LITERAL = re.compile(r"""\"(?:\\.|[^\"\\])*\"|'(?:\\.|[^'\\])*'""")
REGEX = re.compile(r"(?<=[(,=:\[!&|?{;\s])/(?![/*])(?:\\.|\[(?:\\.|[^\]\\])*\]|[^/\\\[])+/")


def git(*args):
    return subprocess.run(["git", *args], check=True, capture_output=True).stdout.decode("utf-8", "replace")


def changed_lines(base):
    found = {}
    options = ["--no-ext-diff", "--no-renames", "--diff-filter=d", base]
    names = [n for n in git("diff", "-z", "--name-only", *options).split("\0") if n]
    patch_options = ["-U0", "--no-color", "--text", "--submodule=short"]
    patches = re.split(r"^diff --git ", git("diff", *patch_options, *options), flags=re.M)[1:]
    if len(names) != len(patches):
        sys.exit(f"check-comments: git diff names {len(names)} files and shows {len(patches)}")
    for path, patch in zip(names, patches):
        if path.endswith(GO + JVM + WEB):
            hunks = re.findall(r"^@@ -\S+ \+(\d+)(?:,(\d+))? @@", patch, re.M)
            found[path] = {n for start, count in hunks for n in range(int(start), int(start) + int(count or 1))}
    for path in filter(None, git("ls-files", "-z", "--others", "--exclude-standard").split("\0")):
        if path.endswith(GO + JVM + WEB):
            found[path] = None
    return found


def comments(path, lines):
    quote = '"""' if path.endswith(JVM) else "`"
    in_string, i = False, 0
    while i < len(lines):
        text = lines[i].strip()
        if not in_string and text.startswith("//"):
            start = i
            while i < len(lines) and lines[i].strip().startswith("//"):
                i += 1
            body = [line.strip()[2:].strip() for line in lines[start:i]]
            directives = [b for b, line in zip(body, lines[start:i]) if not re.match(r"//(go:|nolint|export )", line.strip())]
            yield start + 1, directives, False, following(lines, i)
        elif not in_string and text.startswith(("/*", "{/*")):
            start = i
            while i < len(lines) and "*/" not in lines[i]:
                i += 1
            i += 1
            body = [re.sub(r"^\{?/?\*+/?|\*+/\}?$", "", line.strip()).strip() for line in lines[start:i]]
            yield start + 1, trimmed(body), text.startswith("/**"), following(lines, i)
        else:
            in_string = ends_in_string(lines[i], in_string, quote, path.endswith(WEB))
            i += 1


def ends_in_string(line, in_string, quote, is_web):
    i = 0
    while i < len(line):
        if in_string:
            end = line.find(quote, i)
            if end < 0:
                return True
            if quote == "`" and is_web and line[end - 1 : end] == "\\":
                i = end + 1
                continue
            in_string, i = False, end + len(quote)
        elif line.startswith(quote, i):
            in_string, i = True, i + len(quote)
        elif line.startswith("//", i):
            return False
        else:
            literal = LITERAL.match(line, i) or (is_web and REGEX.match(line, i))
            i = literal.end() if literal else i + 1
    return in_string


def trimmed(body):
    while body and not body[0]:
        body = body[1:]
    while body and not body[-1]:
        body = body[:-1]
    return body


def following(lines, i):
    while i < len(lines):
        rest = lines[i].strip()
        while ANNOTATION.match(rest):
            rest = rest[ANNOTATION.match(rest).end():]
        if rest:
            return lines[i][: len(lines[i]) - len(lines[i].lstrip())] + rest
        if not lines[i].strip():
            return ""
        i += 1
    return ""


def go_owner(lines, start):
    for line in reversed(lines[: start - 1]):
        if re.match(r"(func|type|var|const)\b", line):
            return line
        if line.startswith((")", "}")) and not line.endswith("{"):
            return ""
    return ""


def is_exported_doc(path, is_block, code, owner):
    if path.endswith(GO):
        if code.startswith("package "):
            return True
        if code[:1].isspace():
            if owner.startswith("func") or re.match(r"type\s+[a-z_]", owner):
                return False
        elif not re.match(r"(func|type|var|const)\b", code):
            return False
        receiver = GO_RECEIVER.match(code)
        name = GO_NAME.match(code.strip())
        return bool(name and name[1][0].isupper() and (not receiver or receiver[1][0].isupper()))
    if not is_block or not code:
        return False
    if path.endswith(JVM):
        return not JVM_HIDDEN.match(code.strip())
    return not WEB_HIDDEN.match(code)


def check(path, touched):
    with open(path, encoding="utf-8", errors="replace") as f:
        lines = f.read().splitlines()
    if any("Code generated" in line and "DO NOT EDIT" in line for line in lines[:5]):
        return
    for start, body, is_block, code in comments(path, lines):
        end = start + len(body)
        if touched is not None and not any(start <= n <= end for n in touched):
            continue
        if path.endswith("_test.go") and any(re.match(r"(Unordered output|Output):", b, re.I) for b in body):
            continue
        if len(body) > MAX_LINES and not is_exported_doc(path, is_block, code, go_owner(lines, start)):
            yield start, f"{len(body)} lines, and the most is {MAX_LINES} away from an exported declaration"
        dated = DATED.search(" ".join(body))
        if dated:
            yield start, f'"{dated[0]}" dates the code'


def main():
    base = sys.argv[1] if len(sys.argv) > 1 else "HEAD"
    sys.stdout.reconfigure(encoding="utf-8")
    top = git("rev-parse", "--show-toplevel").strip()
    os.chdir(top)
    hits = 0
    for path, touched in sorted(changed_lines(base).items()):
        if os.path.isfile(path) and not os.path.islink(path):
            for line, reason in check(path, touched):
                print(f"{path}:{line}: {reason}")
                hits += 1
    if hits:
        sys.exit(1)
    print(f"No changed comment breaks the length or date rule since {base}.")


if __name__ == "__main__":
    main()
