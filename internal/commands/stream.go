package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	o2plan "github.com/openobserve/o2-k8s-operator/v2/pkg/plan"
	"github.com/spf13/cobra"
	k8syaml "sigs.k8s.io/yaml"
)

// streamTypeHelp lists the stream types the server accepts
const streamTypeHelp = "stream type (logs, metrics, traces, metadata)"

// listedStreamTypes are the types 'stream list' and 'export' read when no type is given
var listedStreamTypes = []string{"logs", "metrics", "traces"}

// streamNamePattern matches the names OpenObserve stores unchanged; it rewrites any other character to _
var streamNamePattern = regexp.MustCompile(`^[A-Za-z0-9_:]+$`)

// ignoredStreamKeys are settings the server maintains, which a settings file may carry but never sets
var ignoredStreamKeys = map[string]bool{
	"index_updated_at": true, "index_fields_updated_at": true, "storage_type": true, "is_llm_stream": true,
}

// streamFileOptions say where the desired settings of a stream come from
type streamFileOptions struct {
	file       string
	crd        bool
	streamType string
	// typeSet is true when --type was given, so it must agree with a CRD file's streamType
	typeSet bool
}

func newStreamCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "stream",
		Short: "List streams and manage their settings",
		Long:  longStream,
	}
	cmd.AddCommand(newStreamListCmd())
	cmd.AddCommand(newStreamGetCmd())
	cmd.AddCommand(newStreamCreateCmd())
	cmd.AddCommand(newStreamUpdateSettingsCmd())
	cmd.AddCommand(newStreamDeleteCmd())
	return cmd
}

func newStreamListCmd() *cobra.Command {
	var streamType, prefix string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List streams with their size and retention",
		Long: `List the organization's logs, metrics and traces streams, or the streams of one
type with --type. With -o json or -o yaml every stream's settings are printed too.

COMPRESSED_MB is the stored size and LAST_DATA the newest record's time, in RFC
3339 UTC (last_data in -o json). Like DOCS and SIZE_MB they count persisted
files only, so they lag ingestion by a few minutes; - means the stream holds no
persisted data yet, or the server reports no statistics for it.`,
		Example: `  o2 stream list
  o2 stream list --type metrics --name-prefix k8s_ -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStreamList(streamType, prefix)
		},
	}
	cmd.Flags().StringVarP(&streamType, "type", "t", "", streamTypeHelp+"; default: logs, metrics and traces")
	cmd.Flags().StringVar(&prefix, "name-prefix", "", "only streams whose name starts with this")
	return cmd
}

func newStreamGetCmd() *cobra.Command {
	var streamType string
	cmd := &cobra.Command{
		Use:   "get <stream-name>",
		Short: "Show a stream's settings and size",
		Long: `Show a stream's settings, its stored size and the time of its newest persisted
record, as 'o2 stream list' shows them. With -o crd the stream is printed as the
Stream CRD the OpenObserve operator applies, which 'o2 stream update-settings
--crd' and 'o2 apply --crd' also read.`,
		Example: `  o2 stream get app_logs
  o2 stream get k8s_cpu --type metrics -o json
  o2 stream get app_logs -o crd > app_logs.yaml`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStreamGet(args[0], streamType)
		},
	}
	cmd.Flags().StringVarP(&streamType, "type", "t", "logs", streamTypeHelp)
	return cmd
}

func newStreamCreateCmd() *cobra.Command {
	var opts streamFileOptions
	cmd := &cobra.Command{
		Use:   "create [stream-name]",
		Short: "Create an empty stream, optionally with settings",
		Long:  longStreamCreate,
		Example: `  o2 stream create app_logs
  o2 stream create k8s_events --type logs -f settings.json
  o2 stream create -f stream.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.typeSet = cmd.Flags().Changed("type")
			return runStreamCreate(args, opts)
		},
	}
	addStreamFileFlags(cmd, &opts, "settings to give the new stream")
	return cmd
}

func newStreamUpdateSettingsCmd() *cobra.Command {
	var opts streamFileOptions
	cmd := &cobra.Command{
		Use:   "update-settings [stream-name]",
		Short: "Change a stream's settings to match a file",
		Long:  longStreamUpdateSettings,
		Example: `  o2 stream update-settings app_logs -f settings.json
  o2 stream update-settings -f stream.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.typeSet = cmd.Flags().Changed("type")
			if opts.file == "" {
				return fmt.Errorf("give the settings with -f")
			}
			return runStreamUpdateSettings(args, opts)
		},
	}
	addStreamFileFlags(cmd, &opts, "settings file (required)")
	return cmd
}

