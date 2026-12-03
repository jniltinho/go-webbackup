package storage

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// Provider is a storage service the installed rclone can write to, as rclone's own catalog describes it.
type Provider struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	OAuth       bool     `json:"oauth"` // authenticates with a token made by "rclone authorize"
	Options     []Option `json:"options"`
}

// Option is one setting of a provider.
type Option struct {
	Name      string    `json:"name"`
	Help      string    `json:"help"`
	Default   string    `json:"default"`
	Required  bool      `json:"required"`
	Advanced  bool      `json:"advanced"`
	Secret    bool      `json:"secret"` // a credential: never returned by the API
	Password  bool      `json:"-"`      // stored in rclone's obscured form
	Bool      bool      `json:"bool"`
	Exclusive bool      `json:"exclusive"` // only the values of Examples are accepted
	Examples  []Example `json:"examples,omitempty"`
}

// Example is a value rclone suggests for an option.
type Example struct {
	Value string `json:"value"`
	Help  string `json:"help"`
}

// Option returns the provider's option of that name.
func (p Provider) Option(name string) (Option, bool) {
	for _, o := range p.Options {
		if o.Name == name {
			return o, true
		}
	}
	return Option{}, false
}

// A secret is a credential, told by its name. rclone's own flags do not say it: IsPassword covers only what it
// obscures, and Sensitive also marks every host, user and account (what "config redacted" hides) — which are where
// a destination points, not what must never be shown to its administrator again.
var (
	secretName = regexp.MustCompile(`pass|secret|token|private|key_pem|^key$|_key$|_keys$|_key_base64$|mnemonic|cookies|^authorization$|credentials|session_id|sas_url|connection_string|access_grant`)
	notSecret  = regexp.MustCompile(`^(token|auth)_url$|_expiry$|^public_key$|^pubkey`)
)

func secret(name string, password, boolean bool) bool {
	// a switch holds no credential, and a secret is kept when the form leaves it empty: a switch never is
	return !boolean && (password || secretName.MatchString(name) && !notSecret.MatchString(name))
}

// not offered by the form: the kinds "local" and "s3" exist with their own guards, and memory keeps nothing
var noForm = []string{"local", "memory", "s3"}

// Providers reads the catalog of the installed rclone.
func Providers(ctx context.Context) ([]Provider, error) {
	cmd := exec.CommandContext(ctx, "rclone", "config", "providers")
	cmd.Env = append(os.Environ(), "RCLONE_CONFIG="+os.DevNull)
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, errors.New("rclone is not installed on this host")
		}
		return nil, errors.New("rclone could not list its providers")
	}
	return parseProviders(out)
}

func parseProviders(b []byte) ([]Provider, error) {
	var raw []struct {
		Name, Description string
		Hide              bool
		Options           []struct {
			Name, Help, DefaultStr, Type, Provider    string
			Hide                                      int
			Required, IsPassword, Advanced, Exclusive bool
			Examples                                  []struct{ Value, Help string }
		}
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, errors.New("could not read rclone's provider list")
	}
	var out []Provider
next:
	for _, r := range raw {
		if r.Hide || slices.Contains(noForm, r.Name) || strings.ContainsAny(r.Name, "[]\r\n") {
			continue
		}
		p := Provider{Name: r.Name, Description: r.Description}
		seen := map[string]int{}
		var token, tokenURL bool
		for _, o := range r.Options {
			if o.Name == "remote" || o.Name == "upstreams" {
				continue next // wraps other remotes: needs more than one section
			}
			token, tokenURL = token || o.Name == "token", tokenURL || o.Name == "token_url"
			// Hide is a set of bits: 1 keeps an option out of the configurator, 2 only off the command line
			if o.Hide&1 != 0 || !confName.MatchString(o.Name) || runsCommand.MatchString(o.Name) {
				continue
			}
			if at, dup := seen[o.Name]; dup {
				// the same option described again for another sub-provider: one field, secret if any says so,
				// with the values of all
				first := &p.Options[at]
				first.Password = first.Password || o.IsPassword
				first.Secret = secret(first.Name, first.Password, first.Bool)
				for _, e := range o.Examples {
					if !slices.ContainsFunc(first.Examples, func(x Example) bool { return x.Value == e.Value }) {
						first.Examples = append(first.Examples, Example{e.Value, firstParagraph(e.Help)})
					}
				}
				continue
			}
			seen[o.Name] = len(p.Options)
			opt := Option{Name: o.Name, Help: firstParagraph(o.Help), Default: o.DefaultStr, Advanced: o.Advanced,
				// an option that exists only for some sub-providers cannot be demanded of all
				Required: o.Required && o.Provider == "", Password: o.IsPassword,
				Secret: secret(o.Name, o.IsPassword, o.Type == "bool"),
				Bool:   o.Type == "bool", Exclusive: o.Exclusive && len(o.Examples) > 0}
			for _, e := range o.Examples {
				opt.Examples = append(opt.Examples, Example{e.Value, firstParagraph(e.Help)})
			}
			p.Options = append(p.Options, opt)
		}
		p.OAuth = token && tokenURL
		sort.SliceStable(p.Options, func(i, j int) bool { return !p.Options[i].Advanced && p.Options[j].Advanced })
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Description) < strings.ToLower(out[j].Description) })
	return out, nil
}

