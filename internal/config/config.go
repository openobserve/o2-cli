package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/viper"
)

// Environment variables read by the CLI; the OPENOBSERVE_* names match the Terraform provider.
const (
	EnvEndpoint = "OPENOBSERVE_ENDPOINT"
	EnvUsername = "OPENOBSERVE_USERNAME"
	EnvPassword = "OPENOBSERVE_PASSWORD"
	EnvOrgID    = "OPENOBSERVE_ORG_ID"
	// EnvTLSVerify set to false skips certificate verification; nothing else can for an endpoint from the environment.
	EnvTLSVerify = "OPENOBSERVE_TLS_VERIFY"
	EnvProfile   = "O2_PROFILE"
	// EnvMaxRPS bounds the requests started per second, with the Terraform provider's name and range.
	EnvMaxRPS = "OPENOBSERVE_MAX_REQUESTS_PER_SECOND"
	MaxRPSCap = 10000
	// EnvMaxRetries is how often a rate-limited request is sent again, with the Terraform provider's name and range.
	EnvMaxRetries = "OPENOBSERVE_MAX_RETRIES"
	MaxRetriesCap = 100

	// DefaultProfile is used when neither --profile nor O2_PROFILE names one
	DefaultProfile = "default"

	// FilePerm and DirPerm keep stored credentials readable by the owner only
	FilePerm os.FileMode = 0o600
	DirPerm  os.FileMode = 0o700
)

// Profile represents a CLI configuration profile
type Profile struct {
	Name         string `mapstructure:"-"`
	Endpoint     string `mapstructure:"endpoint"`
	Organization string `mapstructure:"organization"`
	Username     string `mapstructure:"username"`
	Password     string `mapstructure:"password"`
	Token        string `mapstructure:"token"`
	TLSVerify    bool   `mapstructure:"tls_verify"`
}

// Format prints a profile with every verb, %#v included, without its password, token or endpoint credentials
func (p Profile) Format(f fmt.State, _ rune) {
	fmt.Fprintf(f, "Profile{Name: %q, Endpoint: %q, Organization: %q, Username: %q, Password: %s, Token: %s, TLSVerify: %t}", p.Name,
		ShownEndpoint(p.Endpoint), p.Organization, p.Username, setOrUnset(p.Password), setOrUnset(p.Token), p.TLSVerify)
}

// Overrides holds values given on the command line, which win over env and profile
type Overrides struct {
	Organization string
}

// ProfileName returns the --profile value when given, else O2_PROFILE, else "default"
func ProfileName(flagValue string, flagChanged bool) string {
	if flagChanged && flagValue != "" {
		return flagValue
	}
	if env := strings.TrimSpace(os.Getenv(EnvProfile)); env != "" {
		return env
	}
	if flagValue != "" {
		return flagValue
	}
	return DefaultProfile
}

// Resolve builds the effective connection settings: flags override env, env overrides the profile
func Resolve(profileName string, flags Overrides) (*Profile, error) {
	profileKey := fmt.Sprintf("profiles.%s", profileName)

	profile := Profile{Name: profileName}
	if viper.IsSet(profileKey) {
		if err := viper.UnmarshalKey(profileKey, &profile); err != nil {
			return nil, fmt.Errorf("failed to load profile '%s': %w", profileName, err)
		}
		profile.Name = profileName
	}
	if !viper.IsSet(profileKey + ".tls_verify") {
		profile.TLSVerify = true
	}

	credsDropped := false
	if v := os.Getenv(EnvEndpoint); v != "" {
		// Stored credentials belong to the stored endpoint; sending them to another host would leak them.
		if !SameEndpoint(v, profile.Endpoint) {
			credsDropped = profile.Username != "" || profile.Password != "" || profile.Token != ""
			profile.Username, profile.Password, profile.Token = "", "", ""
			// A profile's tls_verify: false was chosen for its own host, not for this one.
			profile.TLSVerify = true
		}
		profile.Endpoint = v
	}
	if v := os.Getenv(EnvUsername); v != "" {
		profile.Username = v
	}
	// Both secrets are sent as the Basic-auth password, so the env value replaces whichever one the profile stored.
	if v := os.Getenv(EnvPassword); v != "" {
		profile.Password = v
		profile.Token = ""
	}
	if v := strings.TrimSpace(os.Getenv(EnvTLSVerify)); v != "" {
		verify, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("%s must be true or false, got %q", EnvTLSVerify, v)
		}
		profile.TLSVerify = verify
	}
	if v := os.Getenv(EnvOrgID); v != "" {
		profile.Organization = v
	}
	if flags.Organization != "" {
		profile.Organization = flags.Organization
	}

	if profile.Endpoint == "" {
		return nil, fmt.Errorf("no OpenObserve endpoint configured for profile '%s': set %s or run 'o2 configure --profile %s'",
			profileName, EnvEndpoint, profileName)
	}
	if credsDropped && (profile.Username == "" || (profile.Password == "" && profile.Token == "")) {
		return nil, fmt.Errorf("%s points to a different endpoint than profile '%s', so the profile's credentials are not used: set %s and %s",
			EnvEndpoint, profileName, EnvUsername, EnvPassword)
	}
	if profile.Username == "" && (profile.Password != "" || profile.Token != "") {
		return nil, fmt.Errorf("a password or token is configured without a username: set %s or run 'o2 configure --profile %s'",
			EnvUsername, profileName)
	}
	if profile.Organization == "" {
		profile.Organization = "default"
	}

	return &profile, nil
}

