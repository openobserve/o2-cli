# OpenObserve CLI skill

A Claude skill for driving [`o2`](https://github.com/openobserve/o2-cli), the
OpenObserve command-line interface: creating and changing dashboards, alerts,
templates, destinations, pipelines, functions and folders, configuring
connections, and decoding errors.

The rules in it come from the CLI's code and tests, and the commands were run
against a live OpenObserve server.

## Installing

Copy the folder into your skills directory:

```bash
# For your user, available in every project
mkdir -p ~/.claude/skills
cp -r skills/openobserve-cli ~/.claude/skills/

# Or for one repository, shared with everyone who clones it
mkdir -p .claude/skills
cp -r skills/openobserve-cli .claude/skills/
```

Claude loads `SKILL.md` when a task looks like it involves `o2`, and pulls in
the reference files it needs from there. You can also invoke it by name.

## What is in it

```
openobserve-cli/
├── SKILL.md                     entry point: connection, command shape, identifiers, rules
└── references/
    ├── commands-by-task.md      recipes for every resource
    ├── authentication.md        precedence, credential rules, service accounts
    ├── files-and-formats.md     raw API JSON, CRD YAML, short form, precedence
    └── errors.md                error strings, causes and fixes
```

## Keeping it current

When the CLI gains a command or a flag:

1. Update the tables in `SKILL.md` and `references/commands-by-task.md`.
2. Add the new failure mode to `references/errors.md` with the exact message
   fragment.
3. Run `go test ./internal/commands -run TestDocumentedExamples`: it parses
   every `o2 ...` line in these files against the command tree.
