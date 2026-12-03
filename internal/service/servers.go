package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"go-webbackup/internal/engine"
	"go-webbackup/internal/executor"
	"go-webbackup/internal/model"
)

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)

// ServerInput is a server form. Empty secret fields keep what is stored.
type ServerInput struct {
	Name          string `json:"name"`
	Engine        string `json:"engine"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	DBUser        string `json:"db_user"`
	DBPassword    string `json:"db_password"`
	TLS           string `json:"tls"`
	Mode          string `json:"mode"`
	SSHHost       string `json:"ssh_host"`
	SSHPort       int    `json:"ssh_port"`
	SSHUser       string `json:"ssh_user"`
	SSHAuth       string `json:"ssh_auth"`
	SSHPassword   string `json:"ssh_password"`
	SSHKey        string `json:"ssh_key"`
	SSHPassphrase string `json:"ssh_passphrase"`
}

// ServerView is a server as the API returns it: flags instead of secrets.
type ServerView struct {
	model.Server
	HasDBPassword    bool   `json:"has_db_password"`
	HasSSHPassword   bool   `json:"has_ssh_password"`
	HasSSHKey        bool   `json:"has_ssh_key"`
	HasSSHPassphrase bool   `json:"has_ssh_passphrase"`
	SSHFingerprint   string `json:"ssh_fingerprint"`
	Jobs             int64  `json:"jobs"`
}

func fingerprint(authorizedKey string) string {
	if authorizedKey == "" {
		return ""
	}
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(authorizedKey))
	if err != nil {
		return ""
	}
	return k.Type() + " " + ssh.FingerprintSHA256(k)
}

func (s *Service) serverView(m model.Server) ServerView {
	v := ServerView{Server: m, HasDBPassword: len(m.DBPassword) > 0, HasSSHPassword: len(m.SSHPassword) > 0,
		HasSSHKey: len(m.SSHKey) > 0, HasSSHPassphrase: len(m.SSHPassphrase) > 0, SSHFingerprint: fingerprint(m.SSHHostKey)}
	s.DB.Model(&model.Job{}).Where("server_id = ?", m.ID).Count(&v.Jobs)
	return v
}

// Servers lists the registered servers.
func (s *Service) Servers() []ServerView {
	var ms []model.Server
	s.DB.Order("name").Find(&ms)
	out := make([]ServerView, len(ms))
	for i, m := range ms {
		out[i] = s.serverView(m)
	}
	return out
}

func (s *Service) server(id uint) (*model.Server, error) {
	var m model.Server
	if err := s.DB.First(&m, id).Error; err != nil {
		return nil, NotFound("server")
	}
	return &m, nil
}

// SaveServer creates (id 0) or edits a server.
func (s *Service) SaveServer(id uint, in ServerInput) (*ServerView, error) {
	m := &model.Server{}
	if id != 0 {
		var err error
		if m, err = s.server(id); err != nil {
			return nil, err
		}
	}
	in.Name, in.Host, in.DBUser = strings.TrimSpace(in.Name), strings.TrimSpace(in.Host), strings.TrimSpace(in.DBUser)
	in.SSHHost, in.SSHUser = strings.TrimSpace(in.SSHHost), strings.TrimSpace(in.SSHUser)
	f := map[string]string{}
	if !nameRe.MatchString(in.Name) {
		f["name"] = "letters, digits, dot, dash and underscore only"
	}
	if !oneOf(in.Engine, "mysql", "postgres") {
		f["engine"] = "pick an engine"
	}
	if in.Host == "" {
		f["host"] = "required"
	}
	if in.DBUser == "" {
		f["db_user"] = "required"
	}
	if in.TLS == "" {
		in.TLS = "default"
	}
	if !oneOf(in.TLS, "default", "disable", "require", "verify") {
		f["tls"] = "pick a TLS setting"
	}
	if in.Port == 0 {
		in.Port = map[string]int{"mysql": 3306, "postgres": 5432}[in.Engine]
	}
	if in.Port < 1 || in.Port > 65535 {
		f["port"] = "1 to 65535"
	}
	if !oneOf(in.Mode, "direct", "ssh") {
		f["mode"] = "pick an access mode"
	}
	if in.Mode == "ssh" {
		if in.SSHHost == "" {
			f["ssh_host"] = "required"
		}
		if in.SSHUser == "" {
			f["ssh_user"] = "required"
		}
		if in.SSHPort == 0 {
			in.SSHPort = 22
		}
		if in.SSHPort < 1 || in.SSHPort > 65535 {
			f["ssh_port"] = "1 to 65535"
		}
		switch in.SSHAuth {
		case "key":
			key, pass := in.SSHKey, in.SSHPassphrase
			if key == "" {
				key, _ = s.Box.Open(m.SSHKey)
			}
			if pass == "" {
				pass, _ = s.Box.Open(m.SSHPassphrase)
			}
			if key == "" {
				f["ssh_key"] = "paste the private key"
			} else if _, err := executor.ParseKey(key, pass); err != nil {
				f["ssh_key"] = "the private key is invalid or its passphrase is wrong"
			}
		case "password":
			if in.SSHPassword == "" && len(m.SSHPassword) == 0 {
				f["ssh_password"] = "required"
			}
		default:
			f["ssh_auth"] = "pick key or password"
		}
	}
	if len(f) > 0 {
		return nil, Invalid(f)
	}
	// a pin belongs to one SSH endpoint: another host or port must be tested again
	if m.SSHHost != in.SSHHost || m.SSHPort != in.SSHPort || in.Mode != "ssh" {
		m.SSHHostKey = ""
	}
	m.Name, m.Engine, m.Host, m.Port, m.DBUser, m.TLS, m.Mode = in.Name, in.Engine, in.Host, in.Port, in.DBUser, in.TLS, in.Mode
	m.SSHHost, m.SSHPort, m.SSHUser, m.SSHAuth = in.SSHHost, in.SSHPort, in.SSHUser, in.SSHAuth
	if in.Mode != "ssh" {
		m.SSHHost, m.SSHPort, m.SSHUser, m.SSHAuth = "", 0, "", ""
	}
	for _, sec := range []struct {
		in  string
		out *[]byte
	}{{in.DBPassword, &m.DBPassword}, {in.SSHPassword, &m.SSHPassword}, {in.SSHKey, &m.SSHKey}, {in.SSHPassphrase, &m.SSHPassphrase}} {
		if sec.in != "" {
			*sec.out = s.Box.Seal(sec.in)
		}
	}
	if err := s.DB.Save(m).Error; err != nil {
		if unique(err) {
			return nil, Invalid(map[string]string{"name": "this name is already in use"})
		}
		return nil, err
	}
	v := s.serverView(*m)
	return &v, nil
}

// DeleteServer removes a server no job uses.
func (s *Service) DeleteServer(id uint) (*model.Server, error) {
	m, err := s.server(id)
	if err != nil {
		return nil, err
	}
	var names []string
	s.DB.Model(&model.Job{}).Where("server_id = ?", id).Pluck("name", &names)
	if len(names) > 0 {
		return nil, Conflict("this server is used by the jobs: " + strings.Join(names, ", "))
	}
	return m, s.DB.Delete(m).Error
}

// ResetHostKey forgets the recorded SSH host key; the next test records the key the host presents.
func (s *Service) ResetHostKey(id uint) (*model.Server, error) {
	m, err := s.server(id)
	if err != nil {
		return nil, err
	}
	return m, s.DB.Model(m).Update("ssh_host_key", "").Error
}

// access is everything needed to run tools against a server.
type access struct {
	ex      executor.Executor
	eng     engine.Engine
	secrets []string
	ssh     *executor.SSH
}

func (a *access) Close() { a.ex.Close() }

// connect opens the way to a server's tools. acceptNew lets an SSH host without a recorded key through (a test).
func (s *Service) connect(ctx context.Context, m *model.Server, acceptNew bool) (*access, error) {
	pw, err := s.Box.Open(m.DBPassword)
	if err != nil {
		return nil, err
	}
	eng, err := engine.New(engine.Conn{Engine: m.Engine, Host: m.Host, Port: m.Port, User: m.DBUser, Password: pw, TLS: m.TLS})
	if err != nil {
		return nil, err
	}
	a := &access{eng: eng, ex: executor.Local{}, secrets: []string{pw}}
	if m.Mode != "ssh" {
		return a, nil
	}
	cfg := executor.SSHConfig{Host: m.SSHHost, Port: m.SSHPort, User: m.SSHUser, HostKey: m.SSHHostKey, AcceptNew: acceptNew}
	if m.SSHAuth == "key" {
		cfg.Key, _ = s.Box.Open(m.SSHKey)
		cfg.Passphrase, _ = s.Box.Open(m.SSHPassphrase)
		a.secrets = append(a.secrets, cfg.Passphrase)
	} else {
		cfg.Password, _ = s.Box.Open(m.SSHPassword)
		a.secrets = append(a.secrets, cfg.Password)
	}
	sshx, err := executor.DialSSH(ctx, cfg)
	if err != nil {
		return nil, errors.New(mask(err.Error(), a.secrets...))
	}
	a.ex, a.ssh = sshx, sshx
	return a, nil
}

// TestResult is the outcome of a connection test.
type TestResult struct {
	Version        string `json:"version"`
	SSHFingerprint string `json:"ssh_fingerprint,omitempty"`
	HostKeyNew     bool   `json:"host_key_new,omitempty"`
}

// TestServer reaches the server through its access mode and asks its version. The first successful SSH
// connection of a server without a recorded host key records it.
func (s *Service) TestServer(ctx context.Context, id uint) (*model.Server, *TestResult, error) {
	m, err := s.server(id)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	a, err := s.connect(ctx, m, true)
	if err != nil {
		return m, nil, Failed(err.Error())
	}
	defer a.Close()
	res := &TestResult{}
	if a.ssh != nil {
		res.SSHFingerprint = fingerprint(a.ssh.SeenHostKey)
		if m.SSHHostKey == "" {
			res.HostKeyNew = true
			s.DB.Model(m).Update("ssh_host_key", a.ssh.SeenHostKey)
		}
	}
	v, err := a.eng.Version(ctx, a.ex)
	if err != nil {
		return m, res, Failed(s.toolError(ctx, err, a.secrets))
	}
	res.Version = v
	return m, res, nil
}

// ListDatabases returns the databases of a server, system ones left out.
func (s *Service) ListDatabases(ctx context.Context, id uint) (*model.Server, []string, error) {
	m, err := s.server(id)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	a, err := s.connect(ctx, m, false)
	if err != nil {
		return m, nil, Failed(err.Error())
	}
	defer a.Close()
	dbs, err := a.eng.Databases(ctx, a.ex)
	if err != nil {
		return m, nil, Failed(s.toolError(ctx, err, a.secrets))
	}
	return m, dbs, nil
}

func (s *Service) toolError(ctx context.Context, err error, secrets []string) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "timed out: the host did not answer"
	}
	return mask(err.Error(), secrets...)
}
