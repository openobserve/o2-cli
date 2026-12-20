package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	k8syaml "sigs.k8s.io/yaml"
)

func newFunctionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "function",
		Short: "Manage OpenObserve functions",
		Long:  `Create, update, delete, and test OpenObserve VRL functions.`,
		Example: `  o2 function list                                        # List all functions
  o2 function create -f function.yaml                     # Create from file
  o2 function get my-function                             # Get specific function
  o2 function test my-function --test-file events.json    # Run it against sample events
  o2 function delete my-function                          # Delete function`,
	}

	cmd.AddCommand(newFunctionListCmd())
	cmd.AddCommand(newFunctionCreateCmd())
	cmd.AddCommand(newFunctionGetCmd())
	cmd.AddCommand(newFunctionUpdateCmd())
	cmd.AddCommand(newFunctionDeleteCmd())
	cmd.AddCommand(newFunctionTestCmd())

	return cmd
}

func newFunctionListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List functions",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFunctionList()
		},
	}
}

func runFunctionList() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	// Resolve organization (use override if provided, otherwise use profile org)
	orgName := prof.Organization
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	functionsResp, err := client.ListFunctions(ctx, org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list functions: %v", err))
	}

	items := make([]output.FunctionItem, 0)
	if functionsResp != nil && functionsResp.List != nil {
		for _, f := range functionsResp.List {
			items = append(items, output.FunctionItem{
				Name: f.Name,
			})
		}
	}

	if len(items) == 0 {
		output.PrintWarning("No functions found")
		return nil
	}

	return output.PrintFunctions(items, outputFormat)
}

func newFunctionCreateCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new function",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runFunctionCreate(file)
			}
			return runFunctionCreateRaw(file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "function file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func runFunctionCreateRaw(file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	rawJSON, err := readRawJSON(file)
	if err != nil {
		return fail(err, err.Error())
	}

	var meta struct {
		Name  string `json:"name"`
		OrgID string `json:"org_id"`
	}
	_ = json.Unmarshal(rawJSON, &meta)

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgName := prof.Organization
	if meta.OrgID != "" {
		orgName = meta.OrgID
	}
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	if err := client.CreateFunctionRaw(ctx, org, rawJSON); err != nil {
		return fail(err, fmt.Sprintf("Failed to create function: %v", err))
	}

	name := meta.Name
	if name == "" {
		name = file
	}
	output.PrintSuccess(fmt.Sprintf("Function '%s' created successfully", name))
	return nil
}

func runFunctionCreate(file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	functionData, err := parseFunctionFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse function file: %v", err))
	}

	client := newClient(prof)

	// Priority: 1) --org flag, 2) org from YAML, 3) profile org
	orgName := prof.Organization
	if functionData.Spec.Org != "" {
		orgName = functionData.Spec.Org
	}
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	err = client.CreateFunction(ctx, org, functionData)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to create function: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Function '%s' created successfully", functionData.Spec.Name))
	return nil
}

func newFunctionGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <function-name>",
		Short: "Get a function by name",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			functionName := args[0]
			return runFunctionGet(functionName)
		},
	}
}

func runFunctionGet(functionName string) error {
	if outputFormat == "crd" {
		return runGetCRD("function", functionName, "", "")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgName := prof.Organization
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	function, err := client.GetFunctionByName(ctx, org, functionName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get function: %v", err))
	}

	item := output.FunctionItem{
		Name: function.Name,
	}

	items := []output.FunctionItem{item}
	return output.PrintFunctions(items, outputFormat)
}

func newFunctionUpdateCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:   "update [function-name]",
		Short: "Update a function (name optional if in file)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}

			var functionName string
			if len(args) > 0 {
				functionName = args[0]
			}

			return pick(crd, func() error { return runFunctionUpdate(functionName, file) }, func() error { return runFunctionUpdateRaw(functionName, file) })
		},
	}

	addFileFlags(cmd, &file, &crd, "function")

	return cmd
}

func runFunctionUpdate(functionName, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	functionData, err := parseFunctionFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse function file: %v", err))
	}

	if functionName == "" {
		functionName = functionData.Spec.Name
		if functionName == "" {
			return fmt.Errorf("function name not found in file and not provided as argument")
		}
	}

	client := newClient(prof)

	// Priority: 1) --org flag, 2) org from YAML, 3) profile org
	orgName := prof.Organization
	if functionData.Spec.Org != "" {
		orgName = functionData.Spec.Org
	}
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	err = client.UpdateFunction(ctx, org, functionName, functionData)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to update function: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Function '%s' updated successfully", functionName))
	return nil
}

