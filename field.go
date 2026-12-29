package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strings"
)

func fieldProvider() (endpoint, key string) {
	key = strings.TrimSpace(os.Getenv("CRUX_API_KEY"))
	if key == "" {
		return pageSpeedEndpoint, ""
	}
	return cruxEndpoint, key
}

func fieldURL(target string) (*url.URL, error) {
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("invalid field URL")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	ip, _ := netip.ParseAddr(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || ip.IsValid() && (!ip.IsGlobalUnicast() || ip.IsPrivate()) {
		return nil, errors.New("field data requires a public URL")
	}
	u.Fragment = ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u, nil
}

func fetchField(endpoint, key, scope, value, device string) (fieldResult, error) {
	if key == "" {
		return queryPageSpeed(endpoint, value, device)
	}
	data, err := queryCrUX(endpoint, key, scope, value, device)
	if err != nil {
		return fieldResult{}, err
	}
	result := fieldResult{Metrics: map[string]distribution{}, Period: data.Record.CollectionPeriod}
	for _, metric := range fieldMetrics {
		m := data.Record.Metrics[metric.id]
		if m.Percentiles.P75 == "" {
			continue
		}
		n, e := m.Percentiles.P75.Float64()
		if e != nil {
			return fieldResult{}, e
		}
		v := distribution{P75: &n}
		if len(m.Histogram) == 3 {
			for _, bin := range m.Histogram {
				v.Shares = append(v.Shares, bin.Density)
			}
		}
		result.Metrics[metric.name] = v
	}
	if len(result.Metrics) == 0 {
		return fieldResult{}, errNoField
	}
	return result, nil
}

func (f fieldResult) periodLabel() string {
	var period struct{ FirstDate, LastDate collectionDate }
	if json.Unmarshal(f.Period, &period) == nil && period.FirstDate.Year > 0 {
		return fmt.Sprintf("%s – %s", period.FirstDate, period.LastDate)
	}
	return ""
}
