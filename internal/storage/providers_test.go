package storage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseProviders(t *testing.T) {
	b, err := os.ReadFile("testdata/providers.json")
	if err != nil {
		t.Fatal(err)
	}
	list, err := parseProviders(b)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	by := map[string]Provider{}
	for _, p := range list {
		names = append(names, p.Name)
		by[p.Name] = p
	}
	// sorted by description; wrappers, local, memory, s3 and hidden backends are not offered
	if got := strings.Join(names, ","); got != "drive,koofr,sftp" {
		t.Fatalf("providers: %s", got)
	}
	sftp := by["sftp"]
	for _, gone := range []string{"ssh", "md5sum_command", "internal_opt"} {
		if _, ok := sftp.Option(gone); ok {
			t.Errorf("sftp offers %q", gone)
		}
	}
	if o, _ := sftp.Option("host"); !o.Required || o.Secret || o.Help != "SSH host to connect to." {
		t.Errorf("host: %+v", o)
	}
	if o, _ := sftp.Option("pass"); !o.Secret || !o.Password {
		t.Errorf("pass: %+v", o)
	}
	if o, _ := sftp.Option("key_use_agent"); !o.Bool || o.Default != "false" {
		t.Errorf("key_use_agent: %+v", o)
	}
	// a credential by its name; what rclone calls sensitive (a host, a user, a folder id) is an address
	for name, want := range map[string]bool{"host": false, "user": false, "ask_password": false, "key_file": false, "key_file_pass": true, "pass": true} {
		if o, ok := sftp.Option(name); !ok || o.Secret != want {
			t.Errorf("sftp %s: secret=%v, want %v", name, o.Secret, want)
		}
	}
	for name, want := range map[string]bool{"sas_url": true, "token_url": false, "token_expiry": false, "api_key": true, "access_key_id": false,
		"secret_access_key": true, "public_key": false, "service_account_credentials": true, "url": false, "account": false} {
		if secret(name, false, false) != want {
			t.Errorf("%s: secret=%v, want %v", name, !want, want)
		}
	}
	if o, _ := by["drive"].Option("root_folder_id"); o.Secret {
		t.Error("drive root_folder_id is not a credential")
	}
	if o, _ := by["drive"].Option("client_secret"); !o.Secret {
		t.Error("drive client_secret is a credential")
	}
	if _, ok := sftp.Option("cli_hidden"); !ok {
		t.Error("an option hidden only from the command line is a configuration option")
	}
	if last := sftp.Options[len(sftp.Options)-1]; !last.Advanced || sftp.Options[0].Advanced || sftp.OAuth {
		t.Errorf("sftp: basic options first, no OAuth: %+v", sftp)
	}
	drive := by["drive"]
	if o, _ := drive.Option("token"); !drive.OAuth || !o.Secret || o.Password {
		t.Errorf("drive token: %+v oauth=%v", o, drive.OAuth)
	}
	if o, _ := drive.Option("scope"); o.Exclusive || len(o.Examples) != 2 {
		t.Errorf("scope: %+v", o)
	}
	koofr := by["koofr"]
	if o, _ := koofr.Option("provider"); !o.Exclusive {
		t.Errorf("koofr provider: %+v", o)
	}
	// an option of one sub-provider is listed once and is not required of the others
	if o, _ := koofr.Option("endpoint"); o.Required || len(koofr.Options) != 5 {
		t.Errorf("koofr: %+v", koofr.Options)
	}
	// described twice: secret because one description says so, with the values of both
	if o, _ := koofr.Option("password"); !o.Secret || !o.Password {
		t.Errorf("koofr password: %+v", o)
	}
	if o, _ := koofr.Option("mountid"); len(o.Examples) != 2 {
		t.Errorf("koofr mountid: %+v", o)
	}
}

