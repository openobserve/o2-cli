# Remote e2e fixtures

`remote.sh` renders these files with `__P__` replaced by the run's prefix
(`o2e2e_<UTC timestamp>_<random>`), `__V__` by a version marker, `__FOLDER__` by
a folder of the run, and `__ORG__` by the organization. Every object they
describe has a name or title that starts with the prefix, reads only streams
the run created, and is created disabled; destinations point at example.com.
