// Package model holds the tables of the application database.
package model

import "time"

// Roles.
const (
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleRead     = "read"
	RoleReport   = "report"
)

// Run and item statuses.
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSuccess   = "success"
	StatusPartial   = "partial"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
	StatusPending   = "pending" // a run item not yet started
)

// User is a console account.
type User struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	Username     string     `gorm:"uniqueIndex;not null" json:"username"`
	FullName     string     `json:"full_name"`
	Role         string     `gorm:"not null" json:"role"`
	Enabled      bool       `gorm:"not null" json:"enabled"`
	PasswordHash string     `json:"-"`
	CreatedAt    time.Time  `json:"created_at"`
	LastLoginAt  *time.Time `json:"last_login_at"`
}

// Session is a signed-in browser; TokenHash is the SHA-256 of the cookie value.
type Session struct {
	TokenHash string `gorm:"primaryKey"`
	UserID    uint   `gorm:"index"`
	ExpiresAt time.Time
	CreatedAt time.Time
}

// Server is a database server to back up. Secret columns are sealed by internal/secret.
type Server struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	Name          string    `gorm:"uniqueIndex;not null" json:"name"`
	Engine        string    `gorm:"not null" json:"engine"` // mysql | postgres
	Host          string    `json:"host"`
	Port          int       `json:"port"`
	DBUser        string    `json:"db_user"`
	DBPassword    []byte    `json:"-"`
	TLS           string    `json:"tls"`                  // default | disable | require | verify
	Mode          string    `gorm:"not null" json:"mode"` // direct | ssh
	SSHHost       string    `json:"ssh_host"`
	SSHPort       int       `json:"ssh_port"`
	SSHUser       string    `json:"ssh_user"`
	SSHAuth       string    `json:"ssh_auth"` // key | password
	SSHPassword   []byte    `json:"-"`
	SSHKey        []byte    `json:"-"`
	SSHPassphrase []byte    `json:"-"`
	SSHHostKey    string    `json:"ssh_host_key"` // "<type> <base64>", recorded on the first successful test
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Storage is a backup destination.
type Storage struct {
	ID           uint   `gorm:"primaryKey" json:"id"`
	Name         string `gorm:"uniqueIndex;not null" json:"name"`
	Kind         string `gorm:"not null" json:"kind"` // s3 | local | rclone
	Endpoint     string `json:"endpoint"`
	Region       string `json:"region"`
	Bucket       string `json:"bucket"`
	Prefix       string `json:"prefix"`
	AccessKey    string `json:"access_key"`
	SecretKey    []byte `json:"-"`
	PathStyle    bool   `json:"path_style"`
	Path         string `json:"path"` // local directory, or the path inside an rclone remote
	RcloneConfig []byte `json:"-"`
	// RcloneProvider is the rclone backend a provider form configured; empty for a hand-written configuration.
	RcloneProvider string    `json:"rclone_provider"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Job says which databases of a server go to which storage, when, and for how long.
type Job struct {
	ID        uint     `gorm:"primaryKey" json:"id"`
	Name      string   `gorm:"uniqueIndex;not null" json:"name"`
	ServerID  uint     `gorm:"index" json:"server_id"`
	StorageID uint     `gorm:"index" json:"storage_id"`
	Scope     string   `gorm:"not null" json:"scope"` // all | selected
	Databases []string `gorm:"serializer:json" json:"databases"`
	Exclude   []string `gorm:"serializer:json" json:"exclude"`
	Critical  []string `gorm:"serializer:json" json:"critical"`
	Cron      string   `json:"cron"`
	// Retention: backups younger than RetentionDays are kept (0 keeps everything); the first backup of each
	// month is kept RetentionMonths months and the first of each year RetentionYears years.
	RetentionDays   int       `json:"retention_days"`
	RetentionMonths int       `json:"retention_months"`
	RetentionYears  int       `json:"retention_years"`
	Enabled         bool      `json:"enabled"`
	Notify          string    `json:"notify"` // never | failure | always
	Recipients      string    `json:"recipients"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Run is one execution of a job. Names are copied so the history survives a deleted job.
type Run struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	JobID           uint       `gorm:"index" json:"job_id"`
	JobName         string     `json:"job_name"`
	ServerName      string     `json:"server_name"`
	Trigger         string     `json:"trigger"` // manual | schedule
	Status          string     `gorm:"index;not null" json:"status"`
	Stamp           string     `json:"stamp"` // YYYYMMDD_HHMM of the start, used in file names
	CancelRequested bool       `json:"cancel_requested"`
	OKCount         int        `json:"ok_count"`
	FailCount       int        `json:"fail_count"`
	Bytes           int64      `json:"bytes"`
	Error           string     `json:"error"`
	Log             string     `json:"log,omitempty"`
	CreatedBy       string     `json:"created_by"`
	CreatedAt       time.Time  `gorm:"index" json:"created_at"`
	StartedAt       *time.Time `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at"`
}

// RunItem is one database of a run.
type RunItem struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	RunID      uint       `gorm:"index" json:"run_id"`
	Database   string     `json:"database"`
	Status     string     `json:"status"`
	Bytes      int64      `json:"bytes"`
	Path       string     `json:"path"`
	Parts      string     `json:"-"` // temporary names of every attempt, one per line
	SHA256     string     `json:"sha256"`
	Error      string     `json:"error"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// Backup is a stored file (the catalog).
type Backup struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	RunID       uint       `gorm:"index" json:"run_id"`
	JobID       uint       `gorm:"index" json:"job_id"`
	StorageID   uint       `gorm:"index" json:"storage_id"`
	JobName     string     `json:"job_name"`
	ServerName  string     `gorm:"index" json:"server_name"`
	StorageName string     `json:"storage_name"`
	Database    string     `gorm:"index" json:"database"`
	Path        string     `json:"path"`
	Bytes       int64      `json:"bytes"`
	SHA256      string     `json:"sha256"`
	Class       string     `json:"class"`               // daily | monthly | yearly
	Status      string     `gorm:"index" json:"status"` // stored | deleted
	CreatedAt   time.Time  `gorm:"index" json:"created_at"`
	DeletedAt   *time.Time `json:"deleted_at"`
}

// Event is an audit entry (Kind "audit": a user did something) or a system log entry (Kind "system").
type Event struct {
	ID       uint      `gorm:"primaryKey" json:"id"`
	At       time.Time `gorm:"index" json:"at"`
	Kind     string    `gorm:"index" json:"kind"`
	Level    string    `json:"level"` // info | warn | error
	Username string    `gorm:"index" json:"username"`
	Role     string    `json:"role"`
	IP       string    `json:"ip"`
	Action   string    `gorm:"index" json:"action"`
	Target   string    `json:"target"`
	Result   string    `json:"result"` // ok | denied | error
	Detail   string    `json:"detail"`
}

// Setting is a key/value of the Settings page; Secret is sealed.
type Setting struct {
	Key    string `gorm:"primaryKey"`
	Value  string
	Secret []byte
}

// All lists every table for AutoMigrate.
func All() []any {
	return []any{&User{}, &Session{}, &Server{}, &Storage{}, &Job{}, &Run{}, &RunItem{}, &Backup{}, &Event{}, &Setting{}}
}
