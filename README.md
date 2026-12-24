# aidlc

Generate editable GitHub Copilot project files with a single offline Go binary.
The four starter templates are embedded, so you can run `aidlc` outside the
source directory. No Git checkout, GitHub account, or GitHub CLI is needed to
create files.

## Build and preview

With Go 1.25 or newer, run from this directory:

```sh
go build -o aidlc ./cmd/aidlc
./aidlc --help
./aidlc new skill check-build --description "Diagnose a failed build" --dry-run
```

Put the binary on your `PATH` to use the following commands from a project root.

| Command | File created |
| --- | --- |
| `aidlc new agent code-reviewer --description "Review Go changes for correctness"` | `.github/agents/code-reviewer.agent.md` |
| `aidlc new skill check-build --description "Diagnose a failed build"` | `.github/skills/check-build/SKILL.md` |
| `aidlc new instructions` | `.github/copilot-instructions.md` |
| `aidlc new instructions --format agents` | `AGENTS.md` |
| `aidlc new workflow repo-summary` | `.github/workflows/repo-summary.md` |

Place flags after the type and any required name. Use 1-64 lowercase ASCII
letters or digits with optional single hyphens between groups. For agents and
skills, `--description` accepts one nonblank line (up to 1,024 characters for a
skill). Omit it for an editable description based on the name.

- `--dir ./project` targets an existing directory instead of the current one.
  Missing subdirectories are created as needed.
- `--dry-run` prints the Markdown to stdout and its destination to stderr,
  without creating files or directories.
- Existing destinations stop both preview and creation. Edit or move the
  existing file first. Exit codes are `0` for success or help, `2` for usage
  errors, and `1` for generation or filesystem errors.

## Customize the starters

Edit the generated files before sharing them. Give an
[agent](https://docs.github.com/en/copilot/reference/custom-agents-configuration)
a specific role and review its requested tools (`read` and `search` by default).
For a [skill](https://agentskills.io/specification), describe when to use it and
replace the example steps with the actual procedure. Keep its name identical
to its directory. In [project instructions](https://docs.github.com/en/copilot/how-tos/copilot-on-github/customize-copilot/add-custom-instructions/add-repository-instructions),
replace the prompts with project facts and verified build and test commands.
`--format copilot` is the default; `--format agents` uses the same content in
`AGENTS.md` for clients that support it.

## Compile a workflow separately

The workflow starter runs manually, reads the README, and reports findings in
the run summary. It requests read access to repository contents and disables
issue creation and failure reports as issues. Change the task to suit your
project, then use the [GitHub Agentic Workflows extension](https://github.github.com/gh-aw/setup/cli/)
from the target repository root:

```sh
gh aw compile repo-summary
```

Review `.github/workflows/repo-summary.lock.yml`, including the trigger,
permissions, and outputs. The compiler may also update `.gitattributes` and
`.github/aw/actions-lock.json`. Review those changes and commit the Markdown
source and generated lock file together. Recompile after editing.

For manual runs, enable GitHub Actions,
configure [engine authentication](https://github.github.com/gh-aw/reference/auth/),
and merge the workflow into the default branch. `aidlc` does not configure
credentials, compile workflows, or dispatch runs.

## PR test review

This repository's `pr-test-review` workflow looks for Go test gaps in open,
non-draft PRs that GitHub links to a public issue marked **In review** in
[Project #6](https://github.com/users/mikewesthub/projects/6). It takes a fresh
snapshot on every run, so a PR can appear in more than one report. It does
not post comments, reviews, or issues, or run code from the PR.

Configure these Actions secrets before running it:

- `PR_TEST_REVIEW_PROJECT_TOKEN`: a classic PAT with `read:project` from an
  account that can read the board. Do not add `project` or `repo` scopes.
- `COPILOT_GITHUB_TOKEN`: a token for [Copilot engine authentication](https://github.github.com/gh-aw/engines/copilot/).
  Keep this separate from the Projects credential.

After merging to the default branch, run **PR test review** manually in
Actions. The run summary shows whether any PRs qualified and whether any
reviews were incomplete. Download `pr-test-review` from the run's artifacts
for the suggestions. The artifact and run logs are public: they can reveal
which public PRs matched the private board, but should not contain its raw
data. Once the manual run is verified, set the Actions repository variable
`PR_TEST_REVIEW_DAILY` to `true` to enable daily reviews.

After changes, recompile with `gh-aw` v1.4.8 (`gh aw compile pr-test-review`)
and run `python3 -B -m unittest discover -s .github/scripts`.
