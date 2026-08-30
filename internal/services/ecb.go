package services

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
)

// ecbFeed is the European Central Bank's daily reference rate document.
type ecbFeed struct {
	Cube struct {
		Daily struct {
			Rates []struct {
				Currency string `xml:"currency,attr"`
				Rate     string `xml:"rate,attr"`
			} `xml:"Cube"`
		} `xml:"Cube"`
	} `xml:"Cube"`
}

// fetchECBRates downloads the daily EUR reference rates.
func fetchECBRates(ctx context.Context) (map[string]decimal.Decimal, error) {
	const feedURL = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("kur servisi erişilemedi: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("kur servisi HTTP %d döndürdü", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	var feed ecbFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("kur listesi çözümlenemedi: %w", err)
	}

	// The feed is quoted against the euro, which is therefore always 1.
	out := map[string]decimal.Decimal{"EUR": decimal.NewFromInt(1)}
	for _, r := range feed.Cube.Daily.Rates {
		v, err := decimal.NewFromString(r.Rate)
		if err != nil {
			continue
		}
		out[r.Currency] = v
	}
	if len(out) < 2 {
		return nil, fmt.Errorf("kur listesi boş döndü")
	}
	return out, nil
}
