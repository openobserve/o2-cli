# Remote e2e fixtures

`remote.sh` renders these files with `__P__` replaced by the run's prefix
(`o2e2e_<UTC timestamp>_<random>`), `__V__` by a version marker, `__FOLDER__` by
a folder of the run, and `__ORG__` by the organization. Every object they
describe has a name or title that starts with the prefix, reads only streams
the run created, and is created disabled; destinations point at example.com.

`report.json` also takes `__START__` (the first run, in microseconds),
`__DASH__` and `__DFOLDER__` (a dashboard of the run and its folder). Its
report is disabled and has no recipients, so it never runs or sends anything.

`composite.yaml` takes `__RAW__`, the ID of the run's raw alert; its other child
is an `alertRef` to the run's `Alert` document, which the harness puts in the
same file. `slo.yaml` measures only the run's logs stream and is created only
where the account may also read, update and delete SLOs (the harness probes
that first). `synthetic.yaml` takes `__LOC__` (a public location the server
lists as online) and `__PASS__` (a random string made by the run, not a real
credential); the check targets example.com and is created disabled, so it never
runs.

`anomaly.json`, `pattern.json` and `downtime.yaml` are the Enterprise kinds'
fixtures, used by `remote-enterprise.sh` on Cloud and Enterprise only. The
anomaly alert is disabled (never trained or evaluated), trains on one day with
no retraining, and reads only the run's logs stream. The pattern applies only
to a field of the run's stream. `downtime.yaml` takes `__START__` and
`__END__` (RFC 3339, more than 30 days ahead): a one-off window that targets
only the run's own disabled alert, by `alertRef`, and the run's alert folder,
and is cancelled and deleted in teardown. On-call teams, their schedule, policy
and channel are built by the harness on stdin, so the test account's email is
never written to a file; their only member is the test account and their only
channel destination is the run's example.com destination. Incident
integrations are created by flags, recorded by ID, and never listed.
