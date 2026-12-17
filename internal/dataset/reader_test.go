package dataset

import (
	"slices"
	"strings"
	"testing"
)

func TestReader(t *testing.T) {
	prefix := strings.Repeat("x\t", 10)
	row := prefix + "18446744073709551615\tmore\n"
	lists, err := Read(strings.NewReader(row + prefix + "0\tmore\n" + row))
	if err != nil || !slices.Equal(lists[^uint64(0)], []uint32{1, 3}) || !slices.Equal(lists[0], []uint32{2}) {
		t.Fatal(lists, err)
	}
	for _, s := range []string{"", "abc", prefix + "-1", prefix + "abc"} {
		if _, err := Read(strings.NewReader(s)); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
}
