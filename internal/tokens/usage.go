// Package tokens describes metered Agent activity, independent of plan quotas.
package tokens

import (
	"crypto/sha256"
	"fmt"
	"time"
)

const Method = "tokens.read"
const Days = 364
const PageSize = 256

// Input excludes cache reads and writes. Reasoning is already in Output.
type Counts struct {
	Input  int64 `json:"i"`
	Output int64 `json:"o"`
	Read   int64 `json:"r"`
	Write  int64 `json:"w"`
}

func (c Counts) Total() int64 { return c.Input + c.Output + c.Read + c.Write }
func (c *Counts) Add(n Counts) {
	c.Input += n.Input
	c.Output += n.Output
	c.Read += n.Read
	c.Write += n.Write
}
func (c Counts) Valid() bool {
	for _, n := range []int64{c.Input, c.Output, c.Read, c.Write} {
		if n < 0 || n > 1<<50 {
			return false
		}
	}
	return c.Total() > 0
}

type Key struct {
	Day     int64  `json:"d"` // UTC midnight of the controller's calendar date
	Agent   string `json:"a"`
	Model   string `json:"m"`
	Session string `json:"s"`
}
type Row struct {
	Key
	Counts
	Local string `json:"l,omitempty"` // optional directory match, independent of the stable bucket key
}
type Query struct {
	Epoch string `json:"epoch"`
	After int64  `json:"after"`
	// Unix timestamps of local midnights preserve DST across devices and WebAssembly.
	Starts []int64 `json:"starts"`
	First  int64   `json:"first"`
}
type Page struct {
	Epoch    string `json:"epoch"`
	After    int64  `json:"after"`
	Rows     []Row  `json:"rows"`
	More     bool   `json:"more"`
	Scanning bool   `json:"scanning"`
	Partial  bool   `json:"partial"`
	Denied   bool   `json:"denied"`
}

func Calendar(now time.Time) Query {
	first := time.Date(now.Year(), now.Month(), now.Day()-Days+1, 0, 0, 0, 0, now.Location())
	q := Query{First: time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, time.UTC).Unix()}
	for i := 0; i <= Days; i++ {
		q.Starts = append(q.Starts, first.AddDate(0, 0, i).Unix())
	}
	return q
}
func ID(parts ...any) string {
	h := sha256.New()
	for _, part := range parts {
		fmt.Fprint(h, part, "\x00")
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:16])
}
