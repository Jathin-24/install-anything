# Roadmap (after v1)

**v1 (this repo)** - presets + scanner + planner + safe executor + pip-style commands + self-upgrade, Linux/macOS/Windows/WSL.

## v2 ideas, in the order I would build them
1. **Errors explained (LLM `Advisor`).** `executor.Advisor` already exists: when a step fails it receives the plan, the failed
   command, the error and the last 4 KB of output. Implement `Diagnose()` with an LLM that returns a suggestion shown to the user.
   Keep it advisory at first (suggest, user approves). Never let model output run unreviewed: any fix command should
   go through the same plan -> confirm -> run path, built only from the allow-listed package managers.
2. **Preventive checks.** Before running, check disk space, network, held apt locks, missing sudo; warn early.
3. **Native Windows polish.** Admin elevation detection, PATH refresh after install.
4. **Rollback.** Record what each step changed and offer `ia undo`.
5. **Community registry.** A git repo of presets; `ia search --remote`, `ia install <name>` fetching signed presets.
6. **Natural language.** "install a python dev setup" -> a list of presets, shown as a plan for approval.
7. **Bundles.** `ia install @web-dev` = git + node + docker + vscode.
