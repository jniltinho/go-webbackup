package service

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"go-webbackup/internal/model"
	"go-webbackup/internal/storage"
)

// StorageInput is a destination form. Empty secret fields keep what is stored.
type StorageInput struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Endpoint     string `json:"endpoint"`
	Region       string `json:"region"`
	Bucket       string `json:"bucket"`
	Prefix       string `json:"prefix"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	PathStyle    bool   `json:"path_style"`
	Path         string `json:"path"`
	RcloneConfig string `json:"rclone_config"`
	// RcloneProvider picks a provider of the catalog, configured by RcloneOptions; empty is a configuration
	// written by hand in RcloneConfig.
	RcloneProvider string            `json:"rclone_provider"`
	RcloneOptions  map[string]string `json:"rclone_options"`
}

// StorageView is a destination as the API returns it.
type StorageView struct {
	model.Storage
	HasSecretKey    bool `json:"has_secret_key"`
	HasRcloneConfig bool `json:"has_rclone_config"`
	// of a provider destination: its options that are not secret, and the names of those that are and are stored
	RcloneOptions map[string]string `json:"rclone_options,omitempty"`
	RcloneSecrets []string          `json:"rclone_secrets,omitempty"`
	// RcloneWithheld: the catalog could not be read, so every option is among the secrets. Such a view is not a
	// basis for an edit: the form would send back empty what it was never shown.
	RcloneWithheld bool  `json:"rclone_withheld,omitempty"`
	Jobs           int64 `json:"jobs"`
	Backups        int64 `json:"backups"`
	Bytes          int64 `json:"bytes"`
}

func (s *Service) storageView(m model.Storage) StorageView {
	v := StorageView{Storage: m, HasSecretKey: len(m.SecretKey) > 0, HasRcloneConfig: len(m.RcloneConfig) > 0}
	s.DB.Model(&model.Job{}).Where("storage_id = ?", m.ID).Count(&v.Jobs)
	s.DB.Model(&model.Backup{}).Where("storage_id = ? AND status = ?", m.ID, "stored").Count(&v.Backups)
	s.DB.Model(&model.Backup{}).Where("storage_id = ? AND status = ?", m.ID, "stored").Select("COALESCE(SUM(bytes),0)").Scan(&v.Bytes)
	if m.Kind == "rclone" && m.RcloneProvider != "" {
		conf, _ := s.Box.Open(m.RcloneConfig)
		p, err := s.provider(m.RcloneProvider)
		v.RcloneOptions, v.RcloneWithheld = map[string]string{}, err != nil
		for k, val := range storage.Section(conf) {
			// an option this rclone does not describe is not known to be harmless: named, never shown
			if o, ok := p.Option(k); ok && !o.Secret {
				v.RcloneOptions[k] = val
			} else if k != "type" {
				v.RcloneSecrets = append(v.RcloneSecrets, k)
			}
		}
		sort.Strings(v.RcloneSecrets)
	}
	return v
}

// Providers is the catalog of the installed rclone, read once.
func (s *Service) Providers() ([]storage.Provider, error) {
	s.catalog.Lock()
	defer s.catalog.Unlock()
	if s.catalog.list == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := storage.Providers(ctx)
		if err != nil {
			return nil, Failed(err.Error())
		}
		s.catalog.list = list
	}
	return s.catalog.list, nil
}

// ProviderForms is the catalog as the form shows it: each provider with the options that are fields there (the
// advanced ones are typed by name, and checked against the whole catalog when saved).
func (s *Service) ProviderForms() ([]storage.Provider, error) {
	list, err := s.Providers()
	out := make([]storage.Provider, len(list))
	for i, p := range list {
		out[i] = p
		out[i].Options = slices.DeleteFunc(slices.Clone(p.Options), func(o storage.Option) bool {
			return o.Advanced && !(p.OAuth && o.Name == "token")
		})
	}
	return out, err
}

func (s *Service) provider(name string) (storage.Provider, error) {
	list, err := s.Providers()
	if err != nil {
		return storage.Provider{}, err
	}
	for _, p := range list {
		if p.Name == name {
			return p, nil
		}
	}
	return storage.Provider{}, NotFound("provider")
}

// relocated tells whether a provider destination would have another option that is not a secret: which of a
// provider's options say where the files are cannot be told from the catalog, so all of those count, and only
// credentials change under stored backups.
func (s *Service) relocated(in StorageInput, oldConf string) bool {
	p, err := s.provider(in.RcloneProvider)
	if in.Kind != "rclone" || in.RcloneProvider == "" || err != nil {
		return false
	}
	plain := func(conf string) map[string]string {
		kv := storage.Section(conf)
		maps.DeleteFunc(kv, func(k, _ string) bool { o, ok := p.Option(k); return !ok || o.Secret })
		return kv
	}
	return !maps.Equal(plain(in.RcloneConfig), plain(oldConf))
}

// providerConfig builds the rclone configuration of a destination made from a provider's form. old is what the
// destination has stored for the same provider: its secrets are kept where the form leaves them empty.
func (s *Service) providerConfig(in StorageInput, old map[string]string, f map[string]string) string {
	p, err := s.provider(in.RcloneProvider)
	if err != nil {
		f["rclone_provider"] = "not a provider of the installed rclone"
		var e *Error
		if errors.As(err, &e) && e.Status != 404 {
			f["rclone_provider"] = e.Detail
		}
		return ""
	}
	out := map[string]string{}
	for name, v := range in.RcloneOptions {
		o, ok := p.Option(name)
		if !o.Password { // a password may begin or end with a blank; rclone trims every other value itself
			v = strings.Trim(v, " \t") // not a line break: that is refused below, wherever it is
		}
		key := "rclone_options." + name
		switch {
		case !ok:
			f[key] = "not an option of this provider"
		case strings.ContainsAny(v, "\r\n"):
			f[key] = "no line breaks"
		case v == "" || v == o.Default:
		case storage.Quoted(v) && !o.Password:
			f[key] = "must not begin with a quote"
		case o.Bool && v != "true" && v != "false":
			f[key] = "true or false"
		case o.Exclusive && !slices.ContainsFunc(o.Examples, func(e storage.Example) bool { return e.Value == v }):
			f[key] = "pick one of the listed values"
		case o.Password:
			out[name] = storage.Obscure(v)
		default:
			out[name] = v
		}
	}
	for k, v := range old {
		if o, ok := p.Option(k); k != "type" && out[k] == "" && (!ok || o.Secret) {
			out[k] = v
		}
	}
	for _, o := range p.Options {
		if o.Required && out[o.Name] == "" && f["rclone_options."+o.Name] == "" {
			f["rclone_options."+o.Name] = "required"
		}
	}
	conf := storage.BuildSection(p.Name, out)
	if err := storage.ValidateRclone(conf); err != nil && len(f) == 0 {
		f["rclone_provider"] = err.Error()
	}
	return conf
}

// Storages lists the destinations.
func (s *Service) Storages() []StorageView {
	var ms []model.Storage
	s.DB.Order("name").Find(&ms)
	out := make([]StorageView, len(ms))
	for i, m := range ms {
		out[i] = s.storageView(m)
	}
	return out
}

func (s *Service) storage(id uint) (*model.Storage, error) {
	var m model.Storage
	if err := s.DB.First(&m, id).Error; err != nil {
		return nil, NotFound("storage")
	}
	return &m, nil
}

// dest opens a destination's secrets for one operation.
func (s *Service) dest(m *model.Storage) (storage.Dest, error) {
	sk, err := s.Box.Open(m.SecretKey)
	if err != nil {
		return storage.Dest{}, err
	}
	rc, err := s.Box.Open(m.RcloneConfig)
	d := storage.Dest{Kind: m.Kind, Endpoint: m.Endpoint, Region: m.Region, Bucket: m.Bucket, Prefix: m.Prefix,
		AccessKey: m.AccessKey, SecretKey: sk, PathStyle: m.PathStyle, Path: m.Path, RcloneConfig: rc,
		TmpDir: filepath.Join(s.Cfg.TmpDir(), s.Proc), ChunkMB: s.Settings().S3ChunkMB}
	if m.Kind != "rclone" || err != nil {
		return d, err
	}
	if m.RcloneProvider != "" {
		p, perr := s.provider(m.RcloneProvider)
		for k, v := range storage.Section(rc) {
			// what the view shows to nobody is a secret here as well: an option the installed rclone does not
			// describe, and every option when it describes nothing. rclone works with the clear password, so
			// that is what an error of its could carry.
			o, ok := p.Option(k)
			if unknown := perr != nil || !ok; k != "type" && (unknown || o.Secret) {
				d.Secrets = append(d.Secrets, v)
				if clear := storage.Reveal(v); (unknown || o.Password) && utf8.ValidString(clear) {
					d.Secrets = append(d.Secrets, clear)
				}
			}
		}
	}
	// rclone rewrote its configuration (a refreshed token): store it, unless the destination was saved since
	// this operation read it — an administrator's edit, or another operation's refresh, wins.
	id, name, sealed := m.ID, m.Name, m.RcloneConfig
	d.Keep = &storage.Keeper{Save: func(conf string) {
		next := s.Box.Seal(conf)
		res := s.DB.Model(&model.Storage{}).Where("id = ? AND rclone_config = ?", id, sealed).Update("rclone_config", next)
		switch {
		case res.Error != nil:
			s.System("error", "storage.refresh", name, "the configuration rclone refreshed could not be stored: "+res.Error.Error())
		case res.RowsAffected == 1:
			sealed = next
		}
	}}
	return d, nil
}

func rcloneRemote(conf string) string {
	if i := strings.Index(conf, "["); i >= 0 {
		if j := strings.Index(conf[i:], "]"); j > 0 {
			return strings.TrimSpace(conf[i+1 : i+j])
		}
	}
	return ""
}

// SaveStorage creates (id 0) or edits a destination. Where it points is frozen while it holds backups: the
// catalog addresses files through it.
func (s *Service) SaveStorage(id uint, in StorageInput) (*StorageView, error) {
	for range 3 {
		// rclone may store a refreshed token between this edit's reading of the secrets it keeps and its
		// writing of them: the edit is then made again on what is stored now
		if v, err := s.saveStorage(id, in); err != errStale {
			return v, err
		}
	}
	return nil, Conflict("the destination is being changed by a running operation: try again")
}

var errStale = errors.New("the stored configuration changed while it was being edited")

func (s *Service) saveStorage(id uint, in StorageInput) (*StorageView, error) {
	m := &model.Storage{}
	if id != 0 {
		var err error
		if m, err = s.storage(id); err != nil {
			return nil, err
		}
	}
	for _, p := range []*string{&in.Name, &in.Endpoint, &in.Region, &in.Bucket, &in.AccessKey, &in.Path} {
		*p = strings.TrimSpace(*p)
	}
	in.Prefix = strings.Trim(strings.TrimSpace(in.Prefix), "/")
	f := map[string]string{}
	if !nameRe.MatchString(in.Name) {
		f["name"] = "letters, digits, dot, dash and underscore only"
	}
	read := m.RcloneConfig
	oldConf, _ := s.Box.Open(read)
	switch in.Kind {
	case "s3":
		if in.Bucket == "" {
			f["bucket"] = "required"
		}
		if in.Endpoint == "" && in.Region == "" {
			f["region"] = "give a region (AWS) or an endpoint (RustFS, MinIO…)"
		}
		if in.Endpoint != "" && !strings.HasPrefix(in.Endpoint, "http://") && !strings.HasPrefix(in.Endpoint, "https://") {
			f["endpoint"] = "must start with http:// or https://"
		}
		if in.AccessKey == "" {
			f["access_key"] = "required"
		}
		if in.SecretKey == "" && len(m.SecretKey) == 0 {
			f["secret_key"] = "required"
		}
		in.Path, in.RcloneConfig, in.RcloneProvider = "", "", ""
	case "local":
		in.RcloneConfig, in.RcloneProvider = "", ""
		if !filepath.IsAbs(in.Path) {
			f["path"] = "an absolute directory, such as /data/backups"
		}
		in.Path = filepath.Clean(in.Path)
	case "rclone":
		in.Path = strings.Trim(in.Path, "/")
		if in.RcloneProvider != "" {
			var old map[string]string
			if m.Kind == "rclone" && m.RcloneProvider == in.RcloneProvider {
				old = storage.Section(oldConf)
			}
			in.RcloneConfig = s.providerConfig(in, old, f)
			break
		}
		conf := in.RcloneConfig
		if conf == "" {
			conf = oldConf
		}
		if err := storage.ValidateRclone(conf); err != nil {
			f["rclone_config"] = err.Error()
		}
	default:
		f["kind"] = "pick a kind"
	}
	for k, v := range map[string]string{"endpoint": in.Endpoint, "region": in.Region, "bucket": in.Bucket, "prefix": in.Prefix,
		"access_key": in.AccessKey, "secret_key": in.SecretKey, "path": in.Path} {
		if strings.ContainsAny(v, "\r\n") {
			f[k] = "no line breaks"
		}
	}
	if len(f) > 0 {
		return nil, Invalid(f)
	}
	moved := id != 0 && (m.Kind != in.Kind || m.RcloneProvider != in.RcloneProvider || s.relocated(in, oldConf) || m.Endpoint != in.Endpoint ||
		m.Bucket != in.Bucket || m.Prefix != in.Prefix || m.Path != in.Path ||
		(in.RcloneConfig != "" && rcloneRemote(in.RcloneConfig) != rcloneRemote(oldConf)))
	was := *m
	m.Name, m.Kind, m.Endpoint, m.Region, m.Bucket, m.Prefix = in.Name, in.Kind, in.Endpoint, in.Region, in.Bucket, in.Prefix
	m.AccessKey, m.PathStyle, m.Path, m.RcloneProvider = in.AccessKey, in.PathStyle, in.Path, in.RcloneProvider
	if in.SecretKey != "" {
		m.SecretKey = s.Box.Seal(in.SecretKey)
	}
	if in.RcloneConfig != "" {
		m.RcloneConfig = s.Box.Seal(in.RcloneConfig)
	}
	// The checks and the write are one transaction on the database's only connection: a run cannot start, nor
	// finish and leave its backup, between the counting and the writing.
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if id == 0 {
			return tx.Create(m).Error
		}
		if moved {
			var held, writing int64
			tx.Model(&model.Backup{}).Where("storage_id = ? AND status = ?", id, "stored").Count(&held)
			if held > 0 {
				return Conflict("this destination holds " + itoa(held) + " stored backups: where it points cannot change (name and credentials can)")
			}
			tx.Model(&model.Run{}).Where("status IN ? AND job_id IN (?)", active, tx.Model(&model.Job{}).Select("id").Where("storage_id = ?", id)).Count(&writing)
			if writing > 0 {
				return Conflict("a run is writing to this destination: where it points cannot change now")
			}
		}
		// Written only if the row still is what this edit read — where it points, and the configuration (a token
		// rclone refreshed meanwhile): otherwise the edit is made again on what is stored now. "IS" also
		// matches a row that had no configuration; the provider of a row older than that column is NULL.
		res := tx.Model(m).Select("*").Where("rclone_config IS ? AND kind = ? AND COALESCE(rclone_provider, '') = ? AND endpoint = ? AND bucket = ? AND prefix = ? AND path = ?",
			read, was.Kind, was.RcloneProvider, was.Endpoint, was.Bucket, was.Prefix, was.Path).Updates(m)
		if res.Error == nil && res.RowsAffected == 0 {
			return errStale
		}
		return res.Error
	})
	if err != nil {
		if unique(err) {
			return nil, Invalid(map[string]string{"name": "this name is already in use"})
		}
		return nil, err
	}
	v := s.storageView(*m)
	return &v, nil
}

// DeleteStorage removes a destination that no job uses and that holds no backup.
func (s *Service) DeleteStorage(id uint) (*model.Storage, error) {
	m, err := s.storage(id)
	if err != nil {
		return nil, err
	}
	var names []string
	s.DB.Model(&model.Job{}).Where("storage_id = ?", id).Pluck("name", &names)
	if len(names) > 0 {
		return nil, Conflict("this destination is used by the jobs: " + strings.Join(names, ", "))
	}
	var held int64
	s.DB.Model(&model.Backup{}).Where("storage_id = ? AND status = ?", id, "stored").Count(&held)
	if held > 0 {
		return nil, Conflict("this destination still holds " + itoa(held) + " stored backups")
	}
	return m, s.DB.Delete(m).Error
}

// TestStorage writes, reads back and deletes a probe file.
func (s *Service) TestStorage(ctx context.Context, id uint) (*model.Storage, error) {
	m, err := s.storage(id)
	if err != nil {
		return nil, err
	}
	d, err := s.dest(m)
	if err != nil {
		return m, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if err := d.Probe(ctx); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return m, Failed("timed out: the destination did not answer")
		}
		return m, Failed(mask(err.Error(), d.SecretKey))
	}
	return m, nil
}

// BackupFilter selects catalog entries.
type BackupFilter struct {
	Server, Database, Status string
	JobID                    uint
	Limit, Offset            int
}

// Backups lists the catalog newest first with the total for the filter.
func (s *Service) Backups(f BackupFilter) ([]model.Backup, int64) {
	q := s.DB.Model(&model.Backup{})
	if f.Server != "" {
		q = q.Where("server_name = ?", f.Server)
	}
	if f.Database != "" {
		q = q.Where("database LIKE ?", "%"+f.Database+"%")
	}
	if f.JobID != 0 {
		q = q.Where("job_id = ?", f.JobID)
	}
	if f.Status == "" {
		f.Status = "stored"
	}
	if f.Status != "all" {
		q = q.Where("status = ?", f.Status)
	}
	var total int64
	q.Count(&total)
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 100
	}
	var out []model.Backup
	q.Order("id DESC").Limit(f.Limit).Offset(f.Offset).Find(&out)
	return out, total
}

func (s *Service) backupDest(id uint) (*model.Backup, storage.Dest, error) {
	var b model.Backup
	if err := s.DB.First(&b, id).Error; err != nil || b.Status != "stored" {
		return nil, storage.Dest{}, NotFound("backup")
	}
	st, err := s.storage(b.StorageID)
	if err != nil {
		return &b, storage.Dest{}, err
	}
	d, err := s.dest(st)
	return &b, d, err
}

// OpenBackup streams a stored file from its destination.
func (s *Service) OpenBackup(ctx context.Context, id uint) (*model.Backup, io.ReadCloser, error) {
	b, d, err := s.backupDest(id)
	if err != nil {
		return b, nil, err
	}
	r, err := d.Open(ctx, b.Path)
	if errors.Is(err, storage.ErrNotFound) {
		return b, nil, NotFound("the file " + b.Path + " in the destination was")
	}
	if err != nil {
		return b, nil, Failed(mask(err.Error(), d.SecretKey))
	}
	return b, r, nil
}

// DeleteBackup removes a stored file and marks it deleted; the entry stays as stored when the file cannot go.
func (s *Service) DeleteBackup(ctx context.Context, id uint) (*model.Backup, error) {
	b, d, err := s.backupDest(id)
	if err != nil {
		return b, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := d.Delete(ctx, b.Path); err != nil {
		return b, Failed(mask(err.Error(), d.SecretKey))
	}
	return b, s.DB.Model(b).Updates(map[string]any{"status": "deleted", "deleted_at": time.Now()}).Error
}
