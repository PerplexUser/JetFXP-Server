package storage

import (
	"strings"
	"time"
)

func (f *FS) quota() *quota {
	f.M.mu.Lock()
	defer f.M.mu.Unlock()
	q := f.M.quotas[f.U.ID]
	if q == nil {
		q = &quota{}
		f.M.quotas[f.U.ID] = q
	}
	return q
}

// Protocol writes reserve bytes under q.mu; only actual bytes remain charged.
// External changes are reconciled on open and every two seconds during upload.
// An unreadable tree fails closed, never resets usage to zero.
func (f *FS) reconcile(q *quota, force bool) error {
	var roots []string
	for _, m := range f.mounts {
		roots = append(roots, m.PhysicalRoot)
	}
	key := strings.Join(roots, "\x00")
	if !force && q.roots == key && time.Since(q.last) < 2*time.Second {
		return nil
	}
	used, err := f.scan()
	if err != nil {
		return err
	}
	q.used, q.last, q.roots = used, time.Now(), key
	return nil
}
func (f *FS) invalidateQuota() func() {
	if f.U.QuotaMiB == 0 {
		return func() {}
	}
	q := f.quota()
	q.mu.Lock()
	return func() { q.last = time.Time{}; q.mu.Unlock() }
}
