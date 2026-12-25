// Package priceapi は、外部の価格サービスを HTTP で呼ぶ。
package priceapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/s-ikezawa/go-project-template/internal/usecase"
)

const maxBodyBytes = 1 << 20

var errInvalidResponse = errors.New("invalid response")

// Client は、usecase.Prices の実装。
type Client struct {
	endpoint *url.URL
	http     *http.Client
}

// New は、baseURL の価格サービスを呼ぶ Client を作る。timeout は、応答を読み終えるまでの上限。
func New(baseURL string, timeout time.Duration) (*Client, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse price url: %w", err)
	}
	if (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, fmt.Errorf("price url must be an absolute http(s) url, got %q", baseURL)
	}
	return &Client{endpoint: base.JoinPath("prices"), http: &http.Client{Timeout: timeout}}, nil
}

// UnitPrice は、GET /prices?product_id=... で単価を取得する。
// 相手の状態コードや応答の形は、ここで usecase のエラーと値に変え、外に出さない。
func (c *Client) UnitPrice(ctx context.Context, productID string) (price int, err error) {
	target := *c.endpoint
	target.RawQuery = url.Values{"product_id": {productID}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		return 0, fmt.Errorf("new price request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: get price: %w", usecase.ErrUnavailable, err)
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return 0, fmt.Errorf("price: %w", usecase.ErrNotFound)
	default:
		return 0, fmt.Errorf("%w: get price: status %d", usecase.ErrUnavailable, resp.StatusCode)
	}

	price, err = decodePrice(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("%w: decode price: %w", usecase.ErrUnavailable, err)
	}
	return price, nil
}

func decodePrice(body io.Reader) (int, error) {
	// ポインターにして、項目がないことと 0 円を区別する
	var res struct {
		UnitPrice *int `json:"unit_price"`
	}
	// 上限で切れた JSON は、途中で終わったエラーになる
	if err := json.NewDecoder(io.LimitReader(body, maxBodyBytes)).Decode(&res); err != nil {
		return 0, err
	}
	if res.UnitPrice == nil || *res.UnitPrice < 0 {
		return 0, fmt.Errorf("%w: unit_price is missing or negative", errInvalidResponse)
	}
	return *res.UnitPrice, nil
}
