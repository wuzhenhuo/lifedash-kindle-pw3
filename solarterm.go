package main

import (
	"math"
	"time"
)

// 二十四节气，按太阳黄经每 15° 一个排列，下标 0 对应黄经 0°（春分）。
var solarTerms = [24]string{
	"春分", "清明", "谷雨", "立夏", "小满", "芒种", "夏至", "小暑",
	"大暑", "立秋", "处暑", "白露", "秋分", "寒露", "霜降", "立冬",
	"小雪", "大雪", "冬至", "小寒", "大寒", "立春", "雨水", "惊蛰",
}

func norm360(x float64) float64 {
	x = math.Mod(x, 360)
	if x < 0 {
		x += 360
	}
	return x
}

// solarLongitude 太阳的视黄经（度）。用的是低精度级数公式，
// 误差约 0.01°，太阳一天走不到 1°，所以换算成时间的误差在半小时以内。
func solarLongitude(t time.Time) float64 {
	jd := float64(t.Unix())/86400.0 + 2440587.5
	T := (jd - 2451545.0) / 36525.0
	L0 := 280.46646 + 36000.76983*T + 0.0003032*T*T
	M := (357.52911 + 35999.05029*T - 0.0001537*T*T) * math.Pi / 180
	C := (1.914602-0.004817*T-0.000014*T*T)*math.Sin(M) +
		(0.019993-0.000101*T)*math.Sin(2*M) +
		0.000289*math.Sin(3*M)
	omega := (125.04 - 1934.136*T) * math.Pi / 180
	return norm360(L0 + C - 0.00569 - 0.00478*math.Sin(omega))
}

// CurrentSolarTerm 当前所处的节气（最近一次交节的那个）。
func CurrentSolarTerm(t time.Time) string {
	return solarTerms[int(solarLongitude(t)/15)%24]
}

// SolarTermOn 这一天如果交节，返回节气名，否则返回空串。
func SolarTermOn(t time.Time) string {
	start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, cst)
	end := start.AddDate(0, 0, 1)
	i0 := int(solarLongitude(start)/15) % 24
	i1 := int(solarLongitude(end)/15) % 24
	if i0 == i1 {
		return ""
	}
	return solarTerms[(i0+1)%24]
}