func newFunctionDeleteCmd() *cobra.Command {
	var file string

	cmd := &cobra.Command{
		Use:   "delete [function-name]",
		Short: "Delete a function (by name or from file)",
		Long:  longDeleteFunction,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var functionName string
			if len(args) > 0 {
				functionName = args[0]
			} else if file != "" {
				functionData, err := parseFunctionFile(file)
				if err != nil {
					return fmt.Errorf("failed to parse function file: %w", err)
				}
				functionName = functionData.Spec.Name
			} else {
				return fmt.Errorf("either function name or --file must be provided")
			}

			return runFunctionDelete(functionName)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract function name from file")

	return cmd
}

func runFunctionDelete(functionName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgName := prof.Organization
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	err = client.DeleteFunction(ctx, org, functionName)
	if err != nil {
		return fail(err, functionDeleteFailure(ctx, client, org, functionName, err))
	}

	output.PrintSuccess(fmt.Sprintf("Function '%s' deleted successfully", functionName))
	return nil
}

// parseFunctionFile parses a function YAML file
// Supports both simple CLI format and full Kubernetes resource format
func parseFunctionFile(file string) (*o2types.OpenObserveFunction, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// Try parsing as simple format first
	var simpleFunction struct {
		Name     string `yaml:"name"`
		Function string `yaml:"function"`
	}

	if err := yaml.Unmarshal(data, &simpleFunction); err == nil && simpleFunction.Name != "" {
		// Simple format detected
		function := &o2types.OpenObserveFunction{}
		function.Spec.Name = simpleFunction.Name
		function.Spec.Function = simpleFunction.Function
		return function, nil
	}

	// Try full Kubernetes resource format
	var function o2types.OpenObserveFunction
	// The API types carry JSON tags only, so yaml.v3 would drop camelCase fields such as transType.
	if err := k8syaml.Unmarshal(data, &function); err != nil {
		return nil, fmt.Errorf("failed to parse YAML (tried both simple and K8s formats): %w", err)
	}

	return &function, nil
}

func newFunctionTestCmd() *cobra.Command {
	var eventsFile string

	cmd := &cobra.Command{
		Use:   "test <function-name>",
		Short: "Run a saved function against sample events",
		Long: `Run a saved function against sample events and report per-event errors.

The events file holds a JSON array of event objects, or a single object.`,
		Example: `  o2 function test my-function --test-file events.json`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFunctionTest(args[0], eventsFile)
		},
	}

	cmd.Flags().StringVar(&eventsFile, "test-file", "", "JSON file with test events (required)")
	_ = cmd.MarkFlagRequired("test-file")

	return cmd
}

func runFunctionTest(functionName, eventsFile string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	events, err := readTestEvents(eventsFile)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to read test events: %v", err))
	}

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	org, err := resolveOrg(ctx, client, prof.Organization)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	function, err := client.GetFunctionByName(ctx, org, functionName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get function: %v", err))
	}

	result, err := client.TestFunctionWithType(ctx, org, function.Function, function.TransType, events)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to test function: %v", err))
	}
	fmt.Fprintln(output.Stdout, result)
	return nil
}

// readTestEvents loads a JSON array of events, or a single event object
func readTestEvents(file string) ([]interface{}, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var events []interface{}
	if err := json.Unmarshal(data, &events); err == nil {
		return events, nil
	}
	var single map[string]interface{}
	if err := json.Unmarshal(data, &single); err != nil {
		return nil, fmt.Errorf("%s must hold a JSON array of events or one event object: %w", file, err)
	}
	return []interface{}{single}, nil
}

// functionDeleteFailure explains a refused delete, listing the pipelines that still use the function
func functionDeleteFailure(ctx context.Context, client *openobserve.Client, org, functionName string, err error) string {
	deps, depErr := client.GetFunctionDependencies(ctx, org, functionName)
	if depErr != nil || len(deps) == 0 {
		return fmt.Sprintf("Failed to delete function: %v", err)
	}
	names := make([]string, 0, len(deps))
	for _, d := range deps {
		names = append(names, d.Name)
	}
	return fmt.Sprintf("Function '%s' is used by pipelines %s; remove it from them before deleting", functionName, strings.Join(names, ", "))
}
