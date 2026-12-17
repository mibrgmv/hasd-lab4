// Package bench measures single-threaded queries on warm memory-mapped files.
package bench

import (
	"fmt"
	"math/rand"
	"slices"
	"time"

	"hasd/lab4/internal/index"
)

type query struct {
	id             uint64
	k, row, lo, hi uint32
}

func queries(raw *index.Index, ids []int, n int) ([]query, error) {
	rng := rand.New(rand.NewSource(42))
	out := make([]query, n)
	for i := range out {
		id, size := raw.User(ids[rng.Intn(len(ids))])
		k := uint32(rng.Intn(int(size)) + 1)
		pos, err := raw.Select(id, k)
		if err != nil {
			return nil, err
		}
		row := pos
		if i%2 != 0 {
			row = uint32(rng.Intn(int(raw.Rows())) + 1)
		}
		out[i] = query{id, k, row, min(pos, row), max(pos, row)}
	}
	return out, nil
}

type operation func(*index.Index, query) (uint32, error)

var ops = []struct {
	name string
	run  operation
}{
	{"rank", func(x *index.Index, q query) (uint32, error) { return x.Rank(q.id, q.row) }},
	{"select", func(x *index.Index, q query) (uint32, error) { return x.Select(q.id, q.k) }},
	{"access", func(x *index.Index, q query) (uint32, error) {
		ok, err := x.Access(q.id, q.row)
		if ok {
			return 1, err
		}
		return 0, err
	}},
	{"count", func(x *index.Index, q query) (uint32, error) { return x.Count(q.id, q.lo, q.hi) }},
	{"next", func(x *index.Index, q query) (uint32, error) { return x.Next(q.id, q.lo-1) }},
	{"lookup", func(x *index.Index, q query) (uint32, error) {
		rows, err := x.Lookup(q.id)
		return uint32(len(rows)), err
	}},
}

func Run(n int) error {
	kinds := []index.Kind{index.RAW, index.GZIP, index.BVR}
	var files []*index.Index
	for _, kind := range kinds {
		x, err := index.Open("data/hits." + kind.String())
		if err != nil {
			return err
		}
		defer x.Close()
		files = append(files, x)
		if err = x.Check(kind, files[0].Users(), int(files[0].Rows())); err != nil {
			return err
		}
	}
	raw := files[0]
	if raw.Users() == 0 {
		return fmt.Errorf("empty directory")
	}
	var all, rare, frequent []int
	for i := 0; i < raw.Users(); i++ {
		_, size := raw.User(i)
		all = append(all, i)
		if size <= 10 {
			rare = append(rare, i)
		}
		if size >= 1024 {
			frequent = append(frequent, i)
		}
	}
	fmt.Printf("seed=42 queries=%d users=%d rare(<=10)=%d frequent(>=1024)=%d\n", n, len(all), len(rare), len(frequent))
	fmt.Println("group operation format mean_ns p50_ns p95_ns")
	for _, group := range []struct {
		name string
		ids  []int
	}{{"all", all}, {"rare", rare}, {"frequent", frequent}} {
		if len(group.ids) == 0 {
			continue
		}
		qs, err := queries(raw, group.ids, n)
		if err != nil {
			return err
		}
		for _, op := range ops {
			reference := make([]uint32, n)
			for i, x := range files {
				// Check identical answers and warm the same requests before timing.
				for j, q := range qs {
					result, err := op.run(x, q)
					if err != nil {
						return err
					}
					if i == 0 {
						reference[j] = result
					} else if result != reference[j] {
						return fmt.Errorf("%s %s: mismatch on %+v", kinds[i], op.name, q)
					}
				}
				times := make([]int64, n)
				var sum int64
				for j, q := range qs {
					start := time.Now()
					_, err := op.run(x, q)
					elapsed := time.Since(start).Nanoseconds()
					if err != nil {
						return err
					}
					times[j] = elapsed
					sum += elapsed
				}
				slices.Sort(times)
				fmt.Printf("%s %s %s %.1f %d %d\n", group.name, op.name, kinds[i], float64(sum)/float64(n), times[(n-1)/2], times[(95*n-1)/100])
			}
		}
	}
	return nil
}
