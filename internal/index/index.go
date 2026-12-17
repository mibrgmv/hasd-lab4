// Package index provides the same queries over immutable disk formats.
// One Index is for sequential use: its gzip decoder reuses a scratch buffer.
package index

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"sort"
	"syscall"

	"hasd/lab4/internal/bvr"
)

type Kind byte

const (
	RAW Kind = iota
	GZIP
	BVR
	EF
	headerSize = 20
	entrySize  = 24
)

func Formats() []Kind { return []Kind{RAW, GZIP, BVR, EF} }

func (k Kind) String() string { return [...]string{"raw", "gzidx", "bvr", "ef"}[k] }

var le = binary.LittleEndian
var ErrMissing = errors.New("no such occurrence")

type Index struct {
	data  []byte
	kind  Kind
	users int
	rows  uint32
	dec   decoder
}
type list struct {
	data []byte
	n    int
}

// Open maps an index created by Build. Pages are fetched by the OS on demand.
func Open(path string) (*Index, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() < headerSize {
		return nil, errors.New("truncated header")
	}
	data, err := syscall.Mmap(int(f.Fd()), 0, int(info.Size()), syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		return nil, err
	}
	x := &Index{data: data, kind: Kind(data[4]), users: int(le.Uint32(data[8:])), rows: le.Uint32(data[12:])}
	if string(data[:4]) != "HIX1" || x.kind > EF || headerSize+x.users*entrySize > len(data) {
		x.Close()
		return nil, errors.New("invalid HIX1 index")
	}
	return x, nil
}

func (x *Index) Close() error { return syscall.Munmap(x.data) }
func (x *Index) Rows() uint32 { return x.rows }
func (x *Index) Users() int   { return x.users }

// Checksum is separate from Open to avoid scanning the file on a point query.
func (x *Index) Checksum() bool {
	start := headerSize + x.users*entrySize
	sum := crc32.NewIEEE()
	sum.Write(x.data[start:])
	sum.Write(x.data[:16])
	sum.Write([]byte{0, 0, 0, 0})
	sum.Write(x.data[headerSize:start])
	return sum.Sum32() == le.Uint32(x.data[16:])
}

func (x *Index) find(id uint64) (list, error) {
	x.dec.cached = -1
	i := sort.Search(x.users, func(i int) bool { return le.Uint64(x.data[headerSize+i*entrySize:]) >= id })
	if i == x.users {
		return list{}, nil
	}
	h := x.data[headerSize+i*entrySize:]
	if le.Uint64(h) != id {
		return list{}, nil
	}
	off, size, n := le.Uint64(h[8:]), le.Uint32(h[16:]), le.Uint32(h[20:])
	if off > uint64(len(x.data)) || uint64(size) > uint64(len(x.data))-off || n == 0 || n > x.rows {
		return list{}, errors.New("invalid directory entry")
	}
	if size == 0 || (x.kind == RAW && uint64(size) != 4*uint64(n)) ||
		(x.kind == GZIP && n > pageSize && int(size) < 8*((int(n)+pageSize-1)/pageSize)) ||
		(x.kind == BVR && size < 4) || (x.kind == EF && size < 14) {
		return list{}, errors.New("invalid list length")
	}
	return list{x.data[off : off+uint64(size)], int(n)}, nil
}

func (x *Index) vector(l list) bvr.Vector {
	if x.kind == EF {
		return bvr.EliasFano(l.data)
	}
	return bvr.Packed(l.data)
}

func searchRaw(data []byte, row uint32) (uint32, bool) {
	i := sort.Search(len(data)/4, func(i int) bool { return le.Uint32(data[4*i:]) > row })
	return uint32(i), i > 0 && le.Uint32(data[4*(i-1):]) == row
}

func (x *Index) search(l list, row uint32) (uint32, bool, error) {
	if l.n == 0 || row == 0 {
		return 0, false, nil
	}
	switch x.kind {
	case BVR, EF:
		v := x.vector(l)
		r, ok := v.Search(row)
		return r, ok, nil
	case GZIP:
		return x.dec.search(l, row)
	default:
		r, ok := searchRaw(l.data, row)
		return r, ok, nil
	}
}

func (x *Index) Rank(id uint64, row uint32) (uint32, error) {
	l, err := x.find(id)
	if err != nil {
		return 0, err
	}
	r, _, err := x.search(l, row)
	return r, err
}

func (x *Index) Access(id uint64, row uint32) (bool, error) {
	l, err := x.find(id)
	if err != nil {
		return false, err
	}
	_, ok, err := x.search(l, row)
	return ok, err
}

func (x *Index) selectAt(l list, k uint32) (uint32, error) {
	if k == 0 || int(k) > l.n {
		return 0, ErrMissing
	}
	i := int(k) - 1
	switch x.kind {
	case BVR, EF:
		v := x.vector(l)
		return v.Select(k), nil
	case GZIP:
		data, err := x.dec.page(l, i/pageSize)
		if err != nil {
			return 0, err
		}
		return le.Uint32(data[4*(i%pageSize):]), nil
	default:
		return le.Uint32(l.data[4*i:]), nil
	}
}

func (x *Index) Select(id uint64, k uint32) (uint32, error) {
	l, err := x.find(id)
	if err != nil {
		return 0, err
	}
	return x.selectAt(l, k)
}

func (x *Index) Next(id uint64, row uint32) (uint32, error) {
	l, err := x.find(id)
	if err != nil {
		return 0, err
	}
	r, _, err := x.search(l, row)
	if err != nil {
		return 0, err
	}
	if int(r) == l.n {
		return 0, ErrMissing
	}
	return x.selectAt(l, r+1)
}

func (x *Index) Count(id uint64, lo, hi uint32) (uint32, error) {
	if lo == 0 || hi < lo {
		return 0, errors.New("expected 1 <= lo <= hi")
	}
	l, err := x.find(id)
	if err != nil {
		return 0, err
	}
	a, _, err := x.search(l, lo-1)
	if err != nil {
		return 0, err
	}
	b, _, err := x.search(l, hi)
	return b - a, err
}

func (x *Index) Lookup(id uint64) ([]uint32, error) {
	l, err := x.find(id)
	if err != nil || l.n == 0 {
		return nil, err
	}
	if x.kind == BVR || x.kind == EF {
		v := x.vector(l)
		return v.Lookup(), nil
	}
	out := make([]uint32, l.n)
	for i := 0; i < l.n; {
		data := l.data
		if x.kind == GZIP {
			data, err = x.dec.page(l, i/pageSize)
			if err != nil {
				return nil, err
			}
		}
		for j := 0; j < len(data); j += 4 {
			out[i] = le.Uint32(data[j:])
			i++
		}
	}
	return out, nil
}

func (x *Index) Check(kind Kind, users, rows int) error {
	if x.kind != kind || x.users != users || int(x.rows) != rows || !x.Checksum() {
		return fmt.Errorf("wrong format, dataset or checksum for %s", kind)
	}
	return nil
}

// User returns the key and list length of directory entry i.
func (x *Index) User(i int) (uint64, uint32) {
	h := x.data[headerSize+i*entrySize:]
	return le.Uint64(h), le.Uint32(h[20:])
}
