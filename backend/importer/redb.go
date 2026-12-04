package importer

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// Minimal read-only reader for redb (github.com/cberner/redb, file format v3,
// as written by redb 2.x–4.x) — just enough to list a `TableDefinition<&str,
// &str>` table. NyaTerm stores its .nya export payload as a redb database.
// Checksums are not verified: the payload was already authenticated by the
// AES-GCM envelope around it.

var redbMagic = []byte{'r', 'e', 'd', 'b', 0x1A, 0x0A, 0xA9, 0x0D, 0x0A}

const (
	redbLeafPage    = 1
	redbBranchPage  = 2
	redbSlotOffset  = 64
	redbSlotSize    = 128
	redbMaxDepth    = 32
	redbMaxEntries  = 1 << 20
	redbSuperHeader = 512
)

type redbFile struct {
	data           []byte
	pageSize       uint64
	dataOffset     uint64
	regionSize     uint64
	regionPagesOff uint64
	entries        int
}

// redbTables returns every table in the user table tree as name → (key → value),
// for the requested table names only.
func redbReadStrTables(data []byte, names ...string) (map[string]map[string]string, error) {
	if len(data) < redbSuperHeader || !bytes.Equal(data[:9], redbMagic) {
		return nil, errors.New("not a redb database")
	}
	pageSize := uint64(binary.LittleEndian.Uint32(data[12:16]))
	headerPages := uint64(binary.LittleEndian.Uint32(data[16:20]))
	maxDataPages := uint64(binary.LittleEndian.Uint32(data[20:24]))
	if pageSize < 512 || pageSize > 1<<24 || pageSize&(pageSize-1) != 0 {
		return nil, fmt.Errorf("redb: bad page size %d", pageSize)
	}
	f := &redbFile{
		data:           data,
		pageSize:       pageSize,
		dataOffset:     (redbSuperHeader + pageSize - 1) / pageSize * pageSize,
		regionSize:     (headerPages + maxDataPages) * pageSize,
		regionPagesOff: headerPages * pageSize,
	}
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}

	// The god byte's low bit names the primary commit slot; fall back to the
	// other slot if the primary one does not parse.
	primary := int(data[9] & 1)
	var lastErr error
	for _, slot := range []int{primary, 1 - primary} {
		out, err := f.readFromSlot(slot, want)
		if err == nil {
			return out, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (f *redbFile) readFromSlot(slot int, want map[string]bool) (map[string]map[string]string, error) {
	s := f.data[redbSlotOffset+slot*redbSlotSize : redbSlotOffset+(slot+1)*redbSlotSize]
	out := map[string]map[string]string{}
	if s[1] == 0 { // no user tables in this commit slot
		return nil, errors.New("redb: database has no tables")
	}
	f.entries = 0
	tables := map[string][]byte{}
	if err := f.walk(binary.LittleEndian.Uint64(s[8:16]), 0, func(k, v []byte) {
		if want[string(k)] {
			tables[string(k)] = append([]byte(nil), v...)
		}
	}); err != nil {
		return nil, fmt.Errorf("redb table tree: %w", err)
	}
	for name, def := range tables {
		// InternalTableDefinition: type(1) length(8) non_null(1) BtreeHeader{root(8) checksum(16) length(8)} …
		if len(def) < 18 {
			return nil, fmt.Errorf("redb: short definition for table %q", name)
		}
		rows := map[string]string{}
		if def[9] != 0 {
			if err := f.walk(binary.LittleEndian.Uint64(def[10:18]), 0, func(k, v []byte) {
				rows[string(k)] = string(v)
			}); err != nil {
				return nil, fmt.Errorf("redb table %q: %w", name, err)
			}
		}
		out[name] = rows
	}
	return out, nil
}

// page returns the bytes of an encoded PageNumber (index:20 | region:20 | order:5 at bit 59).
func (f *redbFile) page(raw uint64) ([]byte, error) {
	order := raw >> 59
	if order > 20 {
		return nil, fmt.Errorf("bad page order %d", order)
	}
	index := raw & (0x000F_FFFF >> order)
	region := (raw >> 20) & 0x000F_FFFF
	size := f.pageSize << order
	start := f.dataOffset + region*f.regionSize + f.regionPagesOff + index*size
	if start+size > uint64(len(f.data)) || start+size < start {
		return nil, fmt.Errorf("page r%d.%d/%d outside file", region, index, order)
	}
	return f.data[start : start+size], nil
}

// walk visits every key/value of a B+tree of variable-width keys and values.
func (f *redbFile) walk(root uint64, depth int, visit func(k, v []byte)) error {
	if depth > redbMaxDepth {
		return errors.New("tree too deep")
	}
	p, err := f.page(root)
	if err != nil {
		return err
	}
	n := int(binary.LittleEndian.Uint16(p[2:4]))
	switch p[0] {
	case redbBranchPage:
		children := 8 + 16*(n+1)
		if children+8*(n+1) > len(p) {
			return errors.New("branch page overflow")
		}
		for i := 0; i <= n; i++ {
			off := children + 8*i
			if err := f.walk(binary.LittleEndian.Uint64(p[off:off+8]), depth+1, visit); err != nil {
				return err
			}
		}
		return nil
	case redbLeafPage:
		f.entries += n
		if f.entries > redbMaxEntries {
			return errors.New("too many entries")
		}
		// key_end[n] then value_end[n]; offsets are absolute within the page.
		end := func(i int) (int, error) {
			off := 4 + 4*i
			if off+4 > len(p) {
				return 0, errors.New("leaf header overflow")
			}
			e := int(binary.LittleEndian.Uint32(p[off : off+4]))
			if e > len(p) {
				return 0, errors.New("leaf offset outside page")
			}
			return e, nil
		}
		prev := 4 + 8*n
		var keys [][2]int
		for i := 0; i < n; i++ {
			e, err := end(i)
			if err != nil || e < prev {
				return errors.New("bad leaf key offsets")
			}
			keys = append(keys, [2]int{prev, e})
			prev = e
		}
		for i := 0; i < n; i++ {
			e, err := end(n + i)
			if err != nil || e < prev {
				return errors.New("bad leaf value offsets")
			}
			visit(p[keys[i][0]:keys[i][1]], p[prev:e])
			prev = e
		}
		return nil
	default:
		return fmt.Errorf("unknown page type %d", p[0])
	}
}
