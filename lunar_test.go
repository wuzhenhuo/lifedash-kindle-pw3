package main

import (
	"testing"
	"time"
)

func lunarAt(y, m, d int) Lunar {
	return SolarToLunar(time.Date(y, time.Month(m), d, 12, 0, 0, 0, cst))
}

func TestNewYearAnchors(t *testing.T) {
	// 春节（正月初一）的公历日期
	newYears := map[[3]int]bool{
		{2020, 1, 25}: true, {2021, 2, 12}: true, {2022, 2, 1}: true, {2023, 1, 22}: true,
		{2024, 2, 10}: true, {2025, 1, 29}: true, {2026, 2, 17}: true, {2027, 2, 6}: true,
		{2028, 1, 26}: true, {2029, 2, 13}: true, {2030, 2, 3}: true,
	}
	for k := range newYears {
		l := lunarAt(k[0], k[1], k[2])
		if l.Month != 1 || l.Day != 1 || l.IsLeap {
			t.Errorf("%v 应为正月初一，得到 %v", k, l)
		}
		if f := l.Festival(); f != "春节" {
			t.Errorf("%v 节日应为春节，得到 %q", k, f)
		}
	}
	// 前一天是除夕
	if l := lunarAt(2026, 2, 16); l.Festival() != "除夕" {
		t.Errorf("2026-02-16 应为除夕，得到 %v (%q)", l, l.Festival())
	}
}

func TestKnownDates(t *testing.T) {
	cases := []struct {
		y, m, d int
		want    string
	}{
		{2026, 9, 25, "八月十五"},  // 中秋
		{2025, 10, 6, "八月十五"},  // 中秋
		{2025, 7, 25, "闰六月初一"}, // 2025 闰六月
		{2025, 8, 22, "闰六月廿九"},
		{2025, 8, 29, "七月初七"}, // 2025 年七夕是 8 月 29 日
		{2025, 10, 6, "八月十五"}, // 2025 中秋
		{2026, 5, 19, "四月初三"}, // 端午 2026-06-19
		{2026, 6, 19, "五月初五"},
		{2024, 2, 10, "正月初一"},
		{2033, 12, 22, "闰十一月初一"}, // 2033 闰冬月
	}
	for _, c := range cases {
		got := lunarAt(c.y, c.m, c.d).String()
		if got != c.want {
			t.Errorf("%d-%d-%d: 得到 %q，期望 %q", c.y, c.m, c.d, got, c.want)
		}
	}
}

func TestRoundTripYear(t *testing.T) {
	// 连续 3 年逐日换算，月份/日期必须始终落在合法范围
	for day := time.Date(2026, 1, 1, 12, 0, 0, 0, cst); day.Before(time.Date(2029, 1, 1, 12, 0, 0, 0, cst)); day = day.AddDate(0, 0, 1) {
		l := SolarToLunar(day)
		if l.Month < 1 || l.Month > 12 || l.Day < 1 || l.Day > 30 {
			t.Fatalf("%v -> 非法农历 %v", day.Format("2006-01-02"), l)
		}
	}
}
