package commands

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

// registeredCommand is a command a file adds to the tree without editing root.go
type registeredCommand struct {
	// parent is the name of the top-level command to attach to, "" for a top-level command
	parent string
	ctor   func() *cobra.Command
}

// registeredCommands are added by root.go's init, in registration order, after the built-in commands
var registeredCommands []registeredCommand

// registerCommand queues a command for the tree; use it as var _ = registerCommand("", newXCmd) so it runs before any init
func registerCommand(parent string, ctor func() *cobra.Command) bool {
	registeredCommands = append(registeredCommands, registeredCommand{parent: parent, ctor: ctor})
	return true
}

// registerCRDKind adds a kind to export, apply and diff, keeping crdKinds in apply order
func registerCRDKind(k crdKind) bool {
	if k.kind == "" || k.name == "" || k.plural == "" || k.order <= 0 {
		panic(fmt.Sprintf("registerCRDKind: %q needs kind, name, plural and a positive order", k.kind))
	}
	for _, c := range crdKinds {
		if c.kind == k.kind || c.name == k.name || c.plural == k.plural || c.order == k.order {
			panic(fmt.Sprintf("registerCRDKind: %s clashes with %s", k.kind, c.kind))
		}
	}
	crdKinds = append(crdKinds, k)
	sort.SliceStable(crdKinds, func(i, j int) bool { return crdKinds[i].order < crdKinds[j].order })
	return true
}

// addRegisteredCommands attaches top-level commands first, so a subcommand may name a registered parent from any file
func addRegisteredCommands(root *cobra.Command) {
	for _, r := range registeredCommands {
		if r.parent == "" {
			root.AddCommand(r.ctor())
		}
	}
	for _, r := range registeredCommands {
		if r.parent == "" {
			continue
		}
		var parent *cobra.Command
		for _, c := range root.Commands() {
			if c.Name() == r.parent {
				parent = c
			}
		}
		if parent == nil {
			panic(fmt.Sprintf("registerCommand: no top-level command %q", r.parent))
		}
		parent.AddCommand(r.ctor())
	}
}
