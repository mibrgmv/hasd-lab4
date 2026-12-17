package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"time"

	"hasd/lab4/internal/bench"
	"hasd/lab4/internal/dataset"
	"hasd/lab4/internal/index"
)

const usage = `hits build <hits_v1.tsv | ->
hits verify [hits_v1.tsv | -]
hits bench [queries per operation]
hits lookup <file> <UserID>
hits rank|access|next <file> <UserID> <row>
hits select <file> <UserID> <k>
hits count <file> <UserID> <lo> <hi>`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(a []string) error {
	if len(a) == 0 {
		return errors.New(usage)
	}
	switch a[0] {
	case "build", "verify":
		if len(a) == 1 && a[0] == "verify" {
			return verifyRaw()
		}
		if len(a) != 2 {
			return errors.New(usage)
		}
		var r io.Reader = os.Stdin
		if a[1] != "-" {
			f, err := os.Open(a[1])
			if err != nil {
				return err
			}
			defer f.Close()
			r = f
		}
		lists, err := dataset.Read(r)
		if err != nil {
			return err
		}
		return process(lists, a[0] == "build")
	case "bench":
		n := 10000
		if len(a) == 2 {
			var err error
			n, err = strconv.Atoi(a[1])
			if err != nil || n < 1 {
				return errors.New("expected positive query count")
			}
		} else if len(a) != 1 {
			return errors.New(usage)
		}
		return bench.Run(n)
	}
	if len(a) < 3 {
		return errors.New(usage)
	}
	id, err := strconv.ParseUint(a[2], 10, 64)
	if err != nil {
		return err
	}
	var nums []uint32
	for _, s := range a[3:] {
		x, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			return err
		}
		nums = append(nums, uint32(x))
	}
	x, err := index.Open(a[1])
	if err != nil {
		return err
	}
	defer x.Close()
	printResult := func(v any, err error) error {
		if err == nil {
			fmt.Println(v)
		}
		return err
	}
	switch len(nums) {
	case 0:
		if a[0] == "lookup" {
			return printResult(x.Lookup(id))
		}
	case 1:
		switch a[0] {
		case "rank":
			return printResult(x.Rank(id, nums[0]))
		case "access":
			return printResult(x.Access(id, nums[0]))
		case "next":
			return printResult(x.Next(id, nums[0]))
		case "select":
			return printResult(x.Select(id, nums[0]))
		}
	case 2:
		if a[0] == "count" {
			return printResult(x.Count(id, nums[0], nums[1]))
		}
	}
	return errors.New(usage)
}

func verifyRaw() error {
	x, err := index.Open("data/hits.raw")
	if err != nil {
		return err
	}
	defer x.Close()
	if err = x.Check(index.RAW, x.Users(), int(x.Rows())); err != nil {
		return err
	}
	lists := make(dataset.Lists, x.Users())
	for i := 0; i < x.Users(); i++ {
		id, _ := x.User(i)
		rows, err := x.Lookup(id)
		if err != nil {
			return err
		}
		lists[id] = rows
	}
	return process(lists, false)
}

func process(lists dataset.Lists, build bool) error {
	if build {
		if err := os.MkdirAll("data", 0755); err != nil {
			return err
		}
	}
	total, runs := 0, 0
	for _, rows := range lists {
		total += len(rows)
		for i, row := range rows {
			if i == 0 || row != rows[i-1]+1 {
				runs++
			}
		}
	}
	fmt.Printf("rows=%d users=%d runs=%d\n", total, len(lists), runs)
	for _, kind := range []index.Kind{index.RAW, index.GZIP, index.BVR} {
		path := "data/hits." + kind.String()
		if build {
			start := time.Now()
			if err := index.Build(path, kind, lists); err != nil {
				return err
			}
			elapsed := time.Since(start)
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			fmt.Printf("%s bytes=%d build=%s\n", path, info.Size(), elapsed.Round(time.Millisecond))
		}
		if err := verify(path, kind, lists, total); err != nil {
			return err
		}
		fmt.Println(path, "verified")
	}
	return nil
}

func verify(path string, kind index.Kind, lists dataset.Lists, total int) error {
	x, err := index.Open(path)
	if err != nil {
		return err
	}
	defer x.Close()
	if err = x.Check(kind, len(lists), total); err != nil {
		return err
	}
	for id, expected := range lists {
		got, err := x.Lookup(id)
		if err != nil {
			return err
		}
		if !slices.Equal(got, expected) {
			return fmt.Errorf("%s: lookup mismatch for %d", kind, id)
		}
		mid := len(expected) / 2
		row := expected[mid]
		k := uint32(mid + 1)
		pos, e1 := x.Select(id, k)
		rank, e2 := x.Rank(id, row)
		ok, e3 := x.Access(id, row)
		next, e4 := x.Next(id, row-1)
		count, e5 := x.Count(id, row, expected[len(expected)-1])
		if err := errors.Join(e1, e2, e3, e4, e5); err != nil {
			return err
		}
		if pos != row || rank != k || !ok || next != row || count != uint32(len(expected)-mid) {
			return fmt.Errorf("%s: point query mismatch for %d", kind, id)
		}
	}
	return nil
}
