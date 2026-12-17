// Package bvr indexes the runs of ones of a nonempty bitmap. Rows start at 1.
// Z[i], O[i] count zeros and ones through the end of one-run i.
// The trailing zeros are implicit. Only the one positions are needed at build time.
package bvr

import (
	"encoding/binary"
	"sort"

	"hasd/lab4/internal/bitpack"
	"hasd/lab4/internal/ef"
)

const (
	blockSize  = 128
	headerSize = 14 // offset, base Z, base O, widths Z and O
)

var le = binary.LittleEndian

// Vector is a read-only view of either representation on disk.
type Vector struct {
	runs   int
	packed []byte
	z, o   ef.Sequence
}

func Packed(data []byte) Vector {
	return Vector{runs: int(le.Uint32(data)), packed: data}
}

func EliasFano(data []byte) Vector {
	n := int(le.Uint32(data))
	z, rest := ef.Read(data[12:], n, le.Uint32(data[4:]))
	o, _ := ef.Read(rest, n, le.Uint32(data[8:]))
	return Vector{runs: n, z: z, o: o}
}

// runEnds expects strictly increasing positive row numbers.
func runEnds(rows []uint32) (z, o []uint32) {
	for i, x := range rows {
		if i+1 == len(rows) || rows[i+1] != x+1 {
			ones := uint32(i + 1)
			z = append(z, x-ones)
			o = append(o, ones)
		}
	}
	return z, o
}

// EncodeEF writes the run count and maxima, then the two Elias-Fano sequences.
func EncodeEF(rows []uint32) []byte {
	z, o := runEnds(rows)
	data := le.AppendUint32(nil, uint32(len(z)))
	data = le.AppendUint32(data, z[len(z)-1])
	data = le.AppendUint32(data, o[len(o)-1])
	data = ef.Append(data, z)
	return ef.Append(data, o)
}

func Encode(rows []uint32) []byte {
	z, o := runEnds(rows)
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

func (v *Vector) Runs() int { return v.runs }

func (v *Vector) pair(i int) (uint32, uint32) {
	if v.packed == nil {
		return v.z.Get(i), v.o.Get(i)
	}
	b, j := i/blockSize, i%blockSize
	h := v.packed[4+b*headerSize:]
	data := v.packed[le.Uint32(h):]
	wz, wo := h[12], h[13]
	n := min(blockSize, v.Runs()-b*blockSize)
	z := bitpack.Get(data, le.Uint32(h[4:]), wz, j)
	o := bitpack.Get(data[(n*int(wz)+7)/8:], le.Uint32(h[8:]), wo, j)
	return z, o
}

// Select returns the row of occurrence k, numbered from 1.
func (v *Vector) Select(k uint32) uint32 {
	i := sort.Search(v.Runs(), func(i int) bool {
		if v.packed == nil {
			return v.o.Get(i) >= k
		}
		_, o := v.pair(i)
		return o >= k
	})
	if v.packed == nil {
		return k + v.z.Get(i)
	}
	z, _ := v.pair(i)
	return k + z
}

// Search returns rank and membership in one binary search. The first run
// ending at or after row either contains it or follows a gap containing it.
func (v *Vector) Search(row uint32) (uint32, bool) {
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

func (v *Vector) Lookup() []uint32 {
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
