package main

import (
	"fmt"
	"time"
)

// lunarInfo: 1900–2100 年农历信息。
// 低 4 位：闰月月份（0 为无闰月）；第 16 位：闰月是否大月（30 天）；
// 第 15–4 位（从高位到低位）：正月至十二月是否大月。
var lunarInfo = []int{
	0x04bd8, 0x04ae0, 0x0a570, 0x054d5, 0x0d260, 0x0d950, 0x16554, 0x056a0, 0x09ad0, 0x055d2, // 1900
	0x04ae0, 0x0a5b6, 0x0a4d0, 0x0d250, 0x1d255, 0x0b540, 0x0d6a0, 0x0ada2, 0x095b0, 0x14977, // 1910
	0x04970, 0x0a4b0, 0x0b4b5, 0x06a50, 0x06d40, 0x1ab54, 0x02b60, 0x09570, 0x052f2, 0x04970, // 1920
	0x06566, 0x0d4a0, 0x0ea50, 0x06e95, 0x05ad0, 0x02b60, 0x186e3, 0x092e0, 0x1c8d7, 0x0c950, // 1930
	0x0d4a0, 0x1d8a6, 0x0b550, 0x056a0, 0x1a5b4, 0x025d0, 0x092d0, 0x0d2b2, 0x0a950, 0x0b557, // 1940
	0x06ca0, 0x0b550, 0x15355, 0x04da0, 0x0a5b0, 0x14573, 0x052b0, 0x0a9a8, 0x0e950, 0x06aa0, // 1950
	0x0aea6, 0x0ab50, 0x04b60, 0x0aae4, 0x0a570, 0x05260, 0x0f263, 0x0d950, 0x05b57, 0x056a0, // 1960
	0x096d0, 0x04dd5, 0x04ad0, 0x0a4d0, 0x0d4d4, 0x0d250, 0x0d558, 0x0b540, 0x0b6a0, 0x195a6, // 1970
	0x095b0, 0x049b0, 0x0a974, 0x0a4b0, 0x0b27a, 0x06a50, 0x06d40, 0x0af46, 0x0ab60, 0x09570, // 1980
	0x04af5, 0x04970, 0x064b0, 0x074a3, 0x0ea50, 0x06b58, 0x055c0, 0x0ab60, 0x096d5, 0x092e0, // 1990
	0x0c960, 0x0d954, 0x0d4a0, 0x0da50, 0x07552, 0x056a0, 0x0abb7, 0x025d0, 0x092d0, 0x0cab5, // 2000
	0x0a950, 0x0b4a0, 0x0baa4, 0x0ad50, 0x055d9, 0x04ba0, 0x0a5b0, 0x15176, 0x052b0, 0x0a930, // 2010
	0x07954, 0x06aa0, 0x0ad50, 0x05b52, 0x04b60, 0x0a6e6, 0x0a4e0, 0x0d260, 0x0ea65, 0x0d530, // 2020
	0x05aa0, 0x076a3, 0x096d0, 0x04afb, 0x04ad0, 0x0a4d0, 0x1d0b6, 0x0d250, 0x0d520, 0x0dd45, // 2030
	0x0b5a0, 0x056d0, 0x055b2, 0x049b0, 0x0a577, 0x0a4b0, 0x0aa50, 0x1b255, 0x06d20, 0x0ada0, // 2040
	0x14b63, 0x09370, 0x049f8, 0x04970, 0x064b0, 0x168a6, 0x0ea50, 0x06b20, 0x1a6c4, 0x0aae0, // 2050
	0x092e0, 0x0d2e3, 0x0c960, 0x0d557, 0x0d4a0, 0x0da50, 0x05d55, 0x056a0, 0x0a6d0, 0x055d4, // 2060
	0x052d0, 0x0a9b8, 0x0a950, 0x0b4a0, 0x0b274, 0x06a50, 0x06d40, 0x0af46, 0x0ab60, 0x09570, // 2070
	0x04af5, 0x04970, 0x064b0, 0x074a3, 0x0ea50, 0x06b58, 0x05ac0, 0x0ab60, 0x096d5, 0x092e0, // 2080
	0x0c960, 0x0d954, 0x0d4a0, 0x0da50, 0x07552, 0x056a0, 0x0abb7, 0x025d0, 0x092d0, 0x0cab5, // 2090
	0x0a950, // 2100
}

// cst 固定使用北京时间，不依赖设备上的时区数据。
var cst = time.FixedZone("CST", 8*3600)