func TestSection(t *testing.T) {
	conf := BuildSection("sftp", map[string]string{"host": "h.example.com", "pass": "OBSCURED", "port": "2222"})
	if conf != "[dst]\ntype = sftp\nhost = h.example.com\npass = OBSCURED\nport = 2222\n" {
		t.Fatalf("built: %q", conf)
	}
	if err := ValidateRclone(conf); err != nil {
		t.Fatal(err)
	}
	kv := Section(conf + "[other]\nhost = second\n# port = 1\n")
	if kv["type"] != "sftp" || kv["host"] != "h.example.com" || kv["port"] != "2222" || len(kv) != 4 {
		t.Fatalf("section: %v", kv)
	}
	// rclone quotes a value it rewrites when it holds "#" or ";"
	kv = Section("[dst]\ntype = webdav\nurl = `https://h/a;b`\nuser = \"\"\"u#1\"\"\"\nvendor = \"other\"\n")
	if kv["url"] != "https://h/a;b" || kv["user"] != "u#1" || kv["vendor"] != "other" || !Quoted("`x") || !Quoted(`"x`) || Quoted(`x"`) {
		t.Fatalf("quoted values: %v", kv)
	}
	// what "rclone obscure" printed for "s3cret" (rclone v1.76.0)
	if got := Reveal("dSvFyKJKOxLQOC-ALE4btWNdtIknIQ"); got != "s3cret" {
		t.Fatalf("reveal: %q", got)
	}
	if o := Obscure(" p@ss wörd "); Reveal(o) != " p@ss wörd " || strings.Contains(o, "p@ss") || o == Obscure(" p@ss wörd ") || Reveal("not obscured!") != "" {
		t.Fatalf("obscure: %q", o)
	}
	// an option that runs a program is refused in a built configuration exactly as in a written one
	if ValidateRclone(BuildSection("sftp", map[string]string{"ssh": "/bin/evil"})) == nil ||
		ValidateRclone(BuildSection("alias", map[string]string{"host": ":sftp,ssh='/bin/evil':x"})) == nil {
		t.Fatal("a command option passed the validator")
	}
	// nor in a section's name, which rclone would read as a backend made on the spot
	for _, name := range []string{":sftp,host=h,ssh='sh -c id'", "a]b", "-x", "dst] x"} {
		if ValidateRclone("["+name+"]\ntype = sftp\n") == nil || ValidateRclone("[dst]\ntype = alias\n["+name+"]\ntype = sftp\n") == nil {
			t.Fatalf("the section name %q passed the validator", name)
		}
	}
	for _, name := range []string{"my box.1+a@b-c", ".archive", "+archive", "@archive", "cópia_2"} {
		if err := ValidateRclone("[" + name + "]\ntype = sftp\n"); err != nil {
			t.Fatalf("the remote name %q: %v", name, err)
		}
	}
}

// rclone rewrites its configuration file when it refreshes a token: the next call must start from that text.
func TestKeeper(t *testing.T) {
	bin, root := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(bin, "rclone"), []byte(fakeRclone), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("FAKE_ROOT", root)
	ctx := context.Background()
	const stored = "[box]\ntype = drive\ntoken = {\"access_token\":\"OLDaccess99\",\"refresh_token\":\"OLDrefresh99\"}"
	const fresh = "[box]\ntype = drive\ntoken = {\"access_token\":\"NEWaccess99\",\"refresh_token\":\"NEWrefresh99\"}"
	var saved []string
	d := Dest{Kind: "rclone", RcloneConfig: stored, Path: "b", TmpDir: t.TempDir(), Secrets: []string{"clientSECRET"},
		Keep: &Keeper{Save: func(c string) { saved = append(saved, c) }}}
	os.MkdirAll(filepath.Join(root, "box", "b"), 0o755)
	os.WriteFile(filepath.Join(root, "box", "b", "f"), []byte("x"), 0o644)

	if ok, err := d.exists(ctx, "f"); err != nil || !ok || len(saved) != 0 {
		t.Fatalf("a configuration rclone left alone was saved: %v %v %v", ok, err, saved)
	}
	t.Setenv("FAKE_REFRESH", fresh)
	if _, err := d.exists(ctx, "f"); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || !strings.Contains(saved[0], "NEWrefresh99") {
		t.Fatalf("the refreshed configuration was not saved once: %q", saved)
	}
	if _, err := d.exists(ctx, "f"); err != nil { // the fake refreshes to the same text again: nothing new
		t.Fatal(err)
	}
	given, _ := os.ReadFile(filepath.Join(root, "last.conf"))
	if !strings.Contains(string(given), "NEWrefresh99") || len(saved) != 1 {
		t.Fatalf("the next call did not start from the kept configuration: %q, saved %d", given, len(saved))
	}
	// what would not be accepted from an administrator is not accepted from the file either
	t.Setenv("FAKE_REFRESH", "[box]\ntype = sftp\nssh = /bin/evil")
	if _, err := d.exists(ctx, "f"); err != nil || len(saved) != 1 || !strings.Contains(d.config(), "NEWrefresh99") {
		t.Fatalf("an invalid rewrite was kept: %v %q", err, saved)
	}
	// the token rclone replaced is still a secret, and so is one of a remote this one wraps
	d.RcloneConfig += "\n[under]\ntype = drive\ntoken = {\"access_token\":\"UNDERaccess\"}\npass = " + Obscure("under pass")
	if got := d.scrub("401 NEWaccess99 NEWrefresh99 clientSECRET OLDaccess99 UNDERaccess 'under pass'"); got != "401 *** *** *** *** *** '***'" {
		t.Fatalf("scrub: %q", got)
	}
	// a call that fails after rclone refreshed the token once more: the token of this very call, the one before
	// it, the first, and a password however short are all gone from the error
	d.Secrets = append(d.Secrets, "abc")
	t.Setenv("FAKE_REFRESH", strings.ReplaceAll(fresh, "NEW", "THIRD"))
	t.Setenv("FAKE_ERR", "401 THIRDaccess99 NEWrefresh99 OLDrefresh99 password=abc")
	_, err := d.exists(ctx, "f")
	if err == nil || !strings.Contains(d.config(), "THIRDrefresh99") {
		t.Fatalf("the failing call's refresh was not kept: %v", err)
	}
	for _, leak := range []string{"THIRDaccess99", "NEWrefresh99", "OLDrefresh99", "abc"} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("%q left in the error: %v", leak, err)
		}
	}
}
