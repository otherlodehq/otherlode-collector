import os
import shutil
import subprocess
import tempfile
import unittest

CLAUDE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ENV = {
    **{k: v for k, v in os.environ.items() if not k.startswith("GIT_")},
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_SYSTEM": os.devnull,
    "GIT_AUTHOR_NAME": "t",
    "GIT_AUTHOR_EMAIL": "t@example.com",
    "GIT_COMMITTER_NAME": "t",
    "GIT_COMMITTER_EMAIL": "t@example.com",
}


class ScriptTest(unittest.TestCase):
    def setUp(self):
        self.dir = os.path.realpath(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.dir)

    def git(self, repo, *args):
        return subprocess.run(
            ["git", *args], cwd=repo, env=ENV, check=True, capture_output=True, text=True
        ).stdout.strip()

    def repo(self, name):
        path = os.path.join(self.dir, name)
        os.makedirs(path)
        self.git(path, "init", "-q", "-b", "master")
        self.write(path, "seed", "seed\n")
        self.commit(path)
        return path

    def write(self, repo, name, text):
        path = os.path.join(repo, name)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)

    def commit(self, repo):
        self.git(repo, "add", "-A")
        self.git(repo, "commit", "-q", "-m", "c")

    def run_script(self, script, *args, cwd):
        command = ["python3"] if script.endswith(".py") else ["sh"]
        return subprocess.run(
            [*command, os.path.join(CLAUDE, script), *args], cwd=cwd, env=ENV, capture_output=True, text=True
        )


