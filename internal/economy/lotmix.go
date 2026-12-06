package economy

import "math"

// LotMixResult describes the cheapest combination of x1, x10, and x100 HDV lots
// to acquire at least RequiredQty units.
type LotMixResult struct {
	RequiredQty int     `json:"required_qty"`
	BoughtQty   int     `json:"bought_qty"`
	LeftoverQty int     `json:"leftover_qty"`
	Count1      int     `json:"count_1"`
	Count10     int     `json:"count_10"`
	Count100    int     `json:"count_100"`
	TotalCost   int64   `json:"total_cost"`
	UnitCost    float64 `json:"unit_cost"`
	Missing     bool    `json:"missing"`
}

// ComputeOptimalLotMix uses exact dynamic programming over 0..requiredQty+99 to find
// the minimum cost across available positive x1, x10, and x100 lot prices.
func ComputeOptimalLotMix(requiredQty int, p1, p10, p100 int64) LotMixResult {
	if requiredQty <= 0 {
		return LotMixResult{}
	}
	if p1 <= 0 && p10 <= 0 && p100 <= 0 {
		return LotMixResult{RequiredQty: requiredQty, Missing: true}
	}

	type lotOpt struct {
		size  int
		price int64
	}
	var opts []lotOpt
	if p1 > 0 {
		opts = append(opts, lotOpt{1, p1})
	}
	if p10 > 0 {
		opts = append(opts, lotOpt{10, p10})
	}
	if p100 > 0 {
		opts = append(opts, lotOpt{100, p100})
	}

	maxCap := requiredQty + 99
	const inf = int64(math.MaxInt64 / 4)
	dp := make([]int64, maxCap+1)
	c1 := make([]int, maxCap+1)
	c10 := make([]int, maxCap+1)
	c100 := make([]int, maxCap+1)
	for i := 1; i <= maxCap; i++ {
		dp[i] = inf
	}

	for q := 0; q < requiredQty; q++ {
		if dp[q] >= inf {
			continue
		}
		for _, o := range opts {
			nq := q + o.size
			if nq > maxCap {
				nq = maxCap
			}
			nc := dp[q] + o.price
			if nc < dp[nq] {
				dp[nq] = nc
				c1[nq] = c1[q]
				c10[nq] = c10[q]
				c100[nq] = c100[q]
				switch o.size {
				case 1:
					c1[nq]++
				case 10:
					c10[nq]++
				case 100:
					c100[nq]++
				}
			}
		}
	}

	bestQty := -1
	bestCost := inf
	for q := requiredQty; q <= maxCap; q++ {
		if dp[q] < bestCost {
			bestCost = dp[q]
			bestQty = q
		}
	}
	if bestQty < 0 || bestCost >= inf {
		return LotMixResult{RequiredQty: requiredQty, Missing: true}
	}

	bought := c1[bestQty] + 10*c10[bestQty] + 100*c100[bestQty]
	return LotMixResult{
		RequiredQty: requiredQty,
		BoughtQty:   bought,
		LeftoverQty: bought - requiredQty,
		Count1:      c1[bestQty],
		Count10:     c10[bestQty],
		Count100:    c100[bestQty],
		TotalCost:   bestCost,
		UnitCost:    math.Round((float64(bestCost)/float64(requiredQty))*10) / 10,
	}
}