var confName = regexp.MustCompile(`^[a-z0-9_]+$`)

func firstParagraph(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n\n")
	return strings.Join(strings.Fields(s), " ")
}

// Section returns the options of the first section of an rclone configuration ("type" included).
func Section(conf string) map[string]string {
	kv := map[string]string{}
	first := section.FindStringIndex(conf)
	if first == nil {
		return kv
	}
	body := conf[first[1]:]
	if next := section.FindStringIndex(body); next != nil {
		body = body[:next[0]]
	}
	for _, line := range strings.Split(body, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && confName.MatchString(strings.TrimSpace(k)) {
			kv[strings.TrimSpace(k)] = unquote(strings.TrimSpace(v))
		}
	}
	return kv
}

// unquote removes the quotes rclone puts around a value it rewrote (one holding "#" or ";", for instance).
func unquote(v string) string {
	for _, q := range []string{`"""`, "`", `"`} {
		if len(v) >= 2*len(q) && strings.HasPrefix(v, q) && strings.HasSuffix(v, q) {
			return v[len(q) : len(v)-len(q)]
		}
	}
	return v
}

// Quoted tells whether rclone would read v as a quoted value: written as it is, it would not come back the same
// (and an unclosed quote swallows the lines after it).
func Quoted(v string) bool { return strings.HasPrefix(v, `"`) || strings.HasPrefix(v, "`") }

// BuildSection writes the configuration of a destination made from a provider's form. The caller has checked
// the names and values; the result still goes through ValidateRclone.
func BuildSection(provider string, opts map[string]string) string {
	names := make([]string, 0, len(opts))
	for k := range opts {
		names = append(names, k)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("[dst]\ntype = " + provider + "\n")
	for _, k := range names {
		b.WriteString(k + " = " + opts[k] + "\n")
	}
	return b.String()
}

// obscureKey is the fixed key of rclone's "obscure" (fs/config/obscure): it hides a password from a glance at the
// configuration file and is no secret. It cannot change without breaking every rclone.conf in existence.
var obscureKey = []byte{
	0x9c, 0x93, 0x5b, 0x48, 0x73, 0x0a, 0x55, 0x4d, 0x6b, 0xfd, 0x7c, 0x63, 0xc8, 0x86, 0xa9, 0x2b,
	0xd3, 0x90, 0x19, 0x8e, 0xb8, 0x12, 0x8a, 0xfb, 0xf4, 0xde, 0x16, 0x2b, 0x8b, 0x95, 0xf6, 0x38,
}

func obscureXOR(out, in, iv []byte) {
	block, _ := aes.NewCipher(obscureKey) // the key has a valid length
	cipher.NewCTR(block, iv).XORKeyStream(out, in)
}

// Obscure turns a clear password into the form rclone keeps in its configuration, as "rclone obscure" does —
// here, so that the clear text never leaves this process.
func Obscure(clear string) string {
	buf := make([]byte, aes.BlockSize+len(clear))
	_, _ = rand.Read(buf[:aes.BlockSize])
	obscureXOR(buf[aes.BlockSize:], []byte(clear), buf[:aes.BlockSize])
	return base64.RawURLEncoding.EncodeToString(buf)
}

// Reveal is the clear text of an obscured password, or "" when s is not one.
func Reveal(s string) string {
	buf, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(buf) <= aes.BlockSize {
		return ""
	}
	out := make([]byte, len(buf)-aes.BlockSize)
	obscureXOR(out, buf[aes.BlockSize:], buf[:aes.BlockSize])
	return string(out)
}

// Keeper holds a configuration as rclone last left it: rclone rewrites its file when it refreshes an OAuth
// token, and a file written anew for every call would lose that.
type Keeper struct {
	mu   sync.Mutex
	conf string
	seen []string // the credentials of every configuration rclone left: scrubbed from its errors
	// Save persists a rewritten configuration.
	Save func(conf string)
}

func (k *Keeper) current() string {
	if k == nil {
		return ""
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.conf
}

func (k *Keeper) secrets() []string {
	if k == nil {
		return nil
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.seen)
}

// took compares what rclone left with what it was given.
func (k *Keeper) took(given, left string) {
	if k == nil || left == given || strings.TrimSpace(left) == "" || ValidateRclone(left) != nil {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.conf = left
	k.seen = append(k.seen, confSecrets(left)...)
	if k.Save != nil {
		k.Save(left)
	}
}

// confSecrets are the credentials a configuration holds, in every section (a wrapper's remotes included): the
// value of each option named as one, its clear text when rclone obscured it, and the parts of an OAuth token.
func confSecrets(conf string) (out []string) {
	for _, line := range strings.Split(conf, "\n") {
		k, v, ok := strings.Cut(line, "=")
		k, v = strings.TrimSpace(k), unquote(strings.TrimSpace(v))
		if !ok || !secret(k, false, false) {
			continue
		}
		out = append(out, v)
		if clear := Reveal(v); utf8.ValidString(clear) {
			out = append(out, clear)
		}
		var tok map[string]any
		if json.Unmarshal([]byte(v), &tok) == nil {
			for _, part := range []string{"access_token", "refresh_token", "id_token"} {
				if t, _ := tok[part].(string); t != "" {
					out = append(out, t)
				}
			}
		}
	}
	return out
}
