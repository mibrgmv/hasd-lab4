// Package dataset extracts one-based positions of every UserID in hits_v1.
package dataset

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
)

type Lists map[uint64][]uint32

func Read(r io.Reader) (Lists, error) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 64*1024), 64<<20)
	lists := Lists{}
	var row uint64
	for s.Scan() {
		row++
		if row > math.MaxUint32 {
			return nil, fmt.Errorf("too many rows for uint32 positions")
		}
		line := s.Bytes()
		for i := 0; i < 10; i++ {
			j := bytes.IndexByte(line, '\t')
			if j < 0 {
				return nil, fmt.Errorf("row %d: missing UserID (field 11)", row)
			}
			line = line[j+1:]
		}
		field, _, _ := bytes.Cut(line, []byte{'\t'})
		id, err := strconv.ParseUint(string(field), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", row, err)
		}
		lists[id] = append(lists[id], uint32(row))
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	if row == 0 {
		return nil, fmt.Errorf("empty dataset")
	}
	return lists, nil
}