class CheckComments(ScriptTest):
    def hits(self, name, text, before=None):
        repo = self.repo("r")
        if before is not None:
            self.write(repo, name, before)
            self.commit(repo)
        self.write(repo, name, text)
        result = self.run_script("check-comments.py", cwd=repo)
        self.assertEqual("", result.stderr)
        self.assertEqual(1 if "breaks" not in result.stdout else 0, result.returncode)
        return [line.split(": ")[0] for line in result.stdout.splitlines() if line.startswith(name)]

    long = "// a\n// b\n// c\n// d\n"

    def test_a_long_comment_on_an_unexported_go_function_is_listed(self):
        self.assertEqual(["a.go:3"], self.hits("a.go", f"package a\n\n{self.long}func run() {{}}\n"))

    def test_a_long_doc_comment_on_an_exported_go_function_passes(self):
        self.assertEqual([], self.hits("a.go", f"package a\n\n{self.long}func Run() {{}}\n"))

    def test_an_exported_method_of_an_unexported_go_type_is_listed(self):
        self.assertEqual(["a.go:3"], self.hits("a.go", f"package a\n\n{self.long}func (s *store) Run() {{}}\n"))

    def test_three_lines_pass_anywhere(self):
        self.assertEqual([], self.hits("a.go", "package a\n\n// a\n// b\n// c\nfunc run() {}\n"))

    def test_a_long_comment_on_an_unchanged_line_passes(self):
        old = f"package a\n\n{self.long}func run() {{}}\n"
        self.assertEqual([], self.hits("a.go", old + "\nfunc other() {}\n", before=old))

    def test_a_changed_line_in_a_long_comment_is_listed(self):
        old = f"package a\n\n{self.long}func run() {{}}\n"
        self.assertEqual(["a.go:3"], self.hits("a.go", old.replace("// c", "// changed"), before=old))

    def test_a_comment_that_dates_the_code_is_listed(self):
        self.assertEqual(["a.go:3"], self.hits("a.go", "package a\n\n// Run currently does nothing.\nfunc Run() {}\n"))

    def test_a_comment_inside_a_go_raw_string_passes(self):
        self.assertEqual([], self.hits("a.go", f"package a\n\nvar s = `\n{self.long}`\n"))

    def test_a_backtick_in_a_literal_does_not_hide_the_rest_of_the_file(self):
        for line in ('var q = "`"', "var q = '`'", "var q = 1 // `"):
            with self.subTest(line):
                self.dir = tempfile.mkdtemp(dir=self.dir)
                self.assertEqual(["a.go:5"], self.hits("a.go", f"package a\n\n{line}\n\n{self.long}func run() {{}}\n"))

    def test_a_backtick_in_a_typescript_regex_does_not_hide_the_rest_of_the_file(self):
        self.assertEqual(["a.ts:2"], self.hits("a.ts", f"const q = /`/g\n{self.long}const b = 1\n"))

    def test_a_long_comment_above_an_exported_call_inside_a_function_is_listed(self):
        body = "".join("\t" + line + "\n" for line in self.long.splitlines())
        self.assertEqual(["a.go:4"], self.hits("a.go", f"package a\n\nfunc run() {{\n{body}\tFoo()\n}}\n"))

    def test_a_wrapped_signature_does_not_end_its_function(self):
        body = "".join("\t" + line + "\n" for line in self.long.splitlines())
        text = f"package a\n\nfunc run(\n\ta int,\n) error {{\n{body}\tFoo()\n}}\n"
        self.assertEqual(["a.go:6"], self.hits("a.go", text))

    def test_a_long_doc_comment_on_a_member_of_an_exported_go_type_passes(self):
        body = "".join("\t" + line + "\n" for line in self.long.splitlines())
        self.assertEqual([], self.hits("a.go", f"package a\n\ntype A interface {{\n{body}\tFoo()\n}}\n"))

    def test_git_settings_that_change_a_diff_do_not_change_the_result(self):
        repo = self.repo("r")
        self.write(repo, ".gitattributes", "*.go -diff\n")
        self.write(repo, "a.go", "package a\n")
        self.commit(repo)
        self.git(repo, "config", "color.ui", "always")
        self.write(repo, "a.go", f"package a\n\n{self.long}func run() {{}}\n")
        self.assertIn("a.go:3", self.run_script("check-comments.py", cwd=repo).stdout)

    def test_kdoc_on_a_public_class_with_an_internal_constructor_passes(self):
        doc = "/**\n * a\n * b\n * c\n * d\n */\n@Marker\n"
        self.assertEqual([], self.hits("A.kt", doc + "public data class A internal constructor(val a: Int)\n"))

    def test_kdoc_on_an_internal_or_private_declaration_is_listed(self):
        doc = "/**\n * a\n * b\n * c\n * d\n */\n"
        self.assertEqual(["A.kt:1", "A.kt:8"], self.hits("A.kt", f"{doc}internal class A\n{doc}private fun b() = 1\n"))

    def test_a_long_comment_on_an_unexported_typescript_function_is_listed(self):
        doc = "/**\n * a\n * b\n * c\n * d\n */\n"
        self.assertEqual(["a.ts:8"], self.hits("a.ts", f"{doc}export function a() {{}}\n{doc}function b() {{}}\n"))

    def test_a_committed_change_is_listed_against_an_older_commit(self):
        repo = self.repo("r")
        self.write(repo, "a.go", f"package a\n\n{self.long}func run() {{}}\n")
        self.commit(repo)
        self.assertEqual(0, self.run_script("check-comments.py", cwd=repo).returncode)
        self.assertIn("a.go:3", self.run_script("check-comments.py", "HEAD~1", cwd=repo).stdout)


class CopyShared(ScriptTest):
    def setUp(self):
        super().setUp()
        self.agent, self.other = self.repo("agent"), self.repo("other")
        self.write(self.agent, ".claude/shared-files", "# list\n.claude/shared-files\n.claude/skills/a\n")
        self.write(self.agent, ".claude/skills/a/SKILL.md", "new\n")
        self.commit(self.agent)
        self.write(self.other, ".claude/skills/a/SKILL.md", "old\n")
        self.write(self.other, ".claude/skills/a/gone.md", "old\n")
        self.write(self.other, ".claude/skills/own/SKILL.md", "own\n")
        self.commit(self.other)

    def test_it_replaces_the_shared_paths_and_leaves_the_rest(self):
        result = self.run_script("copy-shared.sh", self.agent, cwd=self.other)
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertEqual(0, self.run_script("check-shared.sh", self.agent, cwd=self.other).returncode)
        self.assertFalse(os.path.exists(os.path.join(self.other, ".claude/skills/a/gone.md")))
        self.assertTrue(os.path.exists(os.path.join(self.other, ".claude/skills/own/SKILL.md")))

    def test_it_refuses_to_overwrite_uncommitted_work(self):
        self.write(self.other, ".claude/skills/a/draft.md", "draft\n")
        result = self.run_script("copy-shared.sh", self.agent, cwd=self.other)
        self.assertNotEqual(0, result.returncode)
        self.assertTrue(os.path.exists(os.path.join(self.other, ".claude/skills/a/draft.md")))

    def test_it_refuses_to_delete_an_ignored_file(self):
        self.write(self.other, ".gitignore", "*.local\n")
        self.commit(self.other)
        self.write(self.other, ".claude/skills/a/my.local", "mine\n")
        self.assertNotEqual(0, self.run_script("copy-shared.sh", self.agent, cwd=self.other).returncode)
        self.assertTrue(os.path.exists(os.path.join(self.other, ".claude/skills/a/my.local")))

    def test_it_refuses_to_copy_uncommitted_work(self):
        self.write(self.agent, ".claude/skills/a/SKILL.md", "draft\n")
        self.assertNotEqual(0, self.run_script("copy-shared.sh", self.agent, cwd=self.other).returncode)

    def test_it_refuses_to_copy_onto_its_source(self):
        self.assertNotEqual(0, self.run_script("copy-shared.sh", self.agent, cwd=self.agent).returncode)


