// Package ef implements Elias-Fano for nonempty nondecreasing uint32 sequences.
// The caller stores the length and maximum. Both are known for BVR run ends.
package ef

import (
	"encoding/binary"
	"math/bits"
	"sort"

	"hasd/lab4/internal/bitpack"
)

const groupBytes = 32 // 256 high bits
var le = binary.LittleEndian

type Sequence struct {
	low, high, prefix []byte
	width             byte
}

// Layout: packed low bits, unary high bits, then one prefix count per
// complete group except the last. The final byte of each bitstream is padded.
func layout(n int, maximum uint32) (width byte, lowBytes, highBytes int) {
	width = byte(max(0, bits.Len32(maximum/uint32(n))-1))
	lowBytes = (n*int(width) + 7) / 8
	highBytes = (n + int(maximum>>width) + 7) / 8
	return
}

func Append(dst []byte, xs []uint32) []byte {
	width, _, size := layout(len(xs), xs[len(xs)-1])
	dst = bitpack.AppendLow(dst, xs, width)
	start := len(dst)
	dst = append(dst, make([]byte, size)...)
	high := dst[start:]
	for i, x := range xs {
		pos := int(x>>width) + i
		high[pos/8] |= 1 << (pos % 8)
	}
	var ones uint32
	for len(high) > groupBytes {
		for _, b := range high[:groupBytes] {
			ones += uint32(bits.OnesCount8(b))
		}
		dst = le.AppendUint32(dst, ones)
		high = high[groupBytes:]
	}
	return dst
}

// Read returns a zero-copy view and the bytes following this sequence.
func Read(data []byte, n int, maximum uint32) (Sequence, []byte) {
	width, a, size := layout(n, maximum)
	b := a + size
	end := b + 4*((size-1)/groupBytes)
	return Sequence{data[:a], data[a:b], data[b:end], width}, data[end:]
}

// selectOne finds the zero-based position of one i. Prefix counts let us
// skip arbitrarily long zero gaps and scan at most one 256-bit group.
func (s Sequence) selectOne(i int) int {
	g := sort.Search(len(s.prefix)/4, func(j int) bool { return int(le.Uint32(s.prefix[4*j:])) > i })
	if g > 0 {
		i -= int(le.Uint32(s.prefix[4*(g-1):]))
	}
	pos := g * groupBytes
	for ; pos+8 <= len(s.high); pos += 8 {
		count := bits.OnesCount64(le.Uint64(s.high[pos:]))
		if count > i {
			break
		}
		i -= count
	}
	for ; ; pos++ {
		b := s.high[pos]
		count := bits.OnesCount8(b)
		if i < count {
			for ; i > 0; i-- {
				b &= b - 1
			}
			return 8*pos + bits.TrailingZeros8(b)
		}
		i -= count
	}
}

func (s Sequence) Get(i int) uint32 {
	high := uint32(s.selectOne(i) - i)
	low := bitpack.Get(s.low, 0, s.width, i)
	return high<<s.width | low
}
