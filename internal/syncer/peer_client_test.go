package syncer

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"diploma/internal/transport/httpapi"

	"github.com/stretchr/testify/require"
)

func decompressBody(r *http.Request) io.ReadCloser {
	if r.Header.Get("Content-Encoding") == "gzip" {
		gz, err := gzip.NewReader(r.Body)
		if err != nil {
			return r.Body
		}
		return gz
	}
	return r.Body
}

func TestPeerClientDiffAndGetBlock(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/sync/diff", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(decompressBody(r)).Decode(&httpapi.SyncDiffRequest{})
		_ = json.NewEncoder(w).Encode(httpapi.SyncDiffResponse{
			MissingHashes:    []string{"h2"},
			AlreadyHaveCount: 1,
		})
	})
	mux.HandleFunc("/api/v1/blocks/h2", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("payload"))
	})
	mux.HandleFunc("/api/v1/blocks/batch", func(w http.ResponseWriter, r *http.Request) {
		var req httpapi.BlocksBatchRequest
		_ = json.NewDecoder(decompressBody(r)).Decode(&req)
		out := httpapi.BlocksBatchResponse{Stored: []string{}, Rejected: []string{}}
		for _, b := range req.Blocks {
			out.Stored = append(out.Stored, b.Hash)
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("/api/v1/sync/finalize", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(decompressBody(r)).Decode(&httpapi.SyncFinalizeRequest{})
		_ = json.NewEncoder(w).Encode(httpapi.SyncFinalizeResponse{Applied: true})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := NewPeerClient(2 * time.Second)
	diffResp, err := client.Diff(context.Background(), srv.URL, httpapi.SyncDiffRequest{
		FileID:      "f1",
		VersionID:   "v1",
		BlockHashes: []string{"h1", "h2"},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"h2"}, diffResp.MissingHashes)

	block, err := client.GetBlock(context.Background(), srv.URL, "h2")
	require.NoError(t, err)
	require.Equal(t, []byte("payload"), block)

	batchResp, err := client.PutBlocksBatch(context.Background(), srv.URL, httpapi.BlocksBatchRequest{
		Blocks: []httpapi.BlockPayloadDTO{{Hash: "h2", DataB64: "cGF5bG9hZA==", SizeBytes: 7}},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"h2"}, batchResp.Stored)

	finalizeResp, err := client.Finalize(context.Background(), srv.URL, httpapi.SyncFinalizeRequest{
		FileID:       "f1",
		Path:         "a.txt",
		VersionID:    "v1",
		MerkleRoot:   "root",
		SourceNodeID: "n1",
	})
	require.NoError(t, err)
	require.True(t, finalizeResp.Applied)
}
