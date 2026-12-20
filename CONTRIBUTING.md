# Contributing to MacStream

One pull request should answer one question. “Does this decoder reject a short reply?” is easy to review. A new decoder, a redesigned dashboard, and a new adapter in the same patch are not.

Search [issues](https://github.com/inkstom/macstream/issues) and [open PRs](https://github.com/inkstom/macstream/pulls) first. If you tested the same vehicle, add your results to the existing report. Otherwise, use the [Toyota compatibility form](https://github.com/inkstom/macstream/issues/new?template=toyota-compatibility.yml).

## Keep the change small

- Follow the closest working example. Discuss new shared helpers, profile formats, or changes to contributor rules before building features on them.
- If the handwritten diff runs past a few hundred lines, split it or explain why it belongs together. Keep generated changes in a separate commit. Leave dependent PRs in draft until their prerequisites merge.
- For a fix, add a test that fails before the change. Leave unrelated cleanup out. Update the existing docs when behavior changes.

## Show what the vehicle did

For a [new Toyota profile](MACSTREAM_INTERFACE_ROADMAP.md#adding-a-toyota-profile), start with reads. Give the year, model, market, powertrain, adapter, and firmware. Say which evidence you have:

- **Catalog only:** the field appears in a definition.
- **Vehicle replied:** the ECU returned data. A timeout or negative reply is a separate result.
- **Physically verified:** the value followed a controlled change or matched an independent measurement. Describe the check.

For example, a mirror switch bit changing from `0` to `1` and back can verify the input. It says nothing about whether MacStream can move the mirror.

Never publish VINs, raw logs, saved sessions, or vendor databases. Reduce a capture to the smallest redacted test fixture that reproduces the behavior.

## Before opening a PR

On macOS with Go 1.23 or newer and the Xcode command-line tools, run these for code changes:

```sh
go vet ./...
go test -race -count=1 ./...
./script/build_and_run.sh --build-only
```

Format the Go files you touched. For UI changes, open `dist/MacStream.app` and exercise the changed workflow. For docs alone, check the links and any commands you changed.

Read the staged diff before committing. Use a subject that names the behavior, such as `Keep Tundra settings out of standard OBD-II sessions`. In the PR, explain the problem, what changed, what you tested, and what remains untested.

## Using AI tools

AI tools are welcome. Name the tool and what it wrote in the PR. As the submitter, read every line, run the relevant checks yourself, and be ready to explain the result. Only you can check the review boxes.

If you're a coding agent:

- Work from the issue and the existing code. Don't introduce a framework for hypothetical models or narrate the diff in comments.
- Keep vehicle-specific requests behind the profile checks in Go. Hiding a button isn't enough. Test that [other profiles never send the request](cmd/macstream/profile_darwin_test.go).
- Use simulated adapters unless the owner explicitly authorizes a particular vehicle operation. Permission to read doesn't cover clearing codes, changing settings, or running Active Tests.
- Stage only your changes. Check `git diff --cached` and `git diff --cached --check`. Report which checks passed, failed, or didn't run. Never present Demo results as vehicle evidence.
