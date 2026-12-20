# Working on MacStream

Read [CONTRIBUTING.md](CONTRIBUTING.md) before editing. Check `git status -sb` and leave unrelated changes alone.

- The Go worker owns session state. Enforce vehicle restrictions in [the profile checks](cmd/macstream/profile_darwin.go), not just in the AppKit UI. Test that [unrelated profiles never send the request](cmd/macstream/profile_darwin_test.go).
- Use simulated adapters by default. Get explicit permission for each live vehicle operation. Permission to read does not cover clearing codes, changing settings, or running Active Tests.
- Fix generated data in its generator under `script/`. If the source catalog is missing, report that instead of guessing values.

Run `./script/check.sh` until it passes. [Make one change](prompts/make-a-change.md) is the full flow from issue to pull request. Review the staged diff and remove unrelated edits. Report what you tested and what you skipped. Leave the [human review checkboxes](.github/pull_request_template.md) unchecked.
