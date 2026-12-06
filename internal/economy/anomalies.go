package economy

import (
	"fmt"

	"dofus-touch-companion/internal/store"
)

// Anomaly flags suspicious lot-math or historical price outliers in staged HDV rows.
type Anomaly struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "high" | "warn"
	Message  string `json:"message"`
}

// CheckPriceAnomalies runs deterministic lot-math and historical (>3x / <0.3x) outlier checks.
func CheckPriceAnomalies(p1, p10, p100 int64, prev *store.PriceObservation) []Anomaly {
	var out []Anomaly

	if p1 > 0 && p10 > 0 && p10 < p1 {
		out = append(out, Anomaly{
			Code:     "lot_order_10_lt_1",
			Severity: "high",
			Message:  fmt.Sprintf("x10 price (%d) is lower than x1 price (%d)", p10, p1),
		})
	}
	if p10 > 0 && p100 > 0 && p100 < p10 {
		out = append(out, Anomaly{
			Code:     "lot_order_100_lt_10",
			Severity: "high",
			Message:  fmt.Sprintf("x100 price (%d) is lower than x10 price (%d)", p100, p10),
		})
	}
	if p1 > 0 && p100 > 0 && p100 < p1 {
		out = append(out, Anomaly{
			Code:     "lot_order_100_lt_1",
			Severity: "high",
			Message:  fmt.Sprintf("x100 price (%d) is lower than x1 price (%d)", p100, p1),
		})
	}

	// Check >3x unit-price jump between any pair of present lot sizes
	u1 := float64(p1)
	u10 := float64(p10) / 10.0
	u100 := float64(p100) / 100.0
	checkJump := func(aName string, ua float64, bName string, ub float64) {
		if ua <= 0 || ub <= 0 {
			return
		}
		ratio := ua / ub
		if ratio > 3.0 || ratio < (1.0/3.0) {
			out = append(out, Anomaly{
				Code:     "unit_price_jump",
				Severity: "warn",
				Message:  fmt.Sprintf(">3x unit-price jump between %s (%.1f/u) and %s (%.1f/u)", aName, ua, bName, ub),
			})
		}
	}
	checkJump("x1", u1, "x10", u10)
	checkJump("x10", u10, "x100", u100)
	checkJump("x1", u1, "x100", u100)

	// Historical outlier check against last server observation (>3x or <0.3x)
	if prev != nil {
		checkHist := func(tier string, cur, old int64) {
			if cur <= 0 || old <= 0 {
				return
			}
			if cur > 3*old {
				out = append(out, Anomaly{
					Code:     "outlier_high",
					Severity: "warn",
					Message:  fmt.Sprintf("%s (%d) is >3x previous server price (%d)", tier, cur, old),
				})
			} else if cur*10 < old*3 {
				out = append(out, Anomaly{
					Code:     "outlier_low",
					Severity: "warn",
					Message:  fmt.Sprintf("%s (%d) is <0.3x previous server price (%d)", tier, cur, old),
				})
			}
		}
		checkHist("x1", p1, prev.PriceUnit)
		checkHist("x10", p10, prev.Price10)
		checkHist("x100", p100, prev.Price100)
	}

	return out
}

func hasHighSeverity(anomalies []Anomaly) bool {
	for _, a := range anomalies {
		if a.Severity == "high" {
			return true
		}
	}
	return false
}
