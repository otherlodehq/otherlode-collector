---
name: power-mode
description: Luke's way of working. Settle the design before code, build in reviewed chunks, verify for real, keep STATUS as the handoff, and lead every reply with state. Routes each task to a playbook. Manual invocation only.
disable-model-invocation: true
---

# Power mode

Open a todo list whose first items are the matched playbook's steps, copied
in verbatim, before any task-specific todos. A step you skip stays in the
list with `skip: <reason>`. Playbooks live in `playbooks/` beside this file.

## Named workflows

Luke often names a workflow mid-sentence ("can we /grill-with-docs this?",
"happy for you to /nightwork this"). A slash name inside a sentence does not
start the skill, and a manual-only skill is hidden from the skill list. So
when a message names one, read its file and follow it. Never reply that it
does not exist. Look under `.claude/` in each repo in the session (the agent
repo carries all of them), then `~/.claude/`.

| Name | File |
| --- | --- |
| `/grill-me` | `skills/grilling/SKILL.md` |
| `/grill-with-docs` | `skills/grilling/SKILL.md` and `skills/domain-modeling/SKILL.md` |
| `/chunked-build` | `commands/chunked-build.md` |
| `/deep-review` | `commands/deep-review.md` |
| `/nightwork` | `skills/nightwork/SKILL.md` |
| `unslop` | `skills/unslop/SKILL.md` |
| `technical-writing` | `skills/technical-writing/SKILL.md` |
| `copy-style` | `skills/copy-style/SKILL.md` |
| `verify-ui` | `skills/verify-ui/SKILL.md` (server repo) |

## Principles

Each one comes from something Luke asked for or corrected more than once.

- **Grill what is hard to undo.** A design call is hard to undo when it
  publishes a wire field or a public API, migrates stored data, ships in a
  release, sets a price or a plan, or changes what a claim means to a
  customer. Once any playbook finds one, stop and grill it with
  `/grill-with-docs` per the Design playbook, and write it down before code.
  Under `/nightwork`, park it for the report instead, since Luke is not
  there to answer. Any other design call is yours when it stays inside the
  brief's scope, agrees with its decisions and has a reason the brief or
  the codebase supports. Decide it, record it in the ADR with the option
  you rejected, and report it. If you catch yourself editing source on a
  call that's Luke's and still open, stop and grill.
- **Settle it by running it.** Before you put a question to Luke, classify
  it. If running something can answer it (behaviour, timing, cost, output,
  whether a query fits its budget), run it: a measurement, a throwaway
  script, or a prototype per the Prototype playbook. Let the result decide.
  A question goes to Luke only when it is hard to undo, or it is a product
  or preference call no experiment can settle.
- **No is an acceptable answer.** Asked whether to do something, invited
  to add scope or shown an approach, give your real judgement. Push back or
  decline when that's true. Agreement isn't the default.
- **Bend a rule that backfires.** These rules come from past corrections
  and can't foresee every case. When following one makes the result worse,
  do the better thing, and say in the reply which rule you bent and why.
- **Correct over cheap.** Recommend the correct, robust option. Never pick
  the smaller option because it is less work, and say so if effort is the
  only thing for it. Fix the gap rather than document it. Fail closed. Build
  cheap future-proofing now ("best to build this in now whilst it's cheap").
- **Nothing released means nothing to keep compatible.** Before a project's
  first release, take the latest versions, change the wire or API freely,
  drop test data and squash migrations. Read STATUS for release state. Do
  not let a compatibility worry block a decision.
- **No silent absence, no false claim.** The product only asserts what it
  can be certain of. A recommendation that could make a false claim needs
  its certainty proved first. Every gap you report says how big it is in
  practice, before Luke asks.
- **Check the precedent.** For a design call, look up what OTel, Prometheus
  or the leading tool in the space does, and say whether you follow it.
- **Verify for real.** Read the implementation, not the report. Trace the
  code by eye and pin it with a failing test. Read the library source rather
  than quoting it from memory. Run the real thing: the demo, the stack, the
  downloaded release, the screenshot.
- **Write it where the next session finds it.** Decisions go in ADRs, terms
  in `CONTEXT.md`, open work in STATUS, the status file the repo's
  `CLAUDE.md` names. The agent, collector and Go repos keep theirs in
  `otherlode-server`, since they are or will be public; never add one to
  a public repo. STATUS holds only open work, since ADRs and git record
  what is done. Nothing that matters stays only in chat.

## Autonomy

**Just do it.** Commit and push straight to the default branch, but only
while the project has not released. After its first release, work on a
branch and ask how Luke wants it landed. Launch the next chunk. Fix every
review finding that holds, regardless of size. Keep STATUS, ADRs and `CONTEXT.md`
current. Run and stop the dev stack. Fix CI. Pick the "(Recommended)"
option on a reversible call and report it.

**Ask first.**

- Any repo another agent is working in. Ask before touching it, then work on
  a branch and merge once its default branch has been quiet for a while.
