package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	f := filepath.Join(t.TempDir(), "c.toml")
	os.WriteFile(f, []byte("addr = \"1.2.3.4:1\"\nworker_concurrency = 4\n"), 0o600)
	t.Setenv("GO_WEBBACKUP_ADDR", "0.0.0.0:9")
	c, err := Load(f)
	if err != nil || c.Addr != "0.0.0.0:9" || c.WorkerConcurrency != 4 {
		t.Fatalf("environment must override the file: %+v %v", c, err)
	}
	os.WriteFile(f, []byte("adr = \"x\"\n"), 0o600)
	if _, err := Load(f); err == nil || !strings.Contains(err.Error(), "adr") {
		t.Fatalf("unknown key must be named: %v", err)
	}
	if c, err := Load(""); err != nil || c.TmpDir() != "data/tmp" {
		t.Fatalf("defaults: %+v %v", c, err)
	}
}

// The example file is the documentation of the defaults: it must load, and change nothing.
func TestExampleIsTheDefaults(t *testing.T) {
	def, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	ex, err := Load("../../config.toml.example")
	if err != nil {
		t.Fatal(err)
	}
	if ex != def {
		t.Fatalf("config.toml.example differs from the defaults:\n%+v\n%+v", ex, def)
	}
}
