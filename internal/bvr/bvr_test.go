package bvr

import (
	"math/rand"
	"slices"
	"testing"
)

func TestRuns(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for _, n := range []int{1, 2, 127, 128, 129, 256, 257, 2049, 4097} {
		for _, gap := range []int{1, 2, 3, 97} {
			rows := make([]uint32, n)
			var last uint32
			for i := range rows {
				last += 1 + uint32(rng.Intn(gap))
				rows[i] = last
			}
			for _, v := range []Vector{Packed(Encode(rows)), EliasFano(EncodeEF(rows))} {
				if !slices.Equal(v.Lookup(), rows) {
					t.Fatal("lookup")
				}
				for i, x := range rows {
					if v.Select(uint32(i+1)) != x {
						t.Fatal("select")
					}
				}
				var count uint32
				for x := uint32(0); x <= last+2; x++ {
					member := int(count) < n && rows[count] == x
					if member {
						count++
					}
					r, ok := v.Search(x)
					if r != count || ok != member {
						t.Fatalf("n=%d gap=%d row=%d rank=%d member=%v", n, gap, x, r, ok)
					}
				}
			}
		}
	}
}

func TestMaxPosition(t *testing.T) {
	rows := []uint32{1, 2, 5, 6, 7, 1<<32 - 1}
	for _, v := range []Vector{Packed(Encode(rows)), EliasFano(EncodeEF(rows))} {
		if !slices.Equal(v.Lookup(), rows) || v.Select(6) != rows[5] {
			t.Fatal("max uint32")
		}
	}

}
