package entity

import "time"

type Click struct {
	ID        string
	URLID     string
	ClickedAt time.Time
}

type TimeBucketStat struct {
	Period time.Time
	Count  int64
}

type URLStats struct {
	URLID       string
	TotalClicks int64
	Daily       []TimeBucketStat
	Weekly      []TimeBucketStat
	Monthly     []TimeBucketStat
}
