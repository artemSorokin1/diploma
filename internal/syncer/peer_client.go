package syncer

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"diploma/internal/transport/httpapi"
)

type PeerClient struct {
	http *http.Client
}

func NewPeerClient(timeout time.Duration) *PeerClient {
	dialTimeout := 3 * time.Second
	if timeout < dialTimeout {
		dialTimeout = timeout
	}
	return &PeerClient{
		http: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				DialContext:         (&net.Dialer{Timeout: dialTimeout}).DialContext,
				MaxIdleConns:        20,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
				DisableCompression:  false,
			},
		},
	}
}

func (c *PeerClient) Announce(ctx context.Context, baseURL string, req httpapi.SyncAnnounceRequest) (httpapi.SyncAnnounceResponse, error) {
	var out httpapi.SyncAnnounceResponse
	if err := c.postJSON(ctx, join(baseURL, "/api/v1/sync/announce"), req, &out); err != nil {
		return httpapi.SyncAnnounceResponse{}, err
	}
	return out, nil
}

func (c *PeerClient) Diff(ctx context.Context, baseURL string, req httpapi.SyncDiffRequest) (httpapi.SyncDiffResponse, error) {
	var out httpapi.SyncDiffResponse
	if err := c.postJSON(ctx, join(baseURL, "/api/v1/sync/diff"), req, &out); err != nil {
		return httpapi.SyncDiffResponse{}, err
	}
	return out, nil
}

func (c *PeerClient) HasBlocks(ctx context.Context, baseURL string, hashes []string) (httpapi.BlocksHasResponse, error) {
	var out httpapi.BlocksHasResponse
	if err := c.postJSON(ctx, join(baseURL, "/api/v1/blocks/has"), httpapi.BlocksHasRequest{Hashes: hashes}, &out); err != nil {
		return httpapi.BlocksHasResponse{}, err
	}
	return out, nil
}

func (c *PeerClient) PutBlocksBatch(ctx context.Context, baseURL string, req httpapi.BlocksBatchRequest) (httpapi.BlocksBatchResponse, error) {
	var out httpapi.BlocksBatchResponse
	if err := c.postJSON(ctx, join(baseURL, "/api/v1/blocks/batch"), req, &out); err != nil {
		return httpapi.BlocksBatchResponse{}, err
	}
	return out, nil
}

func (c *PeerClient) Finalize(ctx context.Context, baseURL string, req httpapi.SyncFinalizeRequest) (httpapi.SyncFinalizeResponse, error) {
	var out httpapi.SyncFinalizeResponse
	if err := c.postJSON(ctx, join(baseURL, "/api/v1/sync/finalize"), req, &out); err != nil {
		return httpapi.SyncFinalizeResponse{}, err
	}
	return out, nil
}

func (c *PeerClient) GetBlock(ctx context.Context, baseURL, hash string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, join(baseURL, "/api/v1/blocks/"+hash), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("get block status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return io.ReadAll(resp.Body)
}

func (c *PeerClient) postJSON(ctx context.Context, url string, in any, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(body); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("X-SDSync-Protocol-Version", "1.0")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("post %s status %d: %s", url, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func join(baseURL, path string) string {
	return strings.TrimRight(baseURL, "/") + path
}
