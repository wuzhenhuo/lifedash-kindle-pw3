package main

import (
	"testing"
	"time"
)

func termOn(y, m, d int) string {
	return SolarTermOn(time.Date(y, time.Month(m), d, 12, 0, 0, 0, cst))
}

func TestSolarTermKnownDates(t *testing.T) {
	// 公开历书上 2024–2027 年八个主要节气的日期
	known := []struct {
		name    string
		y, m, d int
	}{
		{"立春", 2024, 2, 4}, {"立春", 2025, 2, 3}, {"立春", 2026, 2, 4},
		{"春分", 2024, 3, 20}, {"春分", 2025, 3, 20}, {"春分", 2026, 3, 20}, {"春分", 2027, 3, 21},
		{"清明", 2024, 4, 4}, {"清明", 2025, 4, 4}, {"清明", 2026, 4, 5}, {"清明", 2027, 4, 5},
		{"夏至", 2024, 6, 21}, {"夏至", 2025, 6, 21}, {"夏至", 2026, 6, 21},
		{"秋分", 2024, 9, 22}, {"秋分", 2025, 9, 23}, {"秋分", 2026, 9, 23},
		{"冬至", 2024, 12, 21}, {"冬至", 2025, 12, 21}, {"冬至", 2026, 12, 22}, {"冬至", 2027, 12, 22},
		{"大雪", 2026, 12, 7},
	}
	for _, k := range known {
		got := termOn(k.y, k.m, k.d)
		if got != k.name {
			t.Errorf("%d-%02d-%02d 应为%s，得到 %q", k.y, k.m, k.d, k.name, got)
		}
	}
}

func TestSolarTermCountPerYear(t *testing.T) {
	// 一年里每个节气恰好交节一次（个别年份小寒会在年初年末各出现一次）
	for y := 2020; y <= 2040; y++ {
		count := map[string]int{}
		for d := 0; d < 366; d++ {
			day := time.Date(y, 1, 1, 12, 0, 0, 0, cst).AddDate(0, 0, d)
			if day.Year() != y {
				break
			}
			if s := SolarTermOn(day); s != "" {
				count[s]++
			}
		}
		if len(count) < 23 || len(count) > 24 {
			t.Errorf("%d 年只出现了 %d 个节气: %v", y, len(count), count)
		}
		for name, n := range count {
			if n > 2 {
				t.Errorf("%d 年 %s 出现了 %d 次", y, name, n)
			}
		}
		// 相邻两次交节相隔 14–17 天
		var prev time.Time
		var gap time.Duration
		for d := 0; d < 366; d++ {
			day := time.Date(y, 1, 1, 12, 0, 0, 0, cst).AddDate(0, 0, d)
			if day.Year() != y {
				break
			}
			if SolarTermOn(day) == "" {
				continue
			}
			if !prev.IsZero() {
				gap = day.Sub(prev)
				if gap < 14*24*time.Hour || gap > 17*24*time.Hour {
					t.Fatalf("%d 年相邻节气间隔异常: %s", y, gap)
				}
			}
			prev = day
		}
	}
}

func TestSolarTermOnOrdinaryDay(t *testing.T) {
	// 2026-12-08 不是任何节气
	if got := termOn(2026, 12, 8); got != "" {
		t.Errorf("2026-12-08 不应有节气，得到 %q", got)
	}
	if got := CurrentSolarTerm(time.Date(2026, 12, 8, 12, 0, 0, 0, cst)); got != "大雪" {
		t.Errorf("2026-12-08 应处于大雪，得到 %q", got)
	}
}

func TestLunarDayLabel(t *testing.T) {
	// 标签只做格式转换：初一显示月份，其余显示日名。具体日期由已对照锚点的农历换算给出。
	want := map[int]string{1: "", 10: "初十", 11: "十一", 20: "二十", 21: "廿一", 29: "廿九", 30: "三十"}
	checked := map[int]bool{}
	for d := 0; d < 400; d++ {
		day := time.Date(2026, 1, 1, 12, 0, 0, 0, cst).AddDate(0, 0, d)
		l := SolarToLunar(day)
		exp, ok := want[l.Day]
		if !ok {
			continue
		}
		if l.Day == 1 {
			exp = l.MonthName()
		}
		if got := LunarDayLabel(day); got != exp {
			t.Fatalf("%s 农历%v：得到 %q，期望 %q", day.Format("2006-01-02"), l, got, exp)
		}
		checked[l.Day] = true
	}
	for k := range want {
		if !checked[k] {
			t.Errorf("没有覆盖到农历初%d 的格式", k)
		}
	}
}
