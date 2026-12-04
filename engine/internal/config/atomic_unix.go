//go:build !windows

package config

import "os"

func replace(a, b string) error {
	if e := os.Rename(a, b); e != nil {
		return e
	}
	return nil
}
