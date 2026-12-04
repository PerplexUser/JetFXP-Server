package policy

import (
	"errors"
	"jetfxp/server/internal/config"
	"net/netip"
	"path"
	"strings"
	"unicode/utf8"
)

var ErrDenied = errors.New("access denied")

func Path(cwd, input string) (string, error) {
	if !utf8.ValidString(input) || len(input) > 4096 || strings.ContainsAny(input, "\\:\x00\r\n<>\"|?*") || strings.HasPrefix(input, "//") {
		return "", ErrDenied
	}
	for _, c := range input {
		if c < 32 || c == 127 {
			return "", ErrDenied
		}
	}
	out := []string{}
	if !strings.HasPrefix(input, "/") {
		for _, s := range strings.Split(cwd, "/") {
			if s != "" {
				out = append(out, s)
			}
		}
	}
	for _, s := range strings.Split(input, "/") {
		switch s {
		case "", ".":
			continue
		case "..":
			if len(out) == 0 {
				return "", ErrDenied
			}
			out = out[:len(out)-1]
			continue
		}
		if strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || len(s) > 255 {
			return "", ErrDenied
		}
		stem := strings.ToUpper(strings.SplitN(s, ".", 2)[0])
		if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" || stem == "CONIN$" || stem == "CONOUT$" || len([]rune(stem)) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && strings.ContainsRune("123456789¹²³", []rune(stem)[3]) {
			return "", ErrDenied
		}
		out = append(out, s)
	}
	return "/" + strings.Join(out, "/"), nil
}
func match(p string, r config.Rule) bool {
	p = strings.ToLower(p)
	q := strings.ToLower(r.Path)
	return p == q || r.Inherit && (q == "/" || strings.HasPrefix(p, strings.TrimSuffix(q, "/")+"/"))
}
func level(p, right string, rules []config.Rule) (string, int) {
	value := ""
	best := -1
	for _, r := range rules {
		v := r.Rights[right]
		if v == "" || v == "Inherit" || !match(p, r) {
			continue
		}
		n := len(r.Path)
		if n > best || n == best && v == "Deny" {
			best = n
			value = v
		}
	}
	return value, best
}
func Effective(c config.Config, u config.User, p, right string) (bool, string) {
	for _, g := range c.Groups {
		if g.ID == u.GroupID && g.Disabled {
			return false, "disabled group"
		}
	}
	if v, _ := level(p, right, u.Rules); v != "" {
		return v == "Allow", "User"
	}
	for _, g := range c.Groups {
		if g.ID == u.GroupID {
			if v, _ := level(p, right, g.Rules); v != "" {
				return v == "Allow", "Group: " + g.Name
			}
		}
	}
	return false, "Default deny"
}
func Check(c config.Config, u config.User, p, right string) error {
	if ok, _ := Effective(c, u, p, right); !ok {
		return ErrDenied
	}
	parent := path.Dir(p)
	for {
		if ok, _ := Effective(c, u, parent, "traverse"); !ok {
			return ErrDenied
		}
		if parent == "/" {
			break
		}
		parent = path.Dir(parent)
	}
	return nil
}
func IPAllowed(a netip.Addr, r config.IPAccess) bool {
	a = a.Unmap()
	for _, s := range r.Deny {
		p, e := netip.ParsePrefix(s)
		if e == nil && p.Contains(a) {
			return false
		}
	}
	if len(r.Allow) == 0 {
		return true
	}
	for _, s := range r.Allow {
		p, e := netip.ParsePrefix(s)
		if e == nil && p.Contains(a) {
			return true
		}
	}
	return false
}
