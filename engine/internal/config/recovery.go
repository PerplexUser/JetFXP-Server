package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// OpenForAdministration keeps the protected local administration endpoint available
// after a damaged/unsupported configuration. It never silently writes defaults.
func OpenForAdministration(dir string) (*Store, error) {
	s, err := Open(dir)
	if err == nil {
		return s, nil
	}
	if _, statErr := os.Stat(filepath.Join(dir, "config.json")); statErr != nil {
		return nil, err
	}
	s = &Store{Dir: dir, c: Defaults(), recovery: err.Error()}
	if c, e := s.RecoveryCandidate(); e == nil {
		s.c.InstanceID = c.InstanceID
	}
	return s, nil
}

func (s *Store) RecoveryError() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.recovery
}

func ReadConfig(r io.Reader) (Config, error) {
	b, err := io.ReadAll(io.LimitReader(r, 1024*1024+1))
	if err != nil {
		return Config{}, err
	}
	if len(b) > 1024*1024 {
		return Config{}, errors.New("configuration exceeds 1 MiB")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var c Config
	if err = d.Decode(&c); err != nil {
		return c, err
	}
	if d.Decode(new(any)) != io.EOF {
		return c, errors.New("trailing configuration data")
	}
	c.Logging = c.Logging.Effective()
	return c, Validate(c)
}

func (s *Store) RecoveryCandidate() (Config, error) {
	f, err := os.Open(filepath.Join(s.Dir, "config.json.bak"))
	if err != nil {
		return Config{}, errors.New("no readable configuration backup")
	}
	defer f.Close()
	c, err := ReadConfig(f)
	if err != nil {
		return c, errors.New("configuration backup is invalid: " + err.Error())
	}
	// Recovery is always stopped. Listener autostart must be deliberately re-enabled.
	c.AutoStart = false
	return c, nil
}

// Recover is called only after full engine validation (roots, keys and policy).
// Preserve the damaged original and the last known backup for diagnosis/rollback.
func (s *Store) Recover(c Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.recovery == "" {
		return errors.New("configuration is not in recovery mode")
	}
	if err := Validate(c); err != nil {
		return err
	}
	c.InstanceID = s.c.InstanceID
	c.AutoStart = false
	c.Revision++
	p := filepath.Join(s.Dir, "config.json")
	preserved := filepath.Join(s.Dir, "config.corrupt-"+ID()+".json")
	if err := os.Rename(p, preserved); err != nil {
		return err
	}
	if err := s.write(c, false); err != nil {
		if rollback := os.Rename(preserved, p); rollback != nil {
			return errors.New("recovery write failed; original retained at " + preserved)
		}
		return err
	}
	s.c, s.recovery = c, ""
	return nil
}
