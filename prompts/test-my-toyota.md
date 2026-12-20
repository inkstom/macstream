# Prompt: test MacStream on my Toyota and report it

Paste this into a coding agent (Claude Code, Codex, Cursor) opened in a clone of this repo.

---

Help me test MacStream on my Toyota and file a compatibility report. Read `README.md` and `CONTRIBUTING.md` first and follow them.

1. Check prerequisites: macOS, Go 1.23 or newer (`go version`), and the Xcode command-line tools (`xcode-select -p`). Tell me what is missing and how to install it. Don't install anything without asking.
2. Run `./script/check.sh`. If it fails on a clean clone, stop and show me the error; that is a bug report of its own.
3. Ask me for my model year, model, trim, market, powertrain, adapter, and adapter firmware. Don't ask for my VIN.
4. Open `dist/MacStream.app` and walk me through these steps one at a time. Don't run them yourself:
   - Connect, choose **Toyota · Standard OBD-II**, and run **Go > Search and Actions… > Run Health Check**.
   - Open **Live Data** with the engine idling and note which readings appear.
   - In **Saved Data**, select the health check and choose **Share > Copy for Public Issue**.
   I only read data. Don't suggest Clear Codes, Customize, Active Tests, or another profile.
5. Ask me to paste the copied report. Check it for a full VIN, plate, name, address, or network details, and point out anything that looks personal.
6. Draft the issue under the headings of `.github/ISSUE_TEMPLATE/toyota-compatibility.yml`. Separate readings that worked, negative replies, and timeouts. Mark anything I verified against a gauge or another tool.
7. Show me the full draft. Only after I say it's okay, post it with `gh issue create --repo inkstom/macstream --title "[Toyota] <year> <model>, <market>, <powertrain>" --body-file <draft>`, or give me the form link if `gh` isn't signed in.
