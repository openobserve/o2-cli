# remote.d: hooks for the shared remote run

`remote.sh` sources every `remote.d/*.sh`, in name order, after its own checks (including `remote-enterprise.sh`) and before teardown.
They run against shared Cloud, Enterprise and open source organizations, so the safety rules of `remote.sh` apply to them.

A hook runs inside `remote.sh`, so it has:

- `$P`: the run's prefix; `$org`: the organization; `$edition`: `cloud`, `enterprise` or `opensource`;
- `$o2`: the CLI binary under test, configured through `OPENOBSERVE_*` variables; `$work`: the run's scratch directory;
- the helpers `ok`, `bad`, `check`, `fails`, `server`, `cleanjson`, `api` (credentials on stdin, 429 retried every 2 s) and `guard`.

Contract:

- Hooks are read-only on what the run did not create: list, get and export only, and nothing exported is printed.
- Every object a hook creates starts with `$P`, is checked with `guard "$name"` before any delete, and is deleted by the hook; the teardown sweep is the safety net, not the plan.
- Never print credentials, tokens, or the contents of an export of objects the run did not create; count them instead.
- Keep request volume modest: no polling faster than every 2 s.
- A hook never calls `exit` and never changes the variables above; the snapshot taken before the run must still match after teardown.