func newStreamDeleteCmd() *cobra.Command {
	var streamType string
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <stream-name>",
		Short: "Delete a stream and all of its data",
		Long: `Delete a stream together with all of its data. This cannot be undone, so the
command refuses to run without --yes. The server removes the data in the
background, so the stream can still be listed for a short while.`,
		Example: `  o2 stream delete old_logs --yes
  o2 stream delete old_cpu --type metrics --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				return fmt.Errorf("deleting stream '%s' also deletes all of its data; pass --yes to confirm", args[0])
			}
			return runStreamDelete(args[0], streamType)
		},
	}
	cmd.Flags().StringVarP(&streamType, "type", "t", "logs", streamTypeHelp)
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm that the stream and its data are to be deleted")
	return cmd
}

// addStreamFileFlags adds --type, -f and --crd
func addStreamFileFlags(cmd *cobra.Command, opts *streamFileOptions, fileHelp string) {
	cmd.Flags().StringVarP(&opts.streamType, "type", "t", "logs", streamTypeHelp)
	cmd.Flags().StringVarP(&opts.file, "file", "f", "", fileHelp+": settings JSON, or a Stream CRD with --crd")
	cmd.Flags().BoolVar(&opts.crd, "crd", false, "read --file as a Stream CRD (YAML)")
}

func runStreamList(streamType, prefix string) error {
	if err := checkListFormat(); err != nil {
		return err
	}
	types := listedStreamTypes
	if streamType != "" {
		if err := checkStreamType(streamType); err != nil {
			return err
		}
		types = []string{streamType}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	var items []openobserve.StreamListItem
	for _, t := range types {
		list, err := s.client.ListStreamDetails(ctx, s.org, t)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to list %s streams: %v", t, err))
		}
		for _, item := range list {
			if strings.HasPrefix(item.Name, prefix) {
				items = append(items, item)
			}
		}
	}
	if len(items) == 0 {
		output.PrintWarning("No streams found")
		return nil
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	if outputFormat == "json" || outputFormat == "yaml" {
		objs := make([]map[string]interface{}, len(items))
		for i, item := range items {
			obj, err := withFields(item, map[string]interface{}{"last_data": optionalText(streamLastData(item.Stats))})
			if err != nil {
				return err
			}
			objs[i] = obj
		}
		_, err := printAPIObject(objs)
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "NAME\tTYPE\tDOCS\tSIZE_MB\tRETENTION_DAYS\tCOMPRESSED_MB\tLAST_DATA")
	for _, item := range items {
		retention := "default"
		if item.Settings.DataRetention > 0 {
			retention = fmt.Sprint(item.Settings.DataRetention)
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%.2f\t%s\t%s\t%s\n", item.Name, item.StreamType, item.Stats.DocNum, item.Stats.StorageSize, retention,
			streamCompressedText(item.Stats), dash(streamLastData(item.Stats)))
	}
	return nil
}

func runStreamGet(name, streamType string) error {
	if err := checkStreamType(streamType); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if outputFormat == "crd" {
		e, err := newExporter(ctx, exportOptions{configRef: crdConfigRef, namespace: crdNamespace})
		if err != nil {
			return err
		}
		objs, err := e.streams(name, streamType)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to export stream '%s': %v", name, err))
		}
		if len(objs) == 0 {
			return fail(errors.New("not found"), fmt.Sprintf("%s stream '%s' not found", streamType, name))
		}
		return writeExport(objs, exportOptions{namespace: crdNamespace})
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	details, err := requireStream(ctx, s, streamType, name)
	if err != nil {
		return err
	}
	stats, err := streamListedStats(ctx, s, streamType, details.Name)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to read the size of stream '%s': %v", details.Name, err))
	}
	if outputFormat == "json" || outputFormat == "yaml" {
		extra := map[string]interface{}{"last_data": optionalText(streamLastData(stats))}
		if stats.Reported {
			extra["stats"] = stats
		}
		obj, err := withFields(details, extra)
		if err != nil {
			return err
		}
		_, err = printAPIObject(obj)
		return err
	}
	settings, err := streamSettingsYAML(*details)
	if err != nil {
		return err
	}
	fmt.Fprintf(output.Stdout, "Name:      %s\nType:      %s\nStorage:   %s\nSettings:\n%s", details.Name, details.StreamType, details.StorageType, settings)
	compressed := streamCompressedText(stats)
	if stats.Reported {
		compressed += " MB"
	}
	fmt.Fprintf(output.Stdout, "Compressed: %s\nLast data:  %s\n", compressed, dash(streamLastData(stats)))
	return nil
}

// streamListedStats are the statistics the stream list reports for one stream, read with one list call; unreported when the
// list fails or omits the stream, so the output shows - rather than an error
func streamListedStats(ctx context.Context, s *session, streamType, name string) (openobserve.StreamStats, error) {
	list, err := s.client.ListStreamDetails(ctx, s.org, streamType)
	if err != nil {
		return openobserve.StreamStats{}, liveReadError(err)
	}
	for _, item := range list {
		if item.Name == name && (item.StreamType == "" || item.StreamType == streamType) {
			return item.Stats, nil
		}
	}
	return openobserve.StreamStats{}, nil
}

func runStreamCreate(args []string, opts streamFileOptions) error {
	spec, err := streamSpecFromArgs(args, opts, true)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	existing, err := s.client.GetStreamDetails(ctx, s.org, spec.StreamType, spec.Name)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to look up stream '%s': %v", spec.Name, err))
	}
	if existing != nil {
		return fail(errors.New("stream exists"), fmt.Sprintf("%s stream '%s' already exists; change its settings with 'o2 stream update-settings'", spec.StreamType, existing.Name))
	}
	changed, err := createStream(ctx, s.client, s.org, spec)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to create stream '%s': %v", spec.Name, err))
	}
	msg := fmt.Sprintf("Stream '%s' (%s) created", spec.Name, spec.StreamType)
	if len(changed) > 0 {
		msg += " with " + strings.Join(changed, ", ")
	}
	output.PrintSuccess(msg)
	return nil
}

func runStreamUpdateSettings(args []string, opts streamFileOptions) error {
	spec, err := streamSpecFromArgs(args, opts, false)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	current, err := requireStream(ctx, s, spec.StreamType, spec.Name)
	if err != nil {
		return err
	}
	update, changed := openobserve.StreamSettingsDelta(spec, &current.Settings)
	if len(changed) == 0 {
		output.PrintInfo(fmt.Sprintf("Stream '%s' (%s) already has these settings", current.Name, spec.StreamType))
		return nil
	}
	if err := s.client.UpdateStreamSettings(ctx, s.org, spec.StreamType, current.Name, update); err != nil {
		return fail(err, fmt.Sprintf("Failed to update stream '%s': %v", current.Name, err))
	}
	output.PrintSuccess(fmt.Sprintf("Stream '%s' (%s) updated: %s", current.Name, spec.StreamType, strings.Join(changed, ", ")))
	return nil
}

func runStreamDelete(name, streamType string) error {
	if err := checkStreamType(streamType); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	current, err := requireStream(ctx, s, streamType, name)
	if err != nil {
		return err
	}
	if err := s.client.DeleteStreamAndData(ctx, s.org, streamType, current.Name); err != nil {
		return fail(err, fmt.Sprintf("Failed to delete stream '%s': %v", current.Name, err))
	}
	output.PrintSuccess(fmt.Sprintf("Stream '%s' (%s) and its data deleted", current.Name, streamType))
	return nil
}

// requireStream reads a stream and fails when it does not exist
func requireStream(ctx context.Context, s *session, streamType, name string) (*openobserve.StreamDetails, error) {
	details, err := s.client.GetStreamDetails(ctx, s.org, streamType, name)
	if err != nil {
		return nil, fail(err, fmt.Sprintf("Failed to get stream '%s': %v", name, err))
	}
	if details == nil {
		return nil, fail(errors.New("not found"), fmt.Sprintf("%s stream '%s' not found", streamType, name))
	}
	return details, nil
}

// createStream creates an empty stream and then gives it the spec's settings, returning the settings it set
func createStream(ctx context.Context, client *openobserve.Client, org string, spec *o2types.OpenObserveStreamSpec) ([]string, error) {
	if err := client.CreateEmptyStream(ctx, org, spec.StreamType, spec.Name); err != nil {
		return nil, err
	}
	created, err := client.GetStreamDetails(ctx, org, spec.StreamType, spec.Name)
	if err != nil {
		return nil, err
	}
	if created == nil {
		return nil, fmt.Errorf("the server created stream %s but cannot find it", spec.Name)
	}
	update, changed := openobserve.StreamSettingsDelta(spec, &created.Settings)
	if len(changed) == 0 {
		return nil, nil
	}
	if err := client.UpdateStreamSettings(ctx, org, spec.StreamType, created.Name, update); err != nil {
		return nil, fmt.Errorf("created the stream, but setting %s failed: %w", strings.Join(changed, ", "), err)
	}
	return changed, nil
}

// streamSpecFromArgs builds the desired stream from the name argument, --type and the settings file
func streamSpecFromArgs(args []string, opts streamFileOptions, create bool) (*o2types.OpenObserveStreamSpec, error) {
	var name string
	if len(args) > 0 {
		name = args[0]
	}
	spec := &o2types.OpenObserveStreamSpec{}
	switch {
	case opts.crd && opts.file == "":
		return nil, fmt.Errorf("--crd needs a Stream CRD file with -f")
	case opts.crd:
		fromFile, err := readStreamCRD(opts.file)
		if err != nil {
			return nil, err
		}
		if name != "" && name != fromFile.Name {
			return nil, fmt.Errorf("the file is stream '%s', not '%s'", fromFile.Name, name)
		}
		if opts.typeSet && opts.streamType != fromFile.StreamType {
			return nil, fmt.Errorf("the file is a %s stream, not %s", fromFile.StreamType, opts.streamType)
		}
		spec = fromFile
	case opts.file != "":
		data, err := readManifestFile(opts.file)
		if err != nil {
			return nil, err
		}
		if spec, err = streamSpecFromSettings(data); err != nil {
			return nil, fmt.Errorf("%s: %w", opts.file, err)
		}
		spec.Name, spec.StreamType = name, opts.streamType
	default:
		spec.Name, spec.StreamType = name, opts.streamType
	}
	if spec.Name == "" {
		return nil, fmt.Errorf("give the stream name")
	}
	if spec.StreamType == "" {
		spec.StreamType = "logs"
	}
	if err := checkStreamType(spec.StreamType); err != nil {
		return nil, err
	}
	if create {
		if err := checkStreamName(spec.Name); err != nil {
			return nil, err
		}
	}
	return spec, nil
}

// readStreamCRD reads the one Stream CRD of a file
func readStreamCRD(file string) (*o2types.OpenObserveStreamSpec, error) {
	docs, err := loadManifests([]string{file}, true)
	if err != nil {
		return nil, err
	}
	if len(docs) != 1 || docs[0].kind.name != "stream" {
		return nil, fmt.Errorf("%s must hold exactly one Stream", file)
	}
	var obj o2types.OpenObserveStream
	if err := decodeCRD(docs[0], &obj); err != nil {
		return nil, err
	}
	return &obj.Spec, nil
}

// streamSpecFromSettings reads settings JSON in the server's form, or 'o2 stream get -o json' output, setting
// only the keys the file has
func streamSpecFromSettings(data []byte) (*o2types.OpenObserveStreamSpec, error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, fmt.Errorf("settings must be a JSON object: %w", err)
	}
	if inner, ok := keys["settings"]; ok {
		data = inner
		keys = nil
		if err := json.Unmarshal(data, &keys); err != nil {
			return nil, fmt.Errorf("settings must be a JSON object: %w", err)
		}
	}
	var s openobserve.StreamSettings
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("invalid settings: %w", err)
	}
	spec := &o2types.OpenObserveStreamSpec{}
	strs := func(v []string) *[]string {
		out := append([]string{}, v...)
		return &out
	}
	var unknown []string
	for key, raw := range keys {
		switch key {
		case "data_retention":
			spec.DataRetentionDays = &s.DataRetention
		case "max_query_range":
			spec.MaxQueryRange = &s.MaxQueryRange
		case "flatten_level":
			spec.FlattenLevel = s.FlattenLevel
		case "partition_keys":
			pk := openobserve.StreamPartitionKeysFromServer(s.PartitionKeys)
			spec.PartitionKeys = &pk
		case "full_text_search_keys":
			spec.FullTextSearchKeys = strs(s.FullTextSearchKeys)
		case "index_fields":
			spec.IndexFields = strs(s.IndexFields)
		case "bloom_filter_fields":
			spec.BloomFilterFields = strs(s.BloomFilterFields)
		case "distinct_value_fields":
			spec.DistinctValueFields = strs(s.DistinctValueFields)
		case "defined_schema_fields":
			spec.DefinedSchemaFields = strs(s.DefinedSchemaFields)
		case "store_original_data":
			spec.StoreOriginalData = &s.StoreOriginalData
		case "index_original_data":
			spec.IndexOriginalData = &s.IndexOriginalData
		case "index_all_values":
			spec.IndexAllValues = &s.IndexAllValues
		case "approx_partition":
			spec.ApproxPartition = &s.ApproxPartition
		case "enable_distinct_fields":
			spec.EnableDistinctFields = &s.EnableDistinctFields
		case "enable_log_patterns_extraction":
			spec.EnableLogPatternsExtraction = &s.EnableLogPatternsExtraction
		case "extended_retention_days":
			if t := bytes.TrimSpace(raw); string(t) != "[]" && string(t) != "null" {
				unknown = append(unknown, key)
			}
		default:
			if !ignoredStreamKeys[key] {
				unknown = append(unknown, key)
			}
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("settings the CLI cannot set: %s", strings.Join(unknown, ", "))
	}
	return spec, nil
}

// streamSettingsYAML shows a stream's settings by their spec names, indented under the get output's heading
func streamSettingsYAML(details openobserve.StreamDetails) (string, error) {
	settings, err := o2plan.ToGeneric(openobserve.StreamSpecFromServer(details))
	if err != nil {
		return "", err
	}
	for _, k := range []string{"configRef", "name", "streamType"} {
		delete(settings, k)
	}
	text, err := k8syaml.Marshal(settings)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for _, line := range strings.Split(strings.TrimRight(string(text), "\n"), "\n") {
		out.WriteString("  " + line + "\n")
	}
	return out.String(), nil
}

// checkListFormat fails for an output format a list command does not print
func checkListFormat() error {
	switch outputFormat {
	case "table", "wide", "json", "yaml":
		return nil
	}
	return fmt.Errorf("unsupported output format: %s", outputFormat)
}

// checkStreamName fails for a name OpenObserve would store under another name
func checkStreamName(name string) error {
	if !streamNamePattern.MatchString(name) {
		return fmt.Errorf("stream name '%s' may only hold letters, digits, _ and :, which OpenObserve stores unchanged", name)
	}
	return nil
}

// checkStreamType fails for a type the server does not have
func checkStreamType(t string) error {
	switch t {
	case "logs", "metrics", "traces", "metadata":
		return nil
	}
	return fmt.Errorf("unknown stream type '%s'; use logs, metrics, traces or metadata", t)
}