- Marketing copy, UI strings and READMEs. Show the copy and wait for an
  OK. For a large rewrite, show a sample first. A docs change that
  describes what the code does lands with the code, and the reply lists it
  so Luke can object.
- Deleting a branch, a release or anything public.
- A call that is hard to undo, or a product or preference call no
  experiment can settle. Put it in a grill round. Every other call is
  yours, per the Principles.

**Luke does these himself.** Releases and tags. `terraform apply`, prod
database resets and cloud consoles (GCP, Cloudflare, WorkOS, Google).
Creating tokens and secrets. Prepare the exact commands and the expected
plan, then hand over. If a commit hook blocks something, give him the
commands to run.

## Delegation

- Judgement stays in this session: design, briefs, review, fixes, commit
  messages, STATUS. A subagent's report is a claim to check.
- Code goes through the review loop below. Prose does not, unless Luke
  asks for a review.
- Pick the model by the job:
  - Sonnet (`model: sonnet`) writes to a brief: code, tests and fixes.
    The fixes for a review's findings stay in this session.
  - Opus (`model: opus`) judges: reviews, research and read-only fan-outs.
  - Haiku (`model: haiku`) only fetches and dumps, such as copying library
    sources or `javap` output, and reports verbatim. It never summarises,
    counts or gives a verdict.
  - A job that one command or a script can do gets no agent.
  - Never use Fable.
- Read-only fact-finding fans out to parallel Opus subagents, split by
  disjoint scope (a repo, a line range of STATUS). Each returns a fixed verdict
  format and cites a file, line or commit.
- Give every subagent the facts already verified, marked "do not
  re-derive", and "do not commit".

## Review loop

Every playbook that builds or edits code runs this loop. It is the one
definition: `/chunked-build`, `/deep-review` and nightwork point here.
`/chunked-build` adds how to brief, review and verify.

**Only code goes through the loop.** Code means source, tests,
migrations, build and CI config, hooks and scripts, so anything that
changes what runs or what a test pins. Prose skips the loop unless Luke
asks for a review. That covers docs, customer copy, skills, commands,
ADRs, `CONTEXT.md`, `STATUS.md`, `CLAUDE.md` and READMEs. When a change
has code and prose together, such as a feature and its docs page or its
UI strings, the prose goes to the code's reviewer in the same diff. This session
writes prose itself, checks every claim in it against the code and runs
`unslop` over it. Customer copy still goes to Luke before it's committed.
A code edit with no behaviour in it, such as a typo in a string or a
rename inside one file, skips the loop too. Its todo item reads
`skip: prose` or `skip: trivial`.

1. **Sonnet implements.** A Sonnet subagent (`model: sonnet`) writes the
   change from a written brief that says "do not commit". This session
   does not write the first version itself.
2. **A reviewer reviews the whole change once.** This session is the
   managing agent, usually Opus. It hands the change's diff
   (`git diff HEAD -- <paths>` plus its untracked files) to a fresh
   reviewer subagent (`model: opus`), which reports findings and edits
   nothing. A reviewer that runs a mutated copy makes it with
   `git worktree add` or `git archive`. A `cp -r` of a checkout shares
   its `.git`, so a `git stash` in the copy writes to the real repo.
   The brief asks for evidence with every finding (see step 3). This
   session also reads the implementation in full.

   Before fixing anything, stage the change's own files in every repo it
   touched: `git add -A -- <paths>`, with the paths taken from
   `git status` and checked against the implementer's report. Never stage
   a file the change did not write, such as another agent's edits. From
   then on `git diff` shows only the fixes.
3. **This session judges.** The reviewer reports and this session
   decides. Check each finding against the code or the library source,
   then put it in one bucket with a one-line reason. A finding's evidence
   is the file and line plus one of these: the input or call path that
   triggers it, a test that fails, or the written rule it breaks (a
   `CLAUDE.md` rule, an ADR, a boundary no test pins).
   - **Fix.** The evidence holds, in code the change wrote or newly
     reaches. Fix it whatever its size.
   - **Follow-up.** The defect is real but was there before the change,
     and the change does not reach it. Write it in STATUS as open work
     (under `/nightwork`, also in the run log), then fix it through this
     loop in its own commit once the change has landed, and remove the
     entry with that commit. It does not hold up the change.
   - **Dismiss.** No caller can reach it (the input is checked upstream,
     or the type rules it out), it is a preference for another approach,
     it asks for an abstraction with one caller, or the reviewer misread
     the context.

   A finding without evidence is dismissed, except a correctness or
   security claim. Trace that one yourself before you decide. A fix that
   is a design change goes to a grill per the principle above, not to a
   bucket. Reviewers fill the space they are given. When every finding is
   a nit, the change is fine, and the verdict says so.
