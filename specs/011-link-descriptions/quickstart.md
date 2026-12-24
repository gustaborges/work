# Quickstart: validating link descriptions

## Automated

```sh
# repo_work
GIT_CONFIG_GLOBAL=/dev/null make test
make lint

# repo_work-cli-marketplace
python3 -m unittest discover -s tests
```

## By hand, without touching your real Works

```sh
export HOME=$(mktemp -d) GIT_CONFIG_GLOBAL=/dev/null
make build                                   # in repo_work
./bin/work plugin marketplace add <path to the marketplace worktree>
./bin/work plugin add github@work
```

`GH_TOKEN` must be set for `gh` to work under the temporary home.

1. `work start` a repository that has a branch convention, commit on the new branch, push it and
   open a pull request.
2. `work refresh` → one line ending in `new`; `work status .` shows `link-status`.
3. Merge the pull request, `work refresh .` → `merged`, `was open`.
4. `work resume`, then `work archive`: same column on both, `merged` filters the archive list.
5. Set `"link_freshness": "0s"` in `work.json`, open `work resume` and watch a row update in
   place; press Esc while it runs and confirm a prompt exit.
6. `work refresh /tmp` → `is not inside a Work`, exit 21.

See [cli.md](contracts/cli.md), [screens.md](contracts/screens.md) and
[github-pr-linker.md](contracts/github-pr-linker.md) for expected output.
