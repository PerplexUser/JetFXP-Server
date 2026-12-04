package config

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const Version = 1
const Redacted = "<unchanged>"

type Rule struct {
	Path    string            `json:"path"`
	Inherit bool              `json:"inherit"`
	Rights  map[string]string `json:"rights"`
}
type Mount struct {
	VirtualPath  string `json:"virtualPath"`
	PhysicalRoot string `json:"physicalRoot"`
}
type IPAccess struct {
	Allow []string `json:"allow"`
	Deny  []string `json:"deny"`
}
type User struct {
	ID           string   `json:"id"`
	Login        string   `json:"login"`
	DisplayName  string   `json:"displayName"`
	Enabled      bool     `json:"enabled"`
	Guest        bool     `json:"guest"`
	PasswordHash string   `json:"passwordHash,omitempty"`
	AuthMode     string   `json:"authMode"`
	PublicKeys   []string `json:"publicKeys"`
	GroupID      string   `json:"groupId"`
	Mounts       []Mount  `json:"mounts"`
	Rules        []Rule   `json:"rules"`
	Protocols    []string `json:"protocols"`
	Fxp          bool     `json:"fxp"`
	MaxSessions  int      `json:"maxSessions"`
	RateKiB      int64    `json:"rateKiB"`
	QuotaMiB     int64    `json:"quotaMiB"`
	IPAccess     IPAccess `json:"ipAccess"`
}
type Group struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
	Rules    []Rule `json:"rules"`
	Fxp      bool   `json:"fxp"`
}
type Listener struct {
	Type    string   `json:"type"`
	Port    int      `json:"port"`
	Bind    []string `json:"bind"`
	Enabled bool     `json:"enabled"`
	TLSMode string   `json:"tlsMode"`
}
type PortRange struct {
	First int `json:"first"`
	Last  int `json:"last"`
}
type Peer struct {
	CIDR      string    `json:"cidr"`
	Direction string    `json:"direction"`
	Ports     PortRange `json:"ports"`
}
type Fxp struct {
	Enabled bool   `json:"enabled"`
	Peers   []Peer `json:"peers"`
}
type Limits struct {
	MaxSessions     int   `json:"maxSessions"`
	PerIP           int   `json:"perIp"`
	PerUser         int   `json:"perUser"`
	MaxTransfers    int   `json:"maxTransfers"`
	RateKiB         int64 `json:"rateKiB"`
	IdleSeconds     int   `json:"idleSeconds"`
	TransferSeconds int   `json:"transferSeconds"`
	StopSeconds     int   `json:"stopSeconds"`
}
type Security struct {
	IPAccess      IPAccess `json:"ipAccess"`
	LoginAttempts int      `json:"loginAttempts"`
	WindowSeconds int      `json:"windowSeconds"`
	BanSeconds    int      `json:"banSeconds"`
}
type Config struct {
	SchemaVersion  int        `json:"schemaVersion"`
	Revision       int64      `json:"revision"`
	InstanceID     string     `json:"instanceId"`
	SetupCompleted bool       `json:"setupCompleted"`
	Mode           string     `json:"mode"`
	Listeners      []Listener `json:"listeners"`
	PassiveRange   PortRange  `json:"passiveRange"`
	PublicIPv4     string     `json:"publicIPv4"`
	LANCIDRs       []string   `json:"lanCidrs"`
	Fxp            Fxp        `json:"fxp"`
	Limits         Limits     `json:"limits"`
	Security       Security   `json:"security"`
	AutoStart      bool       `json:"autoStart"`
	Logging        Logging    `json:"logging"`
	Users          []User     `json:"users"`
	Groups         []Group    `json:"groups"`
	TLSIdentity    string     `json:"tlsIdentity"`
	SSHIdentity    string     `json:"sshIdentity"`
}

type Logging struct {
	MaxMiB   int  `json:"maxMiB"`
	Archives int  `json:"archives"`
	Debug    bool `json:"debug"`
}

func (l Logging) Effective() Logging {
	if l.MaxMiB == 0 {
		l.MaxMiB = 10
	}
	if l.Archives == 0 {
		l.Archives = 5
	}
	return l
}

