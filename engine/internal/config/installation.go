package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

// ConsumeInstallationStartup carries an explicit setup choice across service
// creation, without letting the installer become a second configuration writer.
func (s *Store) ConsumeInstallationStartup() error {
	p := filepath.Join(s.Dir, "installation-startup.json")
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var choice struct {
		AutoStart bool `json:"autoStart"`
	}
	d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})))
	d.DisallowUnknownFields()
	if err = d.Decode(&choice); err != nil {
		return err
	}
	c := s.Get()
	if !c.SetupCompleted && s.RecoveryError() == "" {
		c.AutoStart = choice.AutoStart
		if err = s.Apply(c, c.Revision); err != nil {
			return err
		}
	}
	return os.Remove(p)
}
