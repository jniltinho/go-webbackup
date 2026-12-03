package service

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/robfig/cron/v3"

	"go-webbackup/internal/model"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// JobInput is a job form.
type JobInput struct {
	Name            string   `json:"name"`
	ServerID        uint     `json:"server_id"`
	StorageID       uint     `json:"storage_id"`
	Scope           string   `json:"scope"`
	Databases       []string `json:"databases"`
	Exclude         []string `json:"exclude"`
	Critical        []string `json:"critical"`
	Cron            string   `json:"cron"`
	RetentionDays   int      `json:"retention_days"`
	RetentionMonths int      `json:"retention_months"`
	RetentionYears  int      `json:"retention_years"`
	Enabled         bool     `json:"enabled"`
	Notify          string   `json:"notify"`
	Recipients      string   `json:"recipients"`
}

// JobView is a job with what the list shows about it.
type JobView struct {
	model.Job
	ServerName  string     `json:"server_name"`
	Engine      string     `json:"engine"`
	StorageName string     `json:"storage_name"`
	LastRun     *model.Run `json:"last_run"`
	Active      bool       `json:"active"`
	NextRun     *time.Time `json:"next_run"`
	// Progress is set while the last run is active: how far it is, for the list to show without opening it.
	Progress *RunProgress `json:"progress,omitempty"`
}

// RunProgress is how far an active run is: databases finished of all, the one in hand, bytes written so far.
type RunProgress struct {
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Current string `json:"current"`
	Bytes   int64  `json:"bytes"`
}

func (s *Service) progress(runID uint) *RunProgress {
	var items []model.RunItem
	s.DB.Select("database", "status", "bytes").Where("run_id = ?", runID).Order("id").Find(&items)
	p := &RunProgress{Total: len(items)}
	for _, it := range items {
		switch it.Status {
		case model.StatusPending:
			continue
		case model.StatusRunning:
			p.Current = it.Database
		default:
			p.Done++
		}
		p.Bytes += it.Bytes
	}
	return p
}

func clean(list []string) []string {
	seen, out := map[string]bool{}, []string{}
	for _, v := range list {
		if v = strings.TrimSpace(v); v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

func (s *Service) nextRun(spec string) *time.Time {
	sch, err := cron.ParseStandard(spec)
	if spec == "" || err != nil {
		return nil
	}
	return ptr(sch.Next(time.Now().In(s.Loc)))
}

func (s *Service) jobView(j model.Job) JobView {
	v := JobView{Job: j}
	var srv model.Server
	if s.DB.First(&srv, j.ServerID).Error == nil {
		v.ServerName, v.Engine = srv.Name, srv.Engine
	}
	s.DB.Model(&model.Storage{}).Where("id = ?", j.StorageID).Pluck("name", &v.StorageName)
	var last model.Run
	if s.DB.Omit("log").Where("job_id = ?", j.ID).Order("id DESC").First(&last).Error == nil {
		v.LastRun = &last
		v.Active = oneOf(last.Status, model.StatusQueued, model.StatusRunning)
		if v.Active {
			v.Progress = s.progress(last.ID)
		}
	}
	if j.Enabled {
		v.NextRun = s.nextRun(j.Cron)
	}
	return v
}

// Jobs lists the jobs.
func (s *Service) Jobs() []JobView {
	var js []model.Job
	s.DB.Order("name").Find(&js)
	out := make([]JobView, len(js))
	for i, j := range js {
		out[i] = s.jobView(j)
	}
	return out
}

func (s *Service) job(id uint) (*model.Job, error) {
	var j model.Job
	if err := s.DB.First(&j, id).Error; err != nil {
		return nil, NotFound("job")
	}
	return &j, nil
}

// SaveJob creates (id 0) or edits a job.
func (s *Service) SaveJob(id uint, in JobInput) (*JobView, error) {
	j := &model.Job{}
	if id != 0 {
		var err error
		if j, err = s.job(id); err != nil {
			return nil, err
		}
	}
	in.Name, in.Cron = strings.TrimSpace(in.Name), strings.Join(strings.Fields(in.Cron), " ")
	in.Databases, in.Exclude, in.Critical = clean(in.Databases), clean(in.Exclude), clean(in.Critical)
	f := map[string]string{}
	if in.Name == "" || len(in.Name) > 80 {
		f["name"] = "required, up to 80 characters"
	}
	if _, err := s.server(in.ServerID); err != nil {
		f["server_id"] = "pick a server"
	}
	if _, err := s.storage(in.StorageID); err != nil {
		f["storage_id"] = "pick a destination"
	}
	switch in.Scope {
	case "all":
		in.Databases = []string{}
	case "selected":
		in.Exclude = []string{}
		if len(in.Databases) == 0 {
			f["databases"] = "select at least one database"
		}
	default:
		f["scope"] = "pick a scope"
	}
	if in.Cron != "" {
		if _, err := cron.ParseStandard(in.Cron); err != nil || len(strings.Fields(in.Cron)) != 5 {
			f["cron"] = "five fields: minute hour day month weekday (for example 5 3 * * *)"
		}
	}
	if in.RetentionDays < 0 || in.RetentionMonths < 0 || in.RetentionYears < 0 {
		f["retention_days"] = "zero or more"
	}
	if in.Notify == "" {
		in.Notify = "never"
	}
	if !oneOf(in.Notify, "never", "failure", "always") {
		f["notify"] = "pick never, failure or always"
	}
	in.Recipients = strings.Join(clean(strings.FieldsFunc(in.Recipients, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' })), ", ")
	if in.Notify != "never" && in.Recipients == "" {
		f["recipients"] = "give at least one e-mail address"
	}
	for _, a := range strings.Split(in.Recipients, ", ") {
		if a != "" && (!strings.Contains(a, "@") || strings.ContainsAny(a, "\r\n<>")) {
			f["recipients"] = "not an e-mail address: " + a
		}
	}
	if len(f) > 0 {
		return nil, Invalid(f)
	}
	j.Name, j.ServerID, j.StorageID, j.Scope = in.Name, in.ServerID, in.StorageID, in.Scope
	j.Databases, j.Exclude, j.Critical, j.Cron = in.Databases, in.Exclude, in.Critical, in.Cron
	j.RetentionDays, j.RetentionMonths, j.RetentionYears = in.RetentionDays, in.RetentionMonths, in.RetentionYears
	j.Enabled, j.Notify, j.Recipients = in.Enabled, in.Notify, in.Recipients
	if err := s.DB.Save(j).Error; err != nil {
		if unique(err) {
			return nil, Invalid(map[string]string{"name": "this name is already in use"})
		}
		return nil, err
	}
	v := s.jobView(*j)
	return &v, nil
}

// DeleteJob removes an idle job; its runs and backups stay in the history and the catalog.
func (s *Service) DeleteJob(id uint) (*model.Job, error) {
	j, err := s.job(id)
	if err != nil {
		return nil, err
	}
	var active int64
	s.DB.Model(&model.Run{}).Where("job_id = ? AND status IN ?", id, []string{model.StatusQueued, model.StatusRunning}).Count(&active)
	if active > 0 {
		return nil, Conflict("this job has a run queued or running")
	}
	return j, s.DB.Delete(j).Error
}

// Schedule is an enabled job with a cron expression, for the scheduler.
type Schedule struct {
	JobID uint
	Cron  string
}

// Schedules lists what the scheduler must fire.
func (s *Service) Schedules() []Schedule {
	var out []Schedule
	s.DB.Model(&model.Job{}).Select("id AS job_id, cron").Where("enabled = ? AND cron <> ''", true).Scan(&out)
	return out
}
