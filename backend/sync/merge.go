package sync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"
)

// A plan is built in memory before writing either side. Uploads read this
// frozen view so a push never needs to replace the user's local stores.
type plannedStore struct {
	SyncableStore
	plain    []byte
	original []byte
}

func (p *plannedStore) ExportPlain() ([]byte, error) {
	if p.plain == nil {
		return nil, os.ErrNotExist
	}
	return p.plain, nil
}

func exportOptional(st SyncableStore) ([]byte, error) {
	raw, err := st.ExportPlain()
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return raw, err
}

type mergePolicy struct {
	direction string
	keep      bool
	protected bool
}

func (m mergePolicy) choose(base, local, remote any) (any, bool) {
	switch {
	case reflect.DeepEqual(local, remote):
		return local, true
	case m.keep && local == nil:
		return remote, true
	case m.keep && remote == nil:
		return local, true
	case m.direction == "push":
		return local, true
	case m.direction == "pull":
		return remote, true
	case reflect.DeepEqual(base, local):
		return remote, true
	case reflect.DeepEqual(base, remote):
		return local, true
	}
	return nil, false
}

func indexRecords(v any) ([]string, map[string]any, bool) {
	rows, ok := v.([]any)
	if !ok && v != nil {
		return nil, nil, false
	}
	byID := map[string]any{}
	var order []string
	for _, row := range rows {
		id, _ := row.(string)
		if obj, ok := row.(map[string]any); ok {
			id, _ = obj["id"].(string)
		}
		if id == "" || byID[id] != nil {
			return nil, nil, false
		}
		order = append(order, id)
		byID[id] = row
	}
	return order, byID, true
}

// Only lists with stable unique IDs can be combined. Treat each record
// atomically, especially credentials and connection settings.
func (m mergePolicy) records(base, local, remote any) (any, bool) {
	_, b, bok := indexRecords(base)
	lo, l, lok := indexRecords(local)
	ro, r, rok := indexRecords(remote)
	if !bok || !lok || !rok {
		// With no stable keys a union cannot be computed safely.
		if m.keep && local != nil && remote != nil && !reflect.DeepEqual(local, remote) {
			return nil, false
		}
		return m.choose(base, local, remote)
	}
	if local == nil && remote == nil {
		return nil, true
	}
	if m.direction == "auto" && !m.keep {
		for id := range b {
			// Concurrent replacement of the same collection is ambiguous.
			if l[id] == nil && r[id] == nil && !reflect.DeepEqual(local, remote) {
				return nil, false
			}
		}
	}
	out := make([]any, 0, len(lo)+len(ro))
	seen := map[string]bool{}
	if m.direction == "pull" || (m.direction == "auto" && reflect.DeepEqual(local, base)) {
		lo, ro = ro, lo
	}
	for _, id := range append(lo, ro...) {
		if seen[id] {
			continue
		}
		seen[id] = true
		v, ok := m.choose(b[id], l[id], r[id])
		if !ok {
			return nil, false
		}
		if v != nil {
			out = append(out, v)
		}
	}
	return out, true
}

func (m mergePolicy) combine(base, local, remote any) (any, bool) {
	if reflect.DeepEqual(local, remote) {
		return local, true
	}
	if local == nil {
		return remote, true
	}
	if remote == nil {
		return local, true
	}
	if !m.keep && m.direction == "auto" {
		if v, ok := m.choose(base, local, remote); ok {
			return v, true
		}
	}
	l, lok := local.(map[string]any)
	r, rok := remote.(map[string]any)
	if !lok || !rok {
		if _, ok := local.([]any); ok {
			return m.records(base, local, remote)
		}
		return m.choose(base, local, remote)
	}
	b, _ := base.(map[string]any)
	out := map[string]any{}
	for k, v := range l {
		out[k] = v
	}
	for k, v := range r {
		out[k] = v
	}
	for k := range out {
		lv, hasL := l[k]
		rv, hasR := r[k]
		_, la := lv.([]any)
		_, ra := rv.([]any)
		if la || ra {
			value, ok := m.records(b[k], lv, rv)
			if !ok {
				return nil, false
			}
			out[k] = value
			continue
		}
		if !hasL || !hasR {
			if m.keep {
				continue
			}
			// Avoid guessing whether an absent configuration field was deleted.
			return nil, false
		}
		value, ok := m.choose(b[k], lv, rv)
		if !ok {
			return nil, false
		}
		out[k] = value
	}
	return out, true
}

func decodeValue(raw []byte) (any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if !json.Valid(raw) {
		return nil, fmt.Errorf("invalid sync JSON")
	}
	err := dec.Decode(&v)
	return v, err
}

type syncData map[string][]byte

func readSyncData(files []string, dir string, key []byte) (syncData, error) {
	data := syncData{}
	if dir == "" {
		return data, nil
	}
	for _, name := range files {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if key != nil {
			raw, err = decryptBytes(string(raw), key)
			if err != nil {
				return nil, err
			}
		}
		data[name] = raw
	}
	return data, nil
}

