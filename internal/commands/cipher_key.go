package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"text/tabwriter"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
	k8syaml "sigs.k8s.io/yaml"
)

var _ = registerCommand("", newCipherKeyCmd)

// cipherKeyInput is where a create or update takes the key from; material only ever comes from a file or stdin
type cipherKeyInput struct {
	keyFile    string
	keyStdin   bool
	definition string
	mechanism  string
	algorithm  string
}

func newCipherKeyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "cipher-key",
		Aliases: []string{"cipher-keys"},
		Short:   "Manage the keys encryption functions use (Enterprise)",
		Long:    longCipherKey,
	}
	cmd.AddCommand(newCipherKeyListCmd(), newCipherKeyGetCmd(), newCipherKeyWriteCmd(true), newCipherKeyWriteCmd(false), newCipherKeyDeleteCmd())
	return cmd
}

func newCipherKeyListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List cipher keys, with every secret redacted",
		Example: "  o2 cipher-key list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runCipherKeyList() },
	}
}

func newCipherKeyGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "get <name>",
		Short:   "Show a cipher key, with every secret redacted",
		Example: "  o2 cipher-key get app_key -o yaml",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runCipherKeyGet(args[0]) },
	}
}

func newCipherKeyWriteCmd(create bool) *cobra.Command {
	in := &cipherKeyInput{}
	var yes bool
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a cipher key from key material in a file or on stdin",
		Long:  longCipherKeyCreate,
		Example: `  o2 cipher-key create app_key --key-file key.b64 --yes
  openssl rand -base64 64 | tr -d '\n' | o2 cipher-key create app_key --key-stdin --yes
  o2 cipher-key create vault_key --definition akeyless.json --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runCipherKeyWrite(args[0], in, create, yes) },
	}
	if !create {
		cmd.Use = "update <name>"
		cmd.Short = "Replace a cipher key's material or definition"
		cmd.Long = longCipherKeyUpdate
		cmd.Example = `  o2 cipher-key update app_key --key-file new-key.b64 --yes
  o2 cipher-key update vault_key --definition akeyless.json --yes`
	}
	cmd.Flags().StringVar(&in.keyFile, "key-file", "", "file holding the key material of a local key")
	cmd.Flags().BoolVar(&in.keyStdin, "key-stdin", false, "read the key material of a local key from stdin")
	cmd.Flags().StringVar(&in.definition, "definition", "", "JSON or YAML file of the whole key definition (mechanism and store), such as an Akeyless store")
	cmd.Flags().StringVar(&in.mechanism, "mechanism", "simple", "with key material: simple or tink_keyset")
	cmd.Flags().StringVar(&in.algorithm, "algorithm", "aes-256-siv", "with --mechanism simple: the algorithm")
	addYesFlag(cmd, &yes, "writing the cipher key")
	return cmd
}

func newCipherKeyDeleteCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <name>",
		Short:   "Delete a cipher key; data encrypted with it can no longer be decrypted",
		Example: "  o2 cipher-key delete app_key --yes",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runCipherKeyDelete(args[0], yes) },
	}
	addYesFlag(cmd, &yes, "deleting the cipher key")
	return cmd
}

func runCipherKeyList() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := s.client.CipherKeyList(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list cipher keys")
	}
	shown := make([]openobserve.CipherKey, 0, len(list))
	for _, k := range list {
		shown = append(shown, k.Redacted())
	}
	sort.Slice(shown, func(i, j int) bool { return shown[i].Name < shown[j].Name })
	if done, err := printList(shown, len(shown), "cipher keys"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "NAME\tMECHANISM\tSTORE")
	for _, k := range shown {
		fmt.Fprintf(w, "%s\t%s\t%s\n", k.Name, cipherMechanismText(k), k.Key.Store.Type)
	}
	return nil
}

func runCipherKeyGet(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	k, err := s.client.CipherKeyGet(ctx, s.org, name)
	if err != nil {
		return enterpriseFail(err, "read cipher key "+name)
	}
	if k == nil {
		return fail(errors.New("not found"), fmt.Sprintf("cipher key '%s' not found", name))
	}
	shown := k.Redacted()
	if printed, err := printAPIObject(shown); printed || err != nil {
		return err
	}
	fmt.Fprintf(output.Stdout, "Name:      %s\nMechanism: %s\nStore:     %s\n", shown.Name, cipherMechanismText(shown), shown.Key.Store.Type)
	return nil
}

func runCipherKeyWrite(name string, in *cipherKeyInput, create, yes bool) error {
	key, err := in.read(name)
	if err != nil {
		return err
	}
	verb, done := "update", "updated"
	if create {
		verb, done = "create", "created"
	}
	if err := requireYes(yes, fmt.Sprintf("this would %s cipher key %s", verb, name)); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if create {
		err = s.client.CipherKeyCreate(ctx, s.org, key)
	} else {
		err = s.client.CipherKeyUpdate(ctx, s.org, key)
	}
	if err != nil {
		return cipherKeyFail(err, fmt.Sprintf("%s cipher key %s", verb, name))
	}
	output.PrintSuccess(fmt.Sprintf("Cipher key '%s' %s", name, done))
	return nil
}

func runCipherKeyDelete(name string, yes bool) error {
	if err := requireYes(yes, fmt.Sprintf("deleting cipher key %s leaves data encrypted with it unreadable", name)); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if err := s.client.CipherKeyDelete(ctx, s.org, name); err != nil {
		return enterpriseFail(err, "delete cipher key "+name)
	}
	output.PrintSuccess(fmt.Sprintf("Cipher key '%s' deleted", name))
	return nil
}

// read builds the key from --definition, or from key material and the mechanism flags
func (in *cipherKeyInput) read(name string) (openobserve.CipherKey, error) {
	key := openobserve.CipherKey{Name: name}
	material := in.keyFile != "" || in.keyStdin
	switch {
	case in.definition != "" && material:
		return key, errors.New("give --definition, or key material with --key-file or --key-stdin, not both")
	case in.definition != "":
		data, err := readManifestFile(in.definition)
		if err != nil {
			return key, err
		}
		raw, err := k8syaml.YAMLToJSON(data)
		if err == nil {
			err = json.Unmarshal(raw, &key.Key)
		}
		// The definition may hold credentials, so the decoder's message, which can quote it, is not shown.
		if err != nil || key.Key.Store.Type == "" || key.Key.Mechanism.Type == "" {
			return key, fmt.Errorf("%s must hold a key definition with mechanism.type and store.type", in.definition)
		}
		return key, nil
	case material:
		secret, err := readSecretInput(in.keyFile, in.keyStdin)
		if err != nil {
			return key, err
		}
		key.Key.Store = openobserve.CipherKeyStore{Type: "local", Local: &secret}
		key.Key.Mechanism = openobserve.CipherKeyMechanism{Type: in.mechanism}
		switch in.mechanism {
		case "simple":
			algorithm := in.algorithm
			key.Key.Mechanism.SimpleAlgorithm = &algorithm
		case "tink_keyset":
		default:
			return key, fmt.Errorf("unknown --mechanism %q; use simple or tink_keyset", in.mechanism)
		}
		return key, nil
	}
	return key, errors.New("give the key material with --key-file or --key-stdin, or a whole definition with --definition")
}

// cipherKeyFail explains a 400, which is the server failing to encrypt with the key
func cipherKeyFail(err error, action string) error {
	if code, _ := openobserve.APIStatus(err); code == 400 {
		return fail(err, fmt.Sprintf("Failed to %s: OpenObserve could not encrypt with it: %s", action, oneLine(openobserve.OncallMessage(err))))
	}
	return enterpriseFail(err, action)
}

func cipherMechanismText(k openobserve.CipherKey) string {
	if k.Key.Mechanism.SimpleAlgorithm != nil {
		return k.Key.Mechanism.Type + "/" + *k.Key.Mechanism.SimpleAlgorithm
	}
	return k.Key.Mechanism.Type
}
