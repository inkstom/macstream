# Prompt: make one change and open a pull request

Paste this into a coding agent opened in your fork of this repo, then add the issue link or the change you want.

---

Make this one change to MacStream: <issue link or one-sentence description>.

1. Read `AGENTS.md` and `CONTRIBUTING.md`, and follow them. Run `git status -sb` and leave unrelated changes alone.
2. Find the closest existing example in the code and follow it. If the change needs a new shared helper, profile format, or contributor rule, stop and tell me so I can raise it in an issue first.
3. For a fix, write a test that fails before the change. For a vehicle-specific request, test that other profiles never send it (`cmd/macstream/profile_darwin_test.go`).
4. Use simulated adapters and Demo only. Don't connect to a vehicle.
5. Run `./script/check.sh` until it passes. Update the README or roadmap if behavior changed.
6. Create a branch, stage only your files, and read `git diff --cached`. Commit with a subject that names the behavior, such as `Keep Tundra settings out of standard OBD-II sessions`.
7. Push the branch and open a pull request with `gh pr create --repo inkstom/macstream --fill-first`, then edit the body to answer `.github/pull_request_template.md`: what changed and why, what you tested (automated, Demo, or vehicle), what you didn't test, and which AI tool wrote what. Leave the review checkboxes unchecked; I check them after reading the diff.
8. Tell me which checks passed, failed, or didn't run.