// Protected background overwrites may only add records. A change to
// an existing record, a deletion or an unknown baseline needs confirmation.
func additionsOnly(base, next any) bool {
	if reflect.DeepEqual(base, next) {
		return true
	}
	if base == nil {
		return true
	}
	if before, ok := base.(map[string]any); ok {
		after, ok := next.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range before {
			if _, exists := after[k]; !exists || !additionsOnly(v, after[k]) {
				return false
			}
		}
		return true
	}
	_, a, ok := indexRecords(base)
	_, b, ok2 := indexRecords(next)
	if !ok || !ok2 {
		return false
	}
	for id, row := range a {
		if !reflect.DeepEqual(row, b[id]) {
			return false
		}
	}
	return true
}

func (s *SyncService) pauseOverwrite() (*SyncResult, error) {
	s.updateLastSyncResult("paused", "")
	return &SyncResult{Code: "paused"}, nil
}

func (s *SyncService) reconcile(files []string, base, remote syncData, policy mergePolicy, remoteTime time.Time,
	publish func([]SyncableStore) (*SyncResult, error)) (*SyncResult, error) {
	if err := requireStores(s.stores, files); err != nil {
		return nil, err
	}
	var plan []SyncableStore
	var imports []*plannedStore
	upload := false
	for _, st := range s.stores {
		name := st.BlobName()
		if !slices.Contains(files, name) {
			continue
		}
		original, err := exportOptional(st)
		if err != nil {
			return nil, err
		}
		b, err := decodeValue(base[name])
		if err != nil {
			return nil, err
		}
		l, err := decodeValue(original)
		if err != nil {
			return nil, err
		}
		r, err := decodeValue(remote[name])
		if err != nil {
			return nil, err
		}
		if policy.protected && !reflect.DeepEqual(l, r) {
			if !additionsOnly(b, l) || !additionsOnly(b, r) || (b == nil && l != nil && r != nil) {
				return s.pauseOverwrite()
			}
		}
		merged, ok := policy.combine(b, l, r)
		if !ok {
			if policy.protected {
				return s.pauseOverwrite()
			}
			s.updateLastSyncResult("conflict", "")
			return &SyncResult{Direction: SyncConflict, Conflict: &ConflictInfo{LocalTime: getConfigModTime(s.dataDir), RemoteTime: remoteTime}}, nil
		}
		p := &plannedStore{SyncableStore: st, original: original, plain: original}
		if !reflect.DeepEqual(l, merged) {
			p.plain, err = json.Marshal(merged)
			if err != nil {
				return nil, err
			}
			imports = append(imports, p)
		}
		if !reflect.DeepEqual(r, merged) {
			upload = true
		}
		plan = append(plan, p)
	}

	if policy.protected && upload && len(imports) > 0 {
		return s.pauseOverwrite()
	}
	if (policy.direction == "push" || (policy.direction == "auto" && upload)) && len(imports) > 0 {
		// A directed push or an interrupted import can leave remote-only
		// rows behind. Don't interpret those missing rows as local deletions.
		if err := s.setMergePending(true); err != nil {
			return nil, err
		}
	}
	result := &SyncResult{Code: SyncResultUpToDate}
	if upload && policy.direction != "pull" {
		var err error
		result, err = publish(plan)
		if err != nil || result.Direction == SyncConflict {
			return result, err
		}
	}
	if policy.direction != "push" && len(imports) > 0 {
		for _, p := range imports {
			current, err := exportOptional(p.SyncableStore)
			if err != nil {
				return nil, err
			}
			if !bytes.Equal(current, p.original) {
				return nil, fmt.Errorf("local %s changed during sync", p.BlobName())
			}
		}
		for _, p := range imports {
			if err := p.ImportPlain(p.plain); err != nil {
				return nil, err
			}
		}
		result = &SyncResult{Direction: SyncPull, Code: SyncResultPulled}
	}
	if policy.direction == "auto" {
		if err := s.setMergePending(false); err != nil {
			return nil, err
		}
	}
	s.updateLastSyncResult("success", "")
	return result, nil
}

func (s *SyncService) setMergePending(pending bool) error {
	cfg, err := s.configStore.Load()
	if err != nil || cfg.MergePending == pending {
		return err
	}
	cfg.MergePending = pending
	return s.configStore.Save(cfg)
}

// Snapshot transports have no commit history. Cache one encrypted base,
// bound to its agreed hash. Missing or stale data falls back to conflict.
func (s *SyncService) cacheSnapshotBase(hash string, files []string, stores []SyncableStore) {
	key, err := s.keychain.GetEncryptionKey()
	if err != nil {
		return
	}
	data := syncData{}
	hashes := map[string]string{}
	for _, st := range stores {
		name := st.BlobName()
		if !slices.Contains(files, name) {
			continue
		}
		raw, err := exportOptional(st)
		if err != nil {
			return
		}
		data[name] = raw
		hashes[name], err = canonicalPlainHash(raw)
		if err != nil {
			return
		}
	}
	if aggregateHash(hashes) != hash {
		return
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	ciphertext, err := encryptBytesWithAAD(raw, key, []byte(hash))
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(s.configDir, "snapshot-base.enc"), []byte(ciphertext), 0600)
}

func (s *SyncService) loadSnapshotBase(hash string, key []byte) syncData {
	if hash == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(s.configDir, "snapshot-base.enc"))
	if err != nil {
		return nil
	}
	plain, err := decryptBytesWithAAD(string(raw), key, []byte(hash))
	if err != nil {
		return nil
	}
	var data syncData
	if json.Unmarshal(plain, &data) != nil {
		return nil
	}
	return data
}
