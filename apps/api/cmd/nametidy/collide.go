package main

import (
	"context"
	"fmt"
	"hash/fnv"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy/store"
)

// bucketCount is K of BR80: the keys split into K fixed buckets by a 64-bit hash, one pass per bucket.
const bucketCount = 64

// bucketKeyCap is the most keys that one bucket map may hold (BR80). It is a variable so that a test lowers it.
var bucketKeyCap = 100_000

// observeBucket is a test hook. It is nil in production. It gets the bucket map at the end of the count pass, so a test
// can check that a large group costs one entry that holds one number, never a list of ids (AC171).
var observeBucket func(bucket int, counts map[string]int)

func bucketOf(key string) int {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	return int(h.Sum64() % bucketCount)
}

// collisionGroups finds the position names whose tidy results have the same match key (BR72, BR80, AB46). The key is
// built with the Go function of the position-name checks, never with SQL lower.
//
// Memory is one batch plus one bucket map. The map holds one count per key, never a list of ids, so a group of any
// size costs one entry. With --counts-only a pass only adds its number of groups. For the full report a pass reads its
// bucket once more and streams each member of a group at once. A key has one bucket, so a group appears in one pass.
func collisionGroups(ctx context.Context, q *store.Queries, rules nametidy.Rules, opts options, report *reportOut) (int, error) {
	total := 0
	for bucket := range bucketCount {
		counts := make(map[string]int)
		err := forEachBatch(ctx, q, readPositions, opts.batchSize, func(_, name string) error {
			key := nametidy.Key(nametidy.Tidy(name, rules))
			if bucketOf(key) != bucket {
				return nil
			}
			counts[key]++
			if len(counts) > bucketKeyCap {
				return fmt.Errorf("bucket %d holds more than %d keys: the run stops and drops no key", bucket, bucketKeyCap)
			}
			return nil
		})
		if err != nil {
			return 0, err
		}

		if observeBucket != nil {
			observeBucket(bucket, counts)
		}

		// Keep only the keys with a partner. The value becomes the group number (a number, not a list).
		groups := 0
		for key, n := range counts {
			if n < 2 {
				delete(counts, key)
				continue
			}
			groups++
			counts[key] = total + groups
		}
		total += groups
		if opts.countsOnly || groups == 0 {
			continue
		}

		err = forEachBatch(ctx, q, readPositions, opts.batchSize, func(id, name string) error {
			group, ok := counts[nametidy.Key(nametidy.Tidy(name, rules))]
			if !ok {
				return nil
			}
			return report.collisionLine(id, name, group)
		})
		if err != nil {
			return 0, err
		}
	}
	return total, nil
}
