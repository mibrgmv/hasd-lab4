package index

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"sort"
)

const pageSize = 1024

// Short lists are a single gzip stream. Long lists start with a table
// of (last row, byte offset) for each independent page.
func compressList(rows []uint32, w *gzip.Writer) []byte {
	pages := (len(rows) + pageSize - 1) / pageSize
	var buf bytes.Buffer
	if pages > 1 {
		buf.Write(make([]byte, 8*pages))
	}
	for p := 0; p < pages; p++ {
		part := rows[p*pageSize : min(len(rows), (p+1)*pageSize)]
		if pages > 1 {
			h := buf.Bytes()[8*p:]
			le.PutUint32(h, part[len(part)-1])
			le.PutUint32(h[4:], uint32(buf.Len()))
		}
		w.Reset(&buf)
		// bytes.Buffer has no write or close errors.
		w.Write(rawBytes(part))
		w.Close()
	}
	return buf.Bytes()
}

type decoder struct {
	cached int // page number, reset for each query
	reader gzip.Reader
	src    bytes.Reader
	buf    [pageSize*4 + 1]byte
}

// page returns a temporary view, valid until the next call on this decoder.
func (d *decoder) page(l list, p int) ([]byte, error) {
	size := min(pageSize, l.n-p*pageSize) * 4
	if p == d.cached {
		return d.buf[:size], nil
	}
	d.cached = -1
	data := l.data
	if l.n > pageSize {
		start := le.Uint32(data[p*8+4:])
		end := uint32(len(data))
		if (p+1)*pageSize < l.n {
			end = le.Uint32(data[p*8+12:])
		}
		if start > end || int(end) > len(data) {
			return nil, fmt.Errorf("invalid gzip offsets for page %d", p)
		}
		data = data[start:end]
	}
	d.src.Reset(data)
	if err := d.reader.Reset(&d.src); err != nil {
		return nil, err
	}
	// Reading one extra byte forces validation of the gzip trailer.
	if _, err := io.ReadFull(&d.reader, d.buf[:size]); err != nil {
		return nil, err
	}
	if n, err := d.reader.Read(d.buf[size:]); n != 0 || err != io.EOF {
		return nil, fmt.Errorf("invalid gzip trailer on page %d (%v)", p, err)
	}
	d.cached = p
	return d.buf[:size], nil
}

func (d *decoder) search(l list, row uint32) (uint32, bool, error) {
	p := 0
	if l.n > pageSize {
		pages := (l.n + pageSize - 1) / pageSize
		p = sort.Search(pages, func(i int) bool { return le.Uint32(l.data[8*i:]) >= row })
		if p == pages {
			return uint32(l.n), false, nil
		}
	}
	data, err := d.page(l, p)
	if err != nil {
		return 0, false, err
	}
	rank, found := searchRaw(data, row)
	return uint32(p*pageSize) + rank, found, nil
}