var lunarMonths = []string{"正", "二", "三", "四", "五", "六", "七", "八", "九", "十", "十一", "十二"}
var lunarDays = []string{
	"初一", "初二", "初三", "初四", "初五", "初六", "初七", "初八", "初九", "初十",
	"十一", "十二", "十三", "十四", "十五", "十六", "十七", "十八", "十九", "二十",
	"廿一", "廿二", "廿三", "廿四", "廿五", "廿六", "廿七", "廿八", "廿九", "三十",
}

type Lunar struct {
	Year   int
	Month  int
	Day    int
	IsLeap bool
}

func leapMonth(year int) int {
	if year < 1900 || year > 2100 {
		return 0
	}
	return lunarInfo[year-1900] & 0xf
}

func leapDays(year int) int {
	if leapMonth(year) == 0 {
		return 0
	}
	if lunarInfo[year-1900]&0x10000 != 0 {
		return 30
	}
	return 29
}

func lunarMonthDays(year, month int) int {
	if year < 1900 || year > 2100 || month < 1 || month > 12 {
		return 30
	}
	if lunarInfo[year-1900]&(0x10000>>uint(month)) != 0 {
		return 30
	}
	return 29
}

func lunarYearDays(year int) int {
	sum := 348
	for i := 0x8000; i > 0x8; i >>= 1 {
		if lunarInfo[year-1900]&i != 0 {
			sum++
		}
	}
	return sum + leapDays(year)
}

var lunarEpoch = int(time.Date(1900, 1, 31, 0, 0, 0, 0, time.UTC).Unix() / 86400)

// SolarToLunar 把公历日期换算成农历（适用 1900-02-01 至 2100-12-31）。
func SolarToLunar(t time.Time) Lunar {
	midnight := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	offset := int(midnight.Unix()/86400) - lunarEpoch
	year, temp := 1900, 0
	for year < 2101 && offset > 0 {
		temp = lunarYearDays(year)
		offset -= temp
		year++
	}
	if offset < 0 {
		offset += temp
		year--
	}
	leap := leapMonth(year)
	isLeap := false
	month := 1
	for month = 1; month < 13 && offset > 0; month++ {
		if leap > 0 && month == leap+1 && !isLeap {
			month--
			isLeap = true
			temp = leapDays(year)
		} else {
			temp = lunarMonthDays(year, month)
		}
		if isLeap && month == leap+1 {
			isLeap = false
		}
		offset -= temp
	}
	if offset == 0 && leap > 0 && month == leap+1 {
		if isLeap {
			isLeap = false
		} else {
			isLeap = true
			month--
		}
	}
	if offset < 0 {
		offset += temp
		month--
	}
	return Lunar{Year: year, Month: month, Day: offset + 1, IsLeap: isLeap}
}

// LunarDayLabel 预报条里每一天显示的农历名：初一显示月份，其余显示日名。
func LunarDayLabel(t time.Time) string {
	l := SolarToLunar(t)
	if l.Day == 1 {
		return l.MonthName()
	}
	return lunarDays[l.Day-1]
}

func (l Lunar) MonthName() string {
	name := lunarMonths[l.Month-1] + "月"
	if l.IsLeap {
		name = "闰" + name
	}
	return name
}

func (l Lunar) String() string {
	return l.MonthName() + lunarDays[l.Day-1]
}

// Festival 返回当天的节日名，没有则为空串。
func (l Lunar) Festival() string {
	if !l.IsLeap {
		switch {
		case l.Month == 1 && l.Day == 1:
			return "春节"
		case l.Month == 1 && l.Day == 15:
			return "元宵节"
		case l.Month == 5 && l.Day == 5:
			return "端午节"
		case l.Month == 7 && l.Day == 7:
			return "七夕"
		case l.Month == 8 && l.Day == 15:
			return "中秋节"
		case l.Month == 9 && l.Day == 9:
			return "重阳节"
		case l.Month == 12 && l.Day == 8:
			return "腊八节"
		case l.Month == 12 && l.Day == lunarMonthDays(l.Year, 12):
			return "除夕"
		}
	}
	return ""
}

func solarFestival(month time.Month, day int) string {
	key := fmt.Sprintf("%d-%d", int(month), day)
	switch key {
	case "1-1":
		return "元旦"
	case "2-14":
		return "情人节"
	case "3-8":
		return "妇女节"
	case "5-1":
		return "劳动节"
	case "6-1":
		return "儿童节"
	case "10-1":
		return "国庆节"
	case "12-25":
		return "圣诞节"
	}
	return ""
}
