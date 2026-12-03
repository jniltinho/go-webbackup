package executor

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestQuoteSurvivesTheShell(t *testing.T) {
	for _, v := range []string{"plain", "it's", "a b", "$(id)", "`id`", "x;rm -rf /", "new\nline", `back\slash`, "--opt", ""} {
		out, err := Output(context.Background(), Local{}, "printf %s "+Quote(v))
		if err != nil || out != v {
			t.Errorf("Quote(%q) came back as %q (%v)", v, out, err)
		}
	}
}

func TestLocalKeepsSecretsOutOfArgv(t *testing.T) {
	// the script sees its own command line: only "sh -s", never the exported value
	out, err := Output(context.Background(), Local{}, "export PW="+Quote("hunter2")+"\ntr '\\0' ' ' < /proc/$$/cmdline")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "hunter2") || !strings.Contains(out, "sh -s") {
		t.Fatalf("argv = %q", out)
	}
}

func TestLocalExitAndCancel(t *testing.T) {
	var out bytes.Buffer
	stderr, err := Local{}.Run(context.Background(), "echo oops >&2; exit 3", &out)
	var ee *ExitError
	if !errors.As(err, &ee) || ee.Code != 3 || stderr != "oops" {
		t.Fatalf("exit: %v %q", err, stderr)
	}
	marker := t.TempDir() + "/alive"
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	// a pipeline, as a dump is: cancelling must kill both sides
	_, err = Local{}.Run(ctx, "sleep 30 | { sleep 30; touch "+Quote(marker)+"; }", &out)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Fatalf("cancel: %v after %v", err, time.Since(start))
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("pipeline survived the cancel")
	}
}
