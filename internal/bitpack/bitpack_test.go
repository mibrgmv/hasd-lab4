package bitpack

import "testing"

func TestAllWidths(t *testing.T) {
	for w := 0; w <= 32; w++ {
		maxValue := (uint64(1) << w) - 1
		base := uint32(0)
		if w < 32 {
			base = 17
		}
		values := make([]uint32, 129)
		for i := range values {
			values[i] = base + uint32(maxValue*uint64(i)/128)
		}
		data, width := Append(nil, values)
		if int(width) != w || len(data) != (len(values)*w+7)/8 {
			t.Fatalf("width %d: bad size", w)
		}
		for i, x := range values {
			if y := Get(data, base, width, i); x != y {
				t.Fatalf("w=%d i=%d got %d want %d", w, i, y, x)
			}
		}
	}
}
