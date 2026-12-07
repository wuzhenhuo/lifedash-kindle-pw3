package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Daily 一天的预报。
type Daily struct {
	Date time.Time
	Code int
	Hi   float64
	Lo   float64
	Pop  int // 降水概率 %
}

// Weather 当前天气与七天预报。
type Weather struct {
	Temp     float64
	Feels    float64
	Humidity int
	Wind     float64
	Code     int
	Daily    []Daily
	Updated  time.Time
}

type omResponse struct {
	Current struct {
		Temperature2m       float64 `json:"temperature_2m"`
		RelativeHumidity2m  int     `json:"relative_humidity_2m"`
		ApparentTemperature float64 `json:"apparent_temperature"`
		WeatherCode         int     `json:"weather_code"`
		WindSpeed10m        float64 `json:"wind_speed_10m"`
	} `json:"current"`
	Daily struct {
		Time                        []string  `json:"time"`
		WeatherCode                 []int     `json:"weather_code"`
		Temperature2mMax            []float64 `json:"temperature_2m_max"`
		Temperature2mMin            []float64 `json:"temperature_2m_min"`
		PrecipitationProbabilityMax []int     `json:"precipitation_probability_max"`
	} `json:"daily"`
}

// City 看板所在城市（北京）。
var City = struct {
	Name string
	Lat  string
	Lon  string
}{"北京", "39.9042", "116.4074"}

var weatherURL = "https://api.open-meteo.com/v1/forecast?latitude=" + City.Lat + "&longitude=" + City.Lon +
	"&current=temperature_2m,relative_humidity_2m,apparent_temperature,weather_code,wind_speed_10m" +
	"&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max" +
	"&timezone=Asia%2FShanghai&forecast_days=7"

func fetchWeather(client *http.Client) (*Weather, error) {
	resp, err := client.Get(weatherURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("weather http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var r omResponse
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	if len(r.Daily.Time) == 0 {
		return nil, errors.New("weather: empty daily")
	}
	w := &Weather{
		Temp:     r.Current.Temperature2m,
		Feels:    r.Current.ApparentTemperature,
		Humidity: r.Current.RelativeHumidity2m,
		Wind:     r.Current.WindSpeed10m,
		Code:     r.Current.WeatherCode,
		Updated:  time.Now(),
	}
	for i, d := range r.Daily.Time {
		day, err := time.ParseInLocation("2006-01-02", d, cst)
		if err != nil || i >= len(r.Daily.WeatherCode) {
			continue
		}
		dd := Daily{Date: day, Code: r.Daily.WeatherCode[i]}
		if i < len(r.Daily.Temperature2mMax) {
			dd.Hi = r.Daily.Temperature2mMax[i]
		}
		if i < len(r.Daily.Temperature2mMin) {
			dd.Lo = r.Daily.Temperature2mMin[i]
		}
		if i < len(r.Daily.PrecipitationProbabilityMax) {
			dd.Pop = r.Daily.PrecipitationProbabilityMax[i]
		}
		w.Daily = append(w.Daily, dd)
	}
	return w, nil
}

// wmoText 把 WMO 天气代码翻成中文。
func wmoText(code int) string {
	switch code {
	case 0:
		return "晴"
	case 1:
		return "大部晴朗"
	case 2:
		return "多云"
	case 3:
		return "阴"
	case 45, 48:
		return "雾"
	case 51:
		return "小毛毛雨"
	case 53:
		return "毛毛雨"
	case 55:
		return "大毛毛雨"
	case 56, 57:
		return "冻毛毛雨"
	case 61:
		return "小雨"
	case 63:
		return "中雨"
	case 65:
		return "大雨"
	case 66, 67:
		return "冻雨"
	case 71:
		return "小雪"
	case 73:
		return "中雪"
	case 75:
		return "大雪"
	case 77:
		return "雪粒"
	case 80:
		return "阵雨"
	case 81:
		return "中阵雨"
	case 82:
		return "强阵雨"
	case 85, 86:
		return "阵雪"
	case 95:
		return "雷暴"
	case 96, 99:
		return "雷暴冰雹"
	}
	return "未知"
}

// wmoIcon 把 WMO 天气代码归到图标种类。
func wmoIcon(code int) string {
	switch code {
	case 0:
		return "sun"
	case 1, 2:
		return "suncloud"
	case 3:
		return "cloud"
	case 45, 48:
		return "fog"
	case 51, 53, 55, 56, 57, 61, 63, 65, 66, 67, 80, 81, 82:
		return "rain"
	case 71, 73, 75, 77, 85, 86:
		return "snow"
	case 95, 96, 99:
		return "storm"
	}
	return "cloud"
}
