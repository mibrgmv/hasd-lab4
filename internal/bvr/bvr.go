// Package bvr indexes the runs of ones of a nonempty bitmap. Rows start at 1.
// Z[i], O[i] count zeros and ones through the end of one-run i.
// The trailing zeros are implicit. Only the one positions are needed at build time.
package bvr

import (
	"encoding/binary"
	"sort"

	"hasd/lab4/internal/bitpack"
)

const (
	blockSize  = 128
	headerSize = 14 // offset, base Z, base O, widths Z and O
)

var le = binary.LittleEndian

type Vector []byte

// Encode expects strictly increasing positive row numbers.
func Encode(rows []uint32) Vector {
	var z, o []uint32
	for i, x := range rows {
		if i+1 == len(rows) || rows[i+1] != x+1 {
			ones := uint32(i + 1)
			z = append(z, x-ones)
			o = append(o, ones)
		}
	}
	blocks := (len(z) + blockSize - 1) / blockSize
	data := make([]byte, 4+blocks*headerSize)
	le.PutUint32(data, uint32(len(z)))
	for b := 0; b < blocks; b++ {
		lo := b * blockSize
		hi := min(lo+blockSize, len(z))
		off := 4 + b*headerSize
		le.PutUint32(data[off:], uint32(len(data)))
		le.PutUint32(data[off+4:], z[lo])
		le.PutUint32(data[off+8:], o[lo])
		var wz, wo byte
		data, wz = bitpack.Append(data, z[lo:hi])
		data, wo = bitpack.Append(data, o[lo:hi])
		data[off+12], data[off+13] = wz, wo
	}
	return data
}

func (v Vector) Runs() int { return int(le.Uint32(v)) }

func (v Vector) pair(i int) (uint32, uint32) {
	b, j := i/blockSize, i%blockSize
	h := v[4+b*headerSize:]
	data := v[le.Uint32(h):]
	wz, wo := h[12], h[13]
	n := min(blockSize, v.Runs()-b*blockSize)
	z := bitpack.Get(data, le.Uint32(h[4:]), wz, j)
	o := bitpack.Get(data[(n*int(wz)+7)/8:], le.Uint32(h[8:]), wo, j)
	return z, o
}

// Select returns the row of occurrence k, numbered from 1.
func (v Vector) Select(k uint32) uint32 {
	i := sort.Search(v.Runs(), func(i int) bool { _, o := v.pair(i); return o >= k })
	z, _ := v.pair(i)
	return k + z
}

// Search returns rank and membership in one binary search. The first run
// ending at or after row either contains it or follows a gap containing it.
func (v Vector) Search(row uint32) (uint32, bool) {
	i := sort.Search(v.Runs(), func(i int) bool { z, o := v.pair(i); return z+o >= row })
	var prev uint32
	if i > 0 {
		_, prev = v.pair(i - 1)
	}
	if i == v.Runs() {
		return prev, false
	}
	z, _ := v.pair(i)
	if row <= z+prev {
		return prev, false
	}
	return row - z, true
}

func (v Vector) Lookup() []uint32 {
	_, n := v.pair(v.Runs() - 1)
	out := make([]uint32, 0, n)
	var prev uint32
	for i := 0; i < v.Runs(); i++ {
		z, o := v.pair(i)
		for prev < o {
			prev++
			out = append(out, z+prev)
		}
	}
	return out
}