class RepoState(ScriptTest):
    def setUp(self):
        super().setUp()
        self.git(self.dir, "init", "-q", "--bare", "-b", "master", "origin.git")
        self.work = self.repo("work")
        self.git(self.work, "remote", "add", "origin", os.path.join(self.dir, "origin.git"))
        self.git(self.work, "push", "-q", "origin", "master")

    def row(self):
        result = self.run_script("repo-state.sh", self.work, cwd=self.dir)
        self.assertEqual(0, result.returncode, result.stderr)
        return [cell.strip() for cell in result.stdout.splitlines()[-1].strip("|").split("|")]

    def test_a_pushed_repo_has_nothing_local(self):
        head = self.git(self.work, "rev-parse", "--short", "HEAD")
        self.assertEqual(["work", f"master {head}", "master", "0", "none", "0", "0", "off"], self.row())

    def test_it_names_a_branch_that_was_never_pushed_and_counts_changed_files(self):
        self.git(self.work, "checkout", "-q", "-b", "wip/a")
        self.write(self.work, "b", "b\n")
        self.commit(self.work)
        self.git(self.work, "checkout", "-q", "master")
        self.write(self.work, "c", "c\n")
        self.git(self.work, "config", "core.hooksPath", ".githooks")
        self.assertEqual(["master", "0", "1 on wip/a", "1", "0", "on"], self.row()[2:])

    def test_a_commit_pushed_to_a_branch_is_not_local(self):
        self.git(self.work, "checkout", "-q", "-b", "wip/a")
        self.write(self.work, "b", "b\n")
        self.commit(self.work)
        self.git(self.work, "push", "-q", "origin", "wip/a")
        self.assertEqual("none", self.row()[4])

    def test_a_branch_and_a_tag_can_share_a_name(self):
        self.git(self.work, "branch", "same")
        self.git(self.work, "tag", "same")
        self.assertEqual("none", self.row()[4])

    def test_a_commit_only_in_a_detached_worktree_is_local(self):
        self.git(self.work, "worktree", "add", "-q", "--detach", os.path.join(self.dir, "tree"))
        tree = os.path.join(self.dir, "tree")
        self.write(tree, "b", "b\n")
        self.commit(tree)
        self.assertEqual("1 detached", self.row()[4])

    def test_an_unborn_branch_fails_and_the_next_repo_is_still_shown(self):
        other = os.path.join(self.dir, "other")
        self.git(self.dir, "clone", "-q", "origin.git", "other")
        self.git(other, "checkout", "-q", "--orphan", "new")
        result = self.run_script("repo-state.sh", other, self.work, cwd=self.dir)
        self.assertEqual(1, result.returncode)
        self.assertIn("| work |", result.stdout)

    def test_it_fails_when_origin_cannot_be_read(self):
        self.git(self.work, "remote", "set-url", "origin", os.path.join(self.dir, "missing.git"))
        self.assertEqual(1, self.run_script("repo-state.sh", self.work, cwd=self.dir).returncode)


if __name__ == "__main__":
    unittest.main()
