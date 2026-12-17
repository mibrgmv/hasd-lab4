package index

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"hasd/lab4/internal/dataset"
)

func TestQueries(t *testing.T) {
	lists := dataset.Lists{}
	// One isolated row, exactly a full page and a list crossing two page boundaries.
	for row := uint32(1); row <= 3075; row++ {
		id := uint64(0)
		if row%3 == 0 {
			id = 42
		}
		if row == 3 {
			id = ^uint64(0)
		}
		lists[id] = append(lists[id], row)
	}
	for _, kind := range []Kind{RAW, GZIP, BVR} {
		t.Run(kind.String(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "index")
			if err := Build(path, kind, lists); err != nil {
				t.Fatal(err)
			}
			x, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer x.Close()
			if err = x.Check(kind, 3, 3075); err != nil {
				t.Fatal(err)
			}
			for _, id := range []uint64{0, 1, 42, ^uint64(0)} {
				rows := lists[id]
				out, err := x.Lookup(id)
				if err != nil || !slices.Equal(rows, out) {
					t.Fatal("lookup", id, err)
				}
				for _, k := range []uint32{0, uint32(len(rows)) + 1} {
					if _, err = x.Select(id, k); !errors.Is(err, ErrMissing) {
						t.Fatal("select bounds", k, err)
					}
				}
				for _, p := range []uint32{0, 1, 2, 3, 4, 5, 6, 1535, 1536, 1537, 1538, 3071, 3072, 3073, 3074, 3075, 3076, 1<<32 - 1} {
					n := sort.Search(len(rows), func(i int) bool { return rows[i] > p })
					if rank, err := x.Rank(id, p); err != nil || int(rank) != n {
						t.Fatal("rank", id, p, err)
					}
					if ok, err := x.Access(id, p); err != nil || ok != (n > 0 && rows[n-1] == p) {
						t.Fatal("access", id, p, err)
					}
					if n > 0 {
						if row, err := x.Select(id, uint32(n)); err != nil || row != rows[n-1] {
							t.Fatal("select", id, p, err)
						}
					}
					next, err := x.Next(id, p)
					if n == len(rows) {
						if !errors.Is(err, ErrMissing) {
							t.Fatal("missing next", id, p, err)
						}
					} else if err != nil || next != rows[n] {
						t.Fatal("next", id, p, err)
					}
				}
				for _, bounds := range [][2]uint32{{1, 3075}, {3, 3}, {13, 50}, {200, 2700}, {3070, 3075}} {
					lo, hi := bounds[0], bounds[1]
					var want uint32
					for _, r := range rows {
						if r >= lo && r <= hi {
							want++
						}
					}
					if count, err := x.Count(id, lo, hi); err != nil || count != want {
						t.Fatal("count", id, bounds, err)
					}
				}
				if _, err := x.Count(id, 5, 4); err == nil {
					t.Fatal("inverted interval")
				}
			}
		})
	}
}

func TestCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test")
	if err := Build(path, BVR, dataset.Lists{42: {1, 2}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 1
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	x, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if x.Checksum() {
		t.Fatal("missed corruption")
	}
	x.Close()
	if err = os.Truncate(path, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("accepted truncated index")
	}
}