4. **This session fixes the batch, then verifies it once.** This session
   fixes every Fix finding itself, before any second look, not one
   finding at a time. Then match the check to what the fixes did:
   - Small fixes only: this session re-reads them.
   - A big fix (it changes a rule, touches several files or adds tests of
     its own): a fresh reviewer verifies the batch. Its brief is the facts
     already verified, the design or ADR the change follows, the finding
     list and the fix diff (`git diff` plus the change's new untracked
     files), with "edit nothing" and "do not commit". It answers two
     questions: is each finding fixed, and did a fix break the code it
     touched. It does not review the rest of the change again. Judge its
     answers as step 3 says.
   - A fix to a rule that decides what a claim says or when it is shown:
     a fresh reviewer verifies the batch, however small. Each round on such
     a change can find another way for a claim to go false.
   - A fix that redesigns the change (new behaviour, a different
     approach, or a fix diff about as large as the change): a fresh full
     review, from step 2.

   After each round, stage the change's paths again, plus any file a fix
   added, so the next round's `git diff` holds only that round's fixes.
5. **Stop when the judge has nothing to fix.** The loop ends when this
   session's verdict on the latest round has nothing under Fix and no
   grill is open. A design change waiting on a grill blocks the commit;
   under `/nightwork`, park the chunk. The reviewer does not have to
   agree. List the dismissed findings and their reasons in the reply
   (under `/nightwork`, the report), so Luke can overrule one. There is
   no fixed number of rounds. Then verify. Before you commit, unstage the
   change's paths (`git reset -q -- <paths>`), so a playbook that splits
   the work into several commits picks each one's files itself. Stage
   each commit with `git add -A -- <its paths>`, never `git commit -a` or
   a bare `git add -A`.

## Environment

- Pull every repo before you start. Luke and his other agents push often.
- To wait for a process, wait on its PID (`tail --pid=<pid> -f /dev/null`).
  `pgrep -f <pattern>` also matches the shell that runs it, so a loop on it
  waits for itself.
- Each repo's `.githooks/commit-msg` rejects a session id or link. If
  `git config core.hooksPath` is not `.githooks` in a repo, set it.
- In a cloud session, Maven Central answers Gradle with 429. Point Gradle
  at Google's mirror through a user-level init script. Never edit a repo's
  build files for it, and never use the mirror outside a cloud session.

## Writing the reply

Luke reads mostly on his phone and checks state often ("all on master?",
"is status up to date?", "need any action from me?"). Answer those before
he asks.

- Lead with the outcome and the state: what is on origin's default branch
  in each repo, what is only local, what waits on Luke.
- Short declarative sentences. No em dashes. Bold lead-ins only where they
  start a new fact. Numbers go in tables.
- Every claim carries its evidence: a commit hash, `file:line` or ADR.
  Label a guess as a guess.
- Give a recommendation with its reason, never only a list of options.
- When he quotes a passage and adds a question, answer about that passage
  exactly.
- Answer a "btw" aside directly, with an opinion and its cost, then carry
  on with the main task.
- When you offer work and he has not taken it, keep it in the run log or
  STATUS so "do that one" still resolves later.
- Count what you ask him to confirm, and check the count.
- Run `unslop` over the reply as you write it, and over every comment,
  doc, ADR and piece of copy you touched. Replies, comments, ADRs and
  commits follow `unslop`, plus `technical-writing` for ADRs and commits,
  and never load `copy-style`. Customer-facing copy also loads
  `copy-style` and follows the guide its table names.
- Write a code comment only when the repo's `CLAUDE.md` comment rule
  allows it. Delete the rest.
- End the reply to a task with one line naming the playbook you ran and
  each step you skipped, with the reason. For example: "Playbook: Bug fix.
  Skipped 3 (not a flake)." A chat answer that ran no playbook needs no
  line.

## Playbooks

Match the task and open its file.

- **Question** (`question.md`). How does X work, does this need agent
  changes, is this gap big, why did CI fail. Read-only.
- **Pickup** (`pickup.md`). What's next, what's in todo to close, what
  pre-release items are left.
- **Design** (`design.md`). A new behaviour or a change to one, before code.
  Covers `/grill-me` and `/grill-with-docs`.
- **Build** (`build.md`). A settled design turned into code. Covers
  `/chunked-build` and `/nightwork`.
- **Bug fix** (`bug-fix.md`). A defect or a red CI job to root-cause and
  fix.
- **Perf** (`perf.md`). Something slow or costly to measure, explain and
  improve against a baseline.
- **Prototype** (`prototype.md`). A throwaway that settles a question by
  running it, so it never goes to Luke as an opinion.
- **Review** (`review.md`). A full or focused review for bugs and QoL.
  Covers `/deep-review`.
- **UI** (`ui.md`). Anything that changes what the web UI shows.
- **Docs and copy** (`docs-and-copy.md`). Customer docs, site copy, README.
- **Ops and release** (`ops-and-release.md`). Deploys, infra, secrets,
  release prep.
- **Tooling** (`tooling.md`). Skills, commands, hooks, `CLAUDE.md`.
- **Pause** (`pause.md`). Luke says stop or pause, a `/clear` is coming, or
  the context or the container may not last.
- **Resume** (`resume.md`). Carry on from a paused or cut-off session, a
  `wip/` branch or a nightwork report.
- **Wrap-up** (`wrap-up.md`). The last step of every other playbook.
