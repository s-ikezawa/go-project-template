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

	"github.com/s-ikezawa/go-project-template/modules/ordering/internal/usecase"
)

const maxBodyBytes = 1 << 20

var (
	// URL はエラーに入れない。URL に書いたパスワードが、ログに残る
	errInvalidURL       = errors.New("price url must be an absolute http(s) url")
	errInvalidResponse  = errors.New("invalid response")
	errUnexpectedStatus = errors.New("unexpected status")
)

// Client は、usecase.Prices の実装。
type Client struct {
	endpoint *url.URL
	http     *http.Client
}

// New は、baseURL の価格サービスを呼ぶ Client を作る。timeout は、応答を読み終えるまでの上限。
func New(baseURL string, timeout time.Duration) (*Client, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, errInvalidURL
	}
	if (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, errInvalidURL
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

	if err := checkStatus(resp.StatusCode); err != nil {
		return 0, fmt.Errorf("get price: %w", err)
	}
	price, err = decodePrice(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("%w: decode price: %w", usecase.ErrUnavailable, err)
	}
	return price, nil
}

// checkStatus は、時間を置けば成功しそうなものだけを ErrUnavailable にする。400 や 401 は、こちらの間違いなので分ける。
// 404 は「商品がない」と見なす。相手の URL を間違えたときも 404 になり、見分けられない。
func checkStatus(status int) error {
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusNotFound:
		return usecase.ErrNotFound
	case status == http.StatusTooManyRequests || status >= http.StatusInternalServerError:
		return fmt.Errorf("%w: status %d", usecase.ErrUnavailable, status)
	default:
		return fmt.Errorf("%w: %d", errUnexpectedStatus, status)
	}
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
