package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{EnvEndpoint, EnvUsername, EnvPassword, EnvOrgID, EnvProfile, EnvTLSVerify} {
		t.Setenv(k, "")
	}
}

func setProfile(name string, values map[string]interface{}) {
	for k, v := range values {
		viper.Set("profiles."+name+"."+k, v)
	}
}

func TestResolveFromEnvWithoutConfigFile(t *testing.T) {
	viper.Reset()
	clearEnv(t)
	t.Setenv(EnvEndpoint, "http://o2.example:5080")
	t.Setenv(EnvUsername, "root@example.com")
	t.Setenv(EnvPassword, "secret")
	t.Setenv(EnvOrgID, "team1")

	p, err := Resolve(ProfileName("default", false), Overrides{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if p.Endpoint != "http://o2.example:5080" || p.Username != "root@example.com" || p.Password != "secret" || p.Organization != "team1" {
		t.Fatalf("unexpected profile: %+v", p)
	}
	if !p.TLSVerify {
		t.Fatal("TLSVerify must default to true")
	}
}

func TestResolvePrecedenceFlagsOverEnvOverProfile(t *testing.T) {
	viper.Reset()
	clearEnv(t)
	setProfile("default", map[string]interface{}{
		"endpoint": "http://profile", "organization": "profile-org", "username": "p-user", "token": "p-token",
	})

	p, err := Resolve("default", Overrides{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if p.Endpoint != "http://profile" || p.Organization != "profile-org" || p.Token != "p-token" {
		t.Fatalf("profile values not used: %+v", p)
	}

	// Same endpoint as the profile: env values override one setting each.
	t.Setenv(EnvEndpoint, "http://profile/")
	t.Setenv(EnvOrgID, "env-org")
	t.Setenv(EnvPassword, "env-secret")
	p, err = Resolve("default", Overrides{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if p.Organization != "env-org" || p.Username != "p-user" {
		t.Fatalf("env must override profile: %+v", p)
	}
	if p.Password != "env-secret" || p.Token != "" {
		t.Fatalf("env password must replace the profile token: %+v", p)
	}

	p, err = Resolve("default", Overrides{Organization: "flag-org"})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if p.Organization != "flag-org" {
		t.Fatalf("--org must override env: %+v", p)
	}
}

func TestResolveNeverSendsProfileCredentialsToAnotherEndpoint(t *testing.T) {
	viper.Reset()
	clearEnv(t)
	setProfile("default", map[string]interface{}{
		"endpoint": "https://prod.example", "username": "p-user", "password": "prod-secret",
	})

	t.Setenv(EnvEndpoint, "https://other.example")
	if _, err := Resolve("default", Overrides{}); err == nil || !strings.Contains(err.Error(), EnvUsername) {
		t.Fatalf("another endpoint without env credentials must fail, got %v", err)
	}

	t.Setenv(EnvPassword, "other-secret")
	if _, err := Resolve("default", Overrides{}); err == nil {
		t.Fatal("the profile username must not be reused for another endpoint")
	}

	t.Setenv(EnvUsername, "other-user")
	p, err := Resolve("default", Overrides{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if p.Endpoint != "https://other.example" || p.Username != "other-user" || p.Password != "other-secret" || p.Token != "" {
		t.Fatalf("only env credentials may go to the env endpoint: %+v", p)
	}
}

func TestProfileNameSelection(t *testing.T) {
	clearEnv(t)
	if got := ProfileName("default", false); got != "default" {
		t.Fatalf("got %q", got)
	}
	t.Setenv(EnvProfile, "staging")
	if got := ProfileName("default", false); got != "staging" {
		t.Fatalf("O2_PROFILE ignored: got %q", got)
	}
	if got := ProfileName("prod", true); got != "prod" {
		t.Fatalf("--profile must win over O2_PROFILE: got %q", got)
	}
}

func TestResolveErrors(t *testing.T) {
	viper.Reset()
	clearEnv(t)
	if _, err := Resolve("default", Overrides{}); err == nil || !strings.Contains(err.Error(), EnvEndpoint) {
		t.Fatalf("missing endpoint must name %s, got %v", EnvEndpoint, err)
	}

	t.Setenv(EnvEndpoint, "http://env")
	t.Setenv(EnvPassword, "secret")
	if _, err := Resolve("default", Overrides{}); err == nil || !strings.Contains(err.Error(), "without a username") {
		t.Fatalf("secret without username must fail, got %v", err)
	}
}

func TestWriteRestrictsPermissions(t *testing.T) {
	viper.Reset()
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "config.yaml")
	setProfile("default", map[string]interface{}{"endpoint": "http://x", "password": "secret"})

	if err := Write(path); err != nil {
		t.Fatalf("Write: %v", err)
	}
	assertMode(t, path, FilePerm)
	assertMode(t, filepath.Dir(path), DirPerm)

	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Write(path); err != nil {
		t.Fatalf("Write: %v", err)
	}
	assertMode(t, path, FilePerm)
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s: mode %o, want %o", path, got, want)
	}
}

func TestResolveTLSVerifyOnEndpointSwitch(t *testing.T) {
	cases := []struct {
		name, endpoint, tlsEnv string
		want                   bool
	}{
		{"profile endpoint keeps its tls_verify false", "", "", false},
		{"same endpoint from env keeps it", "https://dev.example/", "", false},
		{"another endpoint verifies", "https://prod.example", "", true},
		{"another endpoint can opt out explicitly", "https://prod.example", "false", false},
		{"env can force verification back on", "", "true", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			clearEnv(t)
			setProfile("default", map[string]interface{}{
				"endpoint": "https://dev.example", "username": "dev", "password": "dev-secret", "tls_verify": false,
			})
			if tc.endpoint != "" {
				t.Setenv(EnvEndpoint, tc.endpoint)
				t.Setenv(EnvUsername, "u")
				t.Setenv(EnvPassword, "p")
			}
			t.Setenv(EnvTLSVerify, tc.tlsEnv)
			p, err := Resolve("default", Overrides{})
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			if p.TLSVerify != tc.want {
				t.Fatalf("TLSVerify = %v, want %v", p.TLSVerify, tc.want)
			}
		})
	}

	viper.Reset()
	clearEnv(t)
	setProfile("default", map[string]interface{}{"endpoint": "https://dev.example", "username": "dev", "password": "x"})
	t.Setenv(EnvTLSVerify, "nope")
	if _, err := Resolve("default", Overrides{}); err == nil || !strings.Contains(err.Error(), EnvTLSVerify) {
		t.Fatalf("an invalid %s must be an error, got %v", EnvTLSVerify, err)
	}
}

func TestResolveKeepsCredentialsOnlyForTheSamePath(t *testing.T) {
	cases := []struct {
		env  string
		same bool
	}{
		{"https://host/TeamA", true},
		{"https://host/TeamA/", true},
		{"HTTPS://HOST/TeamA", true},
		{"https://host/teama", false},
		{"https://host/TEAMA", false},
		{"https://host/TeamB", false},
	}
	for _, tc := range cases {
		t.Run(tc.env, func(t *testing.T) {
			viper.Reset()
			clearEnv(t)
			setProfile("default", map[string]interface{}{"endpoint": "https://host/TeamA", "username": "u", "token": "t0k", "tls_verify": false})
			t.Setenv(EnvEndpoint, tc.env)
			p, err := Resolve("default", Overrides{})
			if tc.same {
				if err != nil || p.Token != "t0k" || p.TLSVerify {
					t.Fatalf("the same endpoint keeps the profile's settings: %+v %v", p, err)
				}
				return
			}
			if err == nil || (p != nil && (p.Token != "" || !p.TLSVerify)) {
				t.Fatalf("a different path must not get the profile's token or TLS exception: %+v %v", p, err)
			}
		})
	}
}
