# cli.d: hooks for the local open source run

`cli.sh` sources every `cli.d/*.sh`, in name order, after its own checks and before it prints the result.

A hook runs inside `cli.sh`, so it has:

- `$port`, `$user`, `$pass`: the throwaway OpenObserve open source server and its root account;
- `$o2`: the CLI binary under test, already configured through `OPENOBSERVE_*` variables;
- `$work`: a scratch directory removed at exit;
- the helpers `ok`, `bad`, `check`, `json`, `expect`, `fails`, `none` and `api`.

Contract:

- A hook only adds checks; it never calls `exit` and never changes the variables above.
- Every object a hook creates on the server starts with a prefix of the hook's own (for example `cli_<feature>_`), and the hook deletes it before it ends.
- Hooks are read-only on remote servers; this directory only runs against the local container.
