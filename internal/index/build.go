package index

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"hash/crc32"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"hasd/lab4/internal/bvr"
	"hasd/lab4/internal/dataset"
)

func rawBytes(rows []uint32) []byte {
	data := make([]byte, 0, len(rows)*4)
	for _, x := range rows {
		data = le.AppendUint32(data, x)
	}
	return data
}

// Build writes a complete index to a temporary file before replacing path.
func Build(path string, kind Kind, lists dataset.Lists) error {
	keys := slices.Sorted(maps.Keys(lists))
	header := make([]byte, headerSize+entrySize*len(keys))
	copy(header, "HIX1")
	header[4] = byte(kind)
	le.PutUint32(header[8:], uint32(len(keys)))
	f, err := os.CreateTemp(filepath.Dir(path), ".hits-*")
	if err != nil {
		return err
	}
	defer func() { f.Close(); os.Remove(f.Name()) }()
	if _, err = f.Write(header); err != nil {
		return err
	}
	out := bufio.NewWriterSize(f, 256<<10)
	offset := uint64(len(header))
	var total uint32
	checksum := crc32.NewIEEE()
	var w *gzip.Writer
	if kind == GZIP {
		w, err = gzip.NewWriterLevel(nil, gzip.BestCompression)
		if err != nil {
			return err
		}
	}
	for i, id := range keys {
		rows := lists[id]
		var data []byte
		switch kind {
		case RAW:
			data = rawBytes(rows)
		case GZIP:
			data = compressList(rows, w)
		case BVR:
			data = bvr.Encode(rows)
		case EF:
			data = bvr.EncodeEF(rows)
		default:
			return fmt.Errorf("unknown format %d", kind)
		}
		if uint64(len(data)) > 1<<32-1 {
			return fmt.Errorf("list too large for %d", id)
		}
		h := header[headerSize+i*entrySize:]
		le.PutUint64(h, id)
		le.PutUint64(h[8:], offset)
		le.PutUint32(h[16:], uint32(len(data)))
		le.PutUint32(h[20:], uint32(len(rows)))
		if _, err = out.Write(data); err != nil {
			return err
		}
		checksum.Write(data)
		offset += uint64(len(data))
		total += uint32(len(rows))
	}
	if err = out.Flush(); err != nil {
		return err
	}
	le.PutUint32(header[12:], total)
	checksum.Write(header)
	le.PutUint32(header[16:], checksum.Sum32())
	if _, err = f.WriteAt(header, 0); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