// ShownEndpoint is an endpoint as it may be printed: without user, password, query or fragment, or a placeholder when it does not parse
func ShownEndpoint(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		if strings.ContainsAny(endpoint, "@?#") {
			return "(endpoint withheld: it does not parse as a URL)"
		}
		return endpoint
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	return u.String()
}

// setOrUnset says whether a credential is present without showing it
func setOrUnset(s string) string {
	if s == "" {
		return "unset"
	}
	return "set (withheld)"
}

// SameEndpoint compares endpoints ignoring trailing slashes and the case of the scheme and host; paths keep their case
func SameEndpoint(a, b string) bool {
	a, b = strings.TrimRight(a, "/"), strings.TrimRight(b, "/")
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil {
		return a == b
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host) && ua.User.String() == ub.User.String() &&
		ua.EscapedPath() == ub.EscapedPath() && ua.RawQuery == ub.RawQuery && ua.Fragment == ub.Fragment && ua.Opaque == ub.Opaque
}

// ListProfiles returns all configured profile names
func ListProfiles() []string {
	profiles := flatProfiles(viper.GetStringMap("profiles"))
	names := make([]string, 0, len(profiles))
	for name := range profiles {
		names = append(names, name)
	}
	return names
}

// flatProfiles keys each profile by its full name; viper's "." key delimiter nests dev.us as dev -> us, and no profile field is a map
func flatProfiles(profiles map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(profiles))
	var walk func(name string, value interface{})
	walk = func(name string, value interface{}) {
		m, ok := value.(map[string]interface{})
		if !ok {
			out[name] = value
			return
		}
		fields := map[string]interface{}{}
		children := 0
		for k, v := range m {
			if _, nested := v.(map[string]interface{}); nested {
				walk(name+"."+k, v)
				children++
				continue
			}
			fields[k] = v
		}
		if len(fields) > 0 || children == 0 {
			out[name] = fields
		}
	}
	for name, value := range profiles {
		walk(name, value)
	}
	return out
}

// DefaultConfigFile returns $HOME/.o2/config.yaml
func DefaultConfigFile() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to find home directory: %w", err)
	}
	return filepath.Join(home, ".o2", "config.yaml"), nil
}

// Write saves viper's settings to path as 0600, creating a missing parent directory as 0700
func Write(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), DirPerm); err != nil {
		return fmt.Errorf("failed to create %s: %w", filepath.Dir(path), err)
	}
	settings := viper.AllSettings()
	if profiles, ok := settings["profiles"].(map[string]interface{}); ok {
		settings["profiles"] = flatProfiles(profiles)
	}
	// No profile name can hold a NUL, so this writer keeps a dotted name such as dev.us as one key.
	w := viper.NewWithOptions(viper.KeyDelimiter("\x00"))
	if err := w.MergeConfigMap(settings); err != nil {
		return fmt.Errorf("failed to save configuration: %w", err)
	}
	w.SetConfigPermissions(FilePerm)
	if err := w.WriteConfigAs(path); err != nil {
		return fmt.Errorf("failed to save configuration: %w", err)
	}
	// WriteConfigAs keeps the mode of a file that already existed.
	if err := os.Chmod(path, FilePerm); err != nil {
		return fmt.Errorf("failed to restrict permissions on %s: %w", path, err)
	}
	return nil
}

// MaxRPS returns the request rate to enforce: the flag when changed, else the environment; ok is false when neither is set
func MaxRPS(flagValue int, flagChanged bool) (rps int, ok bool, err error) {
	rps, ok, err = intSetting(flagValue, flagChanged, EnvMaxRPS)
	if err == nil && ok && (rps < 0 || rps > MaxRPSCap) {
		return 0, false, fmt.Errorf("the request rate must be from 0 to %d, got %d", MaxRPSCap, rps)
	}
	return rps, ok, err
}

// MaxRetries returns how often a rate-limited request is retried (0 for never): the flag when changed, else the
// environment; ok is false when neither is set, which keeps the client's default of 5
func MaxRetries(flagValue int, flagChanged bool) (retries int, ok bool, err error) {
	retries, ok, err = intSetting(flagValue, flagChanged, EnvMaxRetries)
	if err == nil && ok && (retries < 0 || retries > MaxRetriesCap) {
		return 0, false, fmt.Errorf("the retry count must be from 0 to %d, got %d", MaxRetriesCap, retries)
	}
	return retries, ok, err
}

// intSetting returns the flag when changed, else the whole number in env; ok is false when neither is set
func intSetting(flagValue int, flagChanged bool, env string) (int, bool, error) {
	if flagChanged {
		return flagValue, true, nil
	}
	v := strings.TrimSpace(os.Getenv(env))
	if v == "" {
		return 0, false, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, false, fmt.Errorf("%s must be a whole number, got %q", env, v)
	}
	return n, true, nil
}
