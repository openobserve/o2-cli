package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func reload(t *testing.T, path string) {
	t.Helper()
	viper.Reset()
	viper.SetConfigFile(path)
	if err := viper.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
}

func TestDottedProfileSurvivesWriteAndReload(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	clearEnv(t)
	setProfile("dev.us", map[string]interface{}{"endpoint": "https://us.example", "username": "u", "password": "p"})
	setProfile("dev", map[string]interface{}{"endpoint": "https://dev.example", "username": "d", "token": "t"})
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := Write(path); err != nil {
		t.Fatal(err)
	}

	reload(t, path)
	got := ListProfiles()
	slices.Sort(got)
	if !slices.Equal(got, []string{"dev", "dev.us"}) {
		data, _ := os.ReadFile(path)
		t.Fatalf("profiles %v, want [dev dev.us]; file:\n%s", got, data)
	}
	for name, endpoint := range map[string]string{"dev": "https://dev.example", "dev.us": "https://us.example"} {
		if p, err := Resolve(name, Overrides{}); err != nil || p.Endpoint != endpoint {
			t.Fatalf("%s: %v %+v", name, err, p)
		}
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != FilePerm {
		t.Fatalf("config file mode: %v %v", info, err)
	}
}

func TestNestedDottedProfileFromOlderFileStaysReadable(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	clearEnv(t)
	path := filepath.Join(t.TempDir(), "config.yaml")
	legacy := "profiles:\n  dev:\n    endpoint: https://dev.example\n    us:\n      endpoint: https://us.example\n      east:\n        endpoint: https://east.example\n"
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	reload(t, path)
	got := ListProfiles()
	slices.Sort(got)
	if !slices.Equal(got, []string{"dev", "dev.us", "dev.us.east"}) {
		t.Fatalf("profiles %v, want [dev dev.us dev.us.east]", got)
	}
	if p, err := Resolve("dev.us", Overrides{}); err != nil || p.Endpoint != "https://us.example" {
		t.Fatalf("dev.us: %v %+v", err, p)
	}

	if err := Write(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "dev.us:") || !strings.Contains(string(data), "dev.us.east:") {
		t.Fatalf("a rewrite must store dotted profiles under their full names:\n%s", data)
	}
	reload(t, path)
	got = ListProfiles()
	slices.Sort(got)
	if !slices.Equal(got, []string{"dev", "dev.us", "dev.us.east"}) {
		t.Fatalf("after rewrite profiles %v\n%s", got, data)
	}
	if p, err := Resolve("dev.us.east", Overrides{}); err != nil || p.Endpoint != "https://east.example" {
		t.Fatalf("dev.us.east after rewrite: %v %+v", err, p)
	}
}