func ID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return hex.EncodeToString(b[:4]) + "-" + hex.EncodeToString(b[4:6]) + "-" + hex.EncodeToString(b[6:8]) + "-" + hex.EncodeToString(b[8:10]) + "-" + hex.EncodeToString(b[10:])
}
func Defaults() Config {
	return Config{SchemaVersion: 1, Revision: 1, InstanceID: ID(), Mode: "Private", Logging: Logging{MaxMiB: 10, Archives: 5}, Listeners: []Listener{{Type: "Sftp", Port: 22, Bind: []string{"127.0.0.1", "::1"}, Enabled: true, TLSMode: "Required"}}, PassiveRange: PortRange{50000, 50100}, Limits: Limits{20, 5, 3, 10, 0, 300, 120, 15}, Security: Security{LoginAttempts: 5, WindowSeconds: 60, BanSeconds: 300}, Users: []User{}, Groups: []Group{}, Fxp: Fxp{Peers: []Peer{}}}
}

var Rights = []string{"list", "traverse", "read", "write", "overwrite", "append", "rename", "delete", "createDirectory", "removeDirectory", "setTimestamps"}

func ReadRules() []Rule {
	return []Rule{{Path: "/", Inherit: true, Rights: map[string]string{"list": "Allow", "traverse": "Allow", "read": "Allow"}}}
}
func FullRules() []Rule {
	r := Rule{Path: "/", Inherit: true, Rights: map[string]string{}}
	for _, k := range Rights {
		r.Rights[k] = "Allow"
	}
	return []Rule{r}
}
func Contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
func ValidID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}
func Validate(c Config) error {
	log := c.Logging.Effective()
	if log.MaxMiB < 1 || log.MaxMiB > 1024 || log.Archives < 1 || log.Archives > 50 {
		return errors.New("invalid log rotation limits")
	}
	if c.SchemaVersion != Version || !ValidID(c.InstanceID) || c.Revision < 1 || c.Revision >= 1<<63-1 {
		return errors.New("unsupported schema, invalid instance ID or revision")
	}
	if !Contains([]string{"Private", "Public", "Mixed"}, c.Mode) {
		return errors.New("invalid operating mode")
	}
	if c.PassiveRange.First < 1024 || c.PassiveRange.Last > 65535 || c.PassiveRange.Last < c.PassiveRange.First || c.PassiveRange.Last-c.PassiveRange.First > 10000 {
		return errors.New("invalid passive port range")
	}
	if len(c.Listeners) > 32 || len(c.Users) > 1000 || len(c.Groups) > 1000 {
		return errors.New("configuration size limit")
	}
	type binding struct {
		ip   netip.Addr
		port int
	}
	bindings := []binding{}
	for _, l := range c.Listeners {
		if !Contains([]string{"Ftp", "FtpsImplicit", "Sftp"}, l.Type) || l.Port < 1 || l.Port > 65535 || len(l.Bind) == 0 || len(l.Bind) > 32 {
			return errors.New("invalid listener")
		}
		if !Contains([]string{"Off", "Optional", "Required"}, l.TLSMode) {
			return errors.New("invalid TLS mode")
		}
		for _, a := range l.Bind {
			ip, e := netip.ParseAddr(a)
			if e != nil || ip.Is4In6() || ip.IsMulticast() {
				return fmt.Errorf("invalid bind address %q", a)
			}
			if !l.Enabled {
				continue
			}
			if l.Port >= c.PassiveRange.First && l.Port <= c.PassiveRange.Last {
				return errors.New("listener overlaps passive ports")
			}
			for _, previous := range bindings {
				if previous.port == l.Port && previous.ip.Is4() == ip.Is4() && (previous.ip == ip || previous.ip.IsUnspecified() || ip.IsUnspecified()) {
					return errors.New("overlapping listener bindings")
				}
			}
			bindings = append(bindings, binding{ip, l.Port})
		}
	}
	lim := c.Limits
	if lim.MaxSessions < 1 || lim.MaxSessions > 1000 || lim.PerIP < 1 || lim.PerIP > 1000 || lim.PerUser < 1 || lim.PerUser > 1000 || lim.MaxTransfers < 1 || lim.MaxTransfers > 100 || lim.RateKiB < 0 || lim.RateKiB > 1<<30 || lim.IdleSeconds < 30 || lim.IdleSeconds > 86400 || lim.TransferSeconds < 10 || lim.TransferSeconds > 3600 || lim.StopSeconds < 0 || lim.StopSeconds > 60 {
		return errors.New("invalid limits")
	}
	if c.Security.LoginAttempts < 1 || c.Security.LoginAttempts > 100 || c.Security.WindowSeconds < 1 || c.Security.WindowSeconds > 3600 || c.Security.BanSeconds < 1 || c.Security.BanSeconds > 86400 {
		return errors.New("invalid login protection")
	}
	cidrs := append(append([]string{}, c.Security.IPAccess.Allow...), c.Security.IPAccess.Deny...)
	cidrs = append(cidrs, c.LANCIDRs...)
	if c.PublicIPv4 != "" {
		ip, e := netip.ParseAddr(c.PublicIPv4)
		if e != nil || !ip.Is4() || ip.IsUnspecified() || ip.IsMulticast() {
			return errors.New("invalid public IPv4")
		}
	}
	groups := map[string]bool{}
	groupNames := map[string]bool{}
	for _, g := range c.Groups {
		if !ValidID(g.ID) || groups[g.ID] || groupNames[strings.ToLower(g.Name)] || strings.TrimSpace(g.Name) == "" {
			return errors.New("invalid/duplicate group")
		}
		groups[g.ID] = true
		groupNames[strings.ToLower(g.Name)] = true
		if e := validateRules(g.Rules); e != nil {
			return e
		}
	}
	names, ids := map[string]bool{}, map[string]bool{}
	guests := 0
	roots := map[string]bool{}
	for _, u := range c.Users {
		login := strings.ToLower(u.Login)
		if !ValidID(u.ID) || ids[u.ID] || names[login] || login == "" || len(login) > 128 || strings.ContainsAny(login, "\x00\r\n/\\:") {
			return errors.New("invalid/duplicate account")
		}
		ids[u.ID] = true
		names[login] = true
		if u.Guest {
			guests++
			if u.Fxp || Contains(u.Protocols, "Sftp") {
				return errors.New("guest cannot use SFTP or FXP")
			}
		} else if login == "anonymous" || login == "ftp" {
			return errors.New("reserved login")
		}
		if u.GroupID != "" && !groups[u.GroupID] {
			return errors.New("group does not exist")
		}
		if !Contains([]string{"Password", "Key", "Either"}, u.AuthMode) {
			return errors.New("invalid authentication mode")
		}
		if u.Enabled && !u.Guest {
			if (u.AuthMode == "Password" && u.PasswordHash == "") || (u.AuthMode == "Key" && len(u.PublicKeys) == 0) || (u.AuthMode == "Either" && u.PasswordHash == "" && len(u.PublicKeys) == 0) {
				return errors.New("enabled account needs credentials")
			}
		}
		if u.MaxSessions < 0 || u.MaxSessions > 1000 || u.RateKiB < 0 || u.RateKiB > 1<<30 || u.QuotaMiB < 0 || u.QuotaMiB > 1<<40 {
			return errors.New("invalid account limits")
		}
		if len(u.Protocols) == 0 {
			return errors.New("account needs protocols")
		}
		for _, p := range u.Protocols {
			if !Contains([]string{"Ftp", "Ftps", "Sftp"}, p) {
				return errors.New("invalid protocol")
			}
		}
		mounts := map[string]bool{}
		for _, m := range u.Mounts {
			v := strings.ToLower(m.VirtualPath)
			if !strings.HasPrefix(v, "/") || strings.Contains(v, "//") || strings.ContainsAny(v, "\\:\r\n\x00") || strings.Contains(v, "..") || v != "/" && strings.HasSuffix(v, "/") || mounts[v] || !filepath.IsAbs(m.PhysicalRoot) {
				return errors.New("invalid mount")
			}
			for prev := range mounts {
				if prev != "/" && v != "/" && (strings.HasPrefix(prev, v+"/") || strings.HasPrefix(v, prev+"/")) {
					return errors.New("overlapping virtual mounts")
				}
			}
			mounts[v] = true
			root := strings.ToLower(filepath.Clean(m.PhysicalRoot))
			for other, quota := range roots {
				if (u.QuotaMiB > 0 || quota) && (root == other || strings.HasPrefix(root, other+string(os.PathSeparator)) || strings.HasPrefix(other, root+string(os.PathSeparator))) {
					return errors.New("quota mounts may not overlap")
				}
			}
			roots[root] = u.QuotaMiB > 0
		}
		if u.Enabled && !mounts["/"] {
			return errors.New("enabled account needs a root mount")
		}
		if e := validateRules(u.Rules); e != nil {
			return e
		}
		cidrs = append(cidrs, u.IPAccess.Allow...)
		cidrs = append(cidrs, u.IPAccess.Deny...)
	}
	if guests > 1 {
		return errors.New("only one guest account allowed")
	}
	for _, x := range cidrs {
		if _, e := netip.ParsePrefix(x); e != nil {
			return fmt.Errorf("invalid CIDR %q", x)
		}
	}
	for _, p := range c.Fxp.Peers {
		n, e := netip.ParsePrefix(p.CIDR)
		if e != nil || !n.Addr().Is4() || n.Bits() == 0 || !Contains([]string{"Active", "Passive"}, p.Direction) {
			return errors.New("invalid FXP peer; explicit IPv4 CIDR required")
		}
		if p.Direction == "Active" && (p.Ports.First < 1024 || p.Ports.Last < p.Ports.First || p.Ports.Last > 65535) {
			return errors.New("invalid FXP target port range")
		}
	}
	for _, id := range []string{c.SSHIdentity, c.TLSIdentity} {
		if id != "" && !ValidID(id) {
			return errors.New("invalid identity reference")
		}
	}
	return nil
}
func validateRules(rs []Rule) error {
	for _, r := range rs {
		if !strings.HasPrefix(r.Path, "/") || strings.ContainsAny(r.Path, "\\:\r\n\x00") || strings.Contains(r.Path, "..") {
			return errors.New("invalid rule path")
		}
		for k, v := range r.Rights {
			if !Contains(Rights, k) || !Contains([]string{"Allow", "Deny", "Inherit"}, v) {
				return errors.New("invalid right")
			}
		}
	}
	return nil
}
func Clone(c Config) Config {
	b, _ := json.Marshal(c)
	var v Config
	_ = json.Unmarshal(b, &v)
	return v
}
func Redact(c Config) Config {
	c = Clone(c)
	for i := range c.Users {
		if c.Users[i].PasswordHash != "" {
			c.Users[i].PasswordHash = Redacted
		}
	}
	return c
}

