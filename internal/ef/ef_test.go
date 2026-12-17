package ef

import (
	"bytes"
	"math/rand"
	"slices"
	"testing"
)

func TestLayoutExample(t *testing.T) {
	// L=2. Low parts are 3,1,0,2,3. One positions are 0,2,4,6,9.
	data := Append(nil, []uint32{3, 5, 8, 14, 23})
	if !bytes.Equal(data, []byte{0x87, 0x03, 0x55, 0x02}) {
		t.Fatalf("unexpected encoding %x", data)
	}
}

func TestGet(t *testing.T) {
	rng := rand.New(rand.NewSource(19))
	check := func(xs []uint32) {
		t.Helper()
		data := Append([]byte{42}, xs)
		tail := []byte{1, 2, 3}
		v, rest := Read(append(data, tail...)[1:], len(xs), xs[len(xs)-1])
		if !bytes.Equal(rest, tail) {
			t.Fatalf("wrong length for %d values", len(xs))
		}
		for _, i := range rng.Perm(len(xs)) {
			if x := v.Get(i); x != xs[i] {
				t.Fatalf("n=%d at %d: got %d, want %d", len(xs), i, x, xs[i])
			}
		}
	}
	check([]uint32{0})
	check([]uint32{^uint32(0)})
	check([]uint32{0, 0, 1, 2, 2, 5, 6, 7, 8})
	for _, n := range []int{7, 8, 9, 63, 64, 65, 255, 256, 257, 512, 4097} {
		xs := make([]uint32, n)
		check(xs)
		xs[n-1] = ^uint32(0) // long zero gaps in the high stream
		check(xs)
		for i := range xs {
			xs[i] = rng.Uint32()
		}
		slices.Sort(xs)
		check(xs)
	}
}
