package metrics

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCollectorSnapshot(t *testing.T) {
	t.Parallel()

	c := NewCollector()
	c.IncSyncSessionsTotal()
	c.AddBytesSent(100)
	c.AddBytesReceived(50)
	c.IncConflictsTotal()
	c.IncIntegrityFailuresTotal()
	c.ObserveSyncDurationMS(1234)

	s := c.Snapshot()
	require.Equal(t, int64(1), s.SyncSessionsTotal)
	require.Equal(t, int64(100), s.BytesSentTotal)
	require.Equal(t, int64(50), s.BytesReceivedTotal)
	require.Equal(t, int64(1), s.ConflictsTotal)
	require.Equal(t, int64(1), s.IntegrityFailuresTotal)
	require.Equal(t, int64(1234), s.LastSyncDurationMS)
}

func TestCollectorNewMetrics(t *testing.T) {
	t.Parallel()

	c := NewCollector()
	c.IncRetriesTotal()
	c.IncRetriesTotal()
	c.AddBlocksSent(10)
	c.AddBlocksReceived(5)
	c.AddBlocksDeduplicated(3)

	s := c.Snapshot()
	require.Equal(t, int64(2), s.RetriesTotal)
	require.Equal(t, int64(10), s.BlocksSentTotal)
	require.Equal(t, int64(5), s.BlocksReceivedTotal)
	require.Equal(t, int64(3), s.BlocksDeduplicatedTotal)
}

func TestCollectorReset(t *testing.T) {
	t.Parallel()

	c := NewCollector()
	c.IncSyncSessionsTotal()
	c.AddBytesSent(100)
	c.AddBytesReceived(50)
	c.IncConflictsTotal()
	c.IncRetriesTotal()
	c.AddBlocksSent(10)
	c.AddBlocksReceived(5)
	c.AddBlocksDeduplicated(3)

	c.Reset()
	s := c.Snapshot()
	require.Equal(t, int64(0), s.SyncSessionsTotal)
	require.Equal(t, int64(0), s.BytesSentTotal)
	require.Equal(t, int64(0), s.BytesReceivedTotal)
	require.Equal(t, int64(0), s.ConflictsTotal)
	require.Equal(t, int64(0), s.RetriesTotal)
	require.Equal(t, int64(0), s.BlocksSentTotal)
	require.Equal(t, int64(0), s.BlocksReceivedTotal)
	require.Equal(t, int64(0), s.BlocksDeduplicatedTotal)
}

func TestCollectorConcurrency(t *testing.T) {
	t.Parallel()

	c := NewCollector()
	done := make(chan struct{})
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				c.IncSyncSessionsTotal()
				c.AddBytesSent(1)
				c.AddBytesReceived(1)
				c.IncRetriesTotal()
				c.AddBlocksSent(1)
				c.AddBlocksReceived(1)
				c.AddBlocksDeduplicated(1)
			}
			done <- struct{}{}
		}()
	}
	for i := 0; i < 10; i++ {
		<-done
	}
	s := c.Snapshot()
	require.Equal(t, int64(1000), s.SyncSessionsTotal)
	require.Equal(t, int64(1000), s.BytesSentTotal)
}
