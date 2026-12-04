package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/ssh"
	"jetfxp/server/internal/config"
	"jetfxp/server/internal/policy"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var ErrLogin = errors.New("authentication failed")
var workers = make(chan struct{}, 2)

func Hash(password string) (string, error) {
	if utf8.RuneCountInString(password) < 12 || len(password) > 1024 || !utf8.ValidString(password) {
		return "", errors.New("password must contain at least 12 characters and at most 1024 UTF-8 bytes")
	}
	salt := make([]byte, 16)
	if _, e := rand.Read(salt); e != nil {
		return "", e
	}
	workers <- struct{}{}
	defer func() { <-workers }()
	key := argon2.IDKey([]byte(password), salt, 3, 64*1024, 1, 32)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=3,p=1$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}
func Verify(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" || len(password) > 1024 {
		return false
	}
	var m, t uint32
	var p uint8
	if _, e := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); e != nil || m != 65536 || t != 3 || p != 1 {
		return false
	}
	salt, e := base64.RawStdEncoding.DecodeString(parts[4])
	if e != nil || len(salt) != 16 {
		return false
	}
	want, e := base64.RawStdEncoding.DecodeString(parts[5])
	if e != nil || len(want) != 32 {
		return false
	}
	workers <- struct{}{}
	defer func() { <-workers }()
	got := argon2.IDKey([]byte(password), salt, t, m, p, 32)
	return subtle.ConstantTimeCompare(got, want) == 1
}

type attempt struct {
	Count          int
	Since, Blocked time.Time
}
type Auth struct {
	mu       sync.Mutex
	attempts map[string]attempt
	dummy    string
}

func New() *Auth {
	d, _ := Hash("synthetic-dummy-credential-" + strconv.FormatInt(time.Now().UnixNano(), 10))
	return &Auth{attempts: map[string]attempt{}, dummy: d}
}
func (a *Auth) admit(ip, login string, s config.Security) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, v := range a.attempts {
		if now.Sub(v.Since) > time.Duration(s.WindowSeconds+s.BanSeconds)*time.Second {
			delete(a.attempts, k)
		}
	}
	if len(a.attempts) > 10000 {
		return false
	}
	for _, k := range []string{"ip:" + ip, "user:" + strings.ToLower(login)} {
		v := a.attempts[k]
		if now.Before(v.Blocked) {
			return false
		}
	}
	return true
}
func (a *Auth) failure(ip, login string, s config.Security) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for _, k := range []string{"ip:" + ip, "user:" + strings.ToLower(login)} {
		v := a.attempts[k]
		if now.Sub(v.Since) > time.Duration(s.WindowSeconds)*time.Second {
			v = attempt{Since: now}
		}
		v.Count++
		if v.Count >= s.LoginAttempts {
			v.Blocked = now.Add(time.Duration(s.BanSeconds) * time.Second)
		}
		a.attempts[k] = v
	}
}
func (a *Auth) Authenticate(c config.Config, login, password string, key ssh.PublicKey, ip netip.Addr, protocol string) (config.User, error) {
	ip = ip.Unmap()
	if len(login) > 1024 || !a.admit(ip.String(), login, c.Security) || !policy.IPAllowed(ip, c.Security.IPAccess) {
		return config.User{}, ErrLogin
	}
	fail := func() (config.User, error) { a.failure(ip.String(), login, c.Security); return config.User{}, ErrLogin }
	guest := strings.EqualFold(login, "anonymous") || strings.EqualFold(login, "ftp")
	var user *config.User
	for i := range c.Users {
		u := &c.Users[i]
		if guest && u.Guest || !guest && !u.Guest && strings.EqualFold(u.Login, login) {
			user = u
			break
		}
	}
	valid := false
	if key != nil {
		if user != nil && user.AuthMode != "Password" {
			for _, s := range user.PublicKeys {
				k, _, _, _, e := ssh.ParseAuthorizedKey([]byte(s))
				if e == nil && subtle.ConstantTimeCompare(k.Marshal(), key.Marshal()) == 1 {
					valid = true
				}
			}
		}
	} else {
		h := a.dummy
		if user != nil && user.PasswordHash != "" {
			h = user.PasswordHash
		}
		valid = Verify(h, password)
		if guest {
			valid = true
		}
		if user != nil && user.AuthMode == "Key" {
			valid = false
		}
	}
	if user == nil || !valid || !user.Enabled || !config.Contains(user.Protocols, protocol) || !policy.IPAllowed(ip, user.IPAccess) {
		return fail()
	}
	for _, g := range c.Groups {
		if g.ID == user.GroupID && g.Disabled {
			return fail()
		}
	}
	if guest && (c.Mode == "Private" || protocol == "Sftp") || !guest && c.Mode == "Public" {
		return fail()
	}
	if !a.admit(ip.String(), login, c.Security) {
		return config.User{}, ErrLogin
	}
	return *user, nil
}
func ValidateKeys(c config.Config) error {
	for _, u := range c.Users {
		if len(u.PublicKeys) > 32 {
			return errors.New("too many public keys")
		}
		for _, line := range u.PublicKeys {
			k, _, opts, rest, e := ssh.ParseAuthorizedKey([]byte(line))
			if e != nil || len(opts) > 0 || len(strings.TrimSpace(string(rest))) > 0 {
				return errors.New("invalid authorized key; options are not supported")
			}
			switch k.Type() {
			case ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521:
			case ssh.KeyAlgoRSA:
				if ck, ok := k.(ssh.CryptoPublicKey); ok {
					if r, ok := ck.CryptoPublicKey().(interface{ Size() int }); ok && r.Size() < 384 {
						return errors.New("RSA keys must have at least 3072 bits")
					}
				}
			default:
				return errors.New("unsupported public key algorithm")
			}
		}
	}
	return nil
}
