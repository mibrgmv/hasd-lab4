// Package bitpack stores nondecreasing uint32 values relative to their first value.
package bitpack

import "math/bits"

// Append packs the differences in little-endian bit order. Equal values need no payload.
func Append(dst []byte, xs []uint32) ([]byte, byte) {
	base := xs[0]
	width := byte(bits.Len32(xs[len(xs)-1] - base))
	return appendBits(dst, xs, base, width), width
}

// AppendLow stores the low width bits of each value without subtracting a base.
func AppendLow(dst []byte, xs []uint32, width byte) []byte {
	return appendBits(dst, xs, 0, width)
}

func appendBits(dst []byte, xs []uint32, base uint32, width byte) []byte {
	mask := uint64(1)<<width - 1
	var buf uint64
	var used byte
	for _, x := range xs {
		buf |= (uint64(x-base) & mask) << used
		used += width
		for used >= 8 {
			dst = append(dst, byte(buf))
			buf >>= 8
			used -= 8
		}
	}
	if used != 0 {
		dst = append(dst, byte(buf))
	}
	return dst
}

// Get reads only the bytes containing the i-th difference (at most five).
func Get(data []byte, base uint32, width byte, i int) uint32 {
	if width == 0 {
		return base
	}
	start := i * int(width)
	end := (start + int(width) + 7) / 8
	var buf uint64
	for j := end - 1; j >= start/8; j-- {
		buf = buf<<8 | uint64(data[j])
	}
	return base + uint32((buf>>(start%8))&((1<<width)-1))
}