type Store struct {
	mu       sync.RWMutex
	Dir      string
	c        Config
	recovery string
}

func Open(dir string) (*Store, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	s := &Store{Dir: dir}
	b, e := os.ReadFile(filepath.Join(dir, "config.json"))
	if os.IsNotExist(e) {
		s.c = Defaults()
		return s, s.write(s.c, false)
	}
	if e != nil {
		return nil, e
	}
	if s.c, e = ReadConfig(bytes.NewReader(b)); e != nil {
		return nil, e
	}
	return s, nil
}
func (s *Store) Get() Config { s.mu.RLock(); defer s.mu.RUnlock(); return Clone(s.c) }
func (s *Store) Apply(c Config, expected int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.recovery != "" {
		return errors.New("configuration recovery required")
	}
	if expected != s.c.Revision {
		return errors.New("revision conflict; reload configuration")
	}
	if c.InstanceID != s.c.InstanceID {
		return errors.New("instance ID is immutable")
	}
	for i := range c.Users {
		if c.Users[i].PasswordHash == Redacted {
			found := false
			for _, u := range s.c.Users {
				if u.ID == c.Users[i].ID {
					c.Users[i].PasswordHash = u.PasswordHash
					found = true
				}
			}
			if !found {
				return errors.New("unknown redacted credential")
			}
		}
	}
	c.Revision = s.c.Revision + 1
	if e := Validate(c); e != nil {
		return e
	}
	if e := s.write(c, true); e != nil {
		return e
	}
	s.c = Clone(c)
	return nil
}
func (s *Store) write(c Config, backup bool) error {
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	p := filepath.Join(s.Dir, "config.json")
	if backup {
		old, e := os.ReadFile(p)
		if e != nil {
			return e
		}
		if e = Atomic(p+".bak", old); e != nil {
			return e
		}
	}
	return Atomic(p, b)
}
func Atomic(p string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(p), ".commit-*")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	_ = f.Chmod(0600)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return replace(name, p)
}
