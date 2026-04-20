package metrics

import "sync/atomic"

type Snapshot struct {
	SyncSessionsTotal      int64 `json:"sync_sessions_total"`
	BytesSentTotal         int64 `json:"bytes_sent_total"`
	BytesReceivedTotal     int64 `json:"bytes_received_total"`
	ConflictsTotal         int64 `json:"conflicts_total"`
	IntegrityFailuresTotal int64 `json:"integrity_failures_total"`
	RetriesTotal           int64 `json:"retries_total"`
	LastSyncDurationMS     int64 `json:"last_sync_duration_ms"`
	BlocksSentTotal        int64 `json:"blocks_sent_total"`
	BlocksReceivedTotal    int64 `json:"blocks_received_total"`
	BlocksDeduplicatedTotal int64 `json:"blocks_deduplicated_total"`
}

type Collector struct {
	syncSessionsTotal       atomic.Int64
	bytesSentTotal          atomic.Int64
	bytesReceivedTotal      atomic.Int64
	conflictsTotal          atomic.Int64
	integrityFailuresTotal  atomic.Int64
	retriesTotal            atomic.Int64
	lastSyncDurationMS      atomic.Int64
	blocksSentTotal         atomic.Int64
	blocksReceivedTotal     atomic.Int64
	blocksDeduplicatedTotal atomic.Int64
}

func NewCollector() *Collector {
	return &Collector{}
}

func (c *Collector) IncSyncSessionsTotal() {
	c.syncSessionsTotal.Add(1)
}

func (c *Collector) AddBytesSent(n int64) {
	c.bytesSentTotal.Add(n)
}

func (c *Collector) AddBytesReceived(n int64) {
	c.bytesReceivedTotal.Add(n)
}

func (c *Collector) IncConflictsTotal() {
	c.conflictsTotal.Add(1)
}

func (c *Collector) IncIntegrityFailuresTotal() {
	c.integrityFailuresTotal.Add(1)
}

func (c *Collector) IncRetriesTotal() {
	c.retriesTotal.Add(1)
}

func (c *Collector) ObserveSyncDurationMS(ms int64) {
	c.lastSyncDurationMS.Store(ms)
}

func (c *Collector) AddBlocksSent(n int64) {
	c.blocksSentTotal.Add(n)
}

func (c *Collector) AddBlocksReceived(n int64) {
	c.blocksReceivedTotal.Add(n)
}

func (c *Collector) AddBlocksDeduplicated(n int64) {
	c.blocksDeduplicatedTotal.Add(n)
}

func (c *Collector) Snapshot() Snapshot {
	return Snapshot{
		SyncSessionsTotal:       c.syncSessionsTotal.Load(),
		BytesSentTotal:          c.bytesSentTotal.Load(),
		BytesReceivedTotal:      c.bytesReceivedTotal.Load(),
		ConflictsTotal:          c.conflictsTotal.Load(),
		IntegrityFailuresTotal:  c.integrityFailuresTotal.Load(),
		RetriesTotal:            c.retriesTotal.Load(),
		LastSyncDurationMS:      c.lastSyncDurationMS.Load(),
		BlocksSentTotal:         c.blocksSentTotal.Load(),
		BlocksReceivedTotal:     c.blocksReceivedTotal.Load(),
		BlocksDeduplicatedTotal: c.blocksDeduplicatedTotal.Load(),
	}
}

func (c *Collector) Reset() {
	c.syncSessionsTotal.Store(0)
	c.bytesSentTotal.Store(0)
	c.bytesReceivedTotal.Store(0)
	c.conflictsTotal.Store(0)
	c.integrityFailuresTotal.Store(0)
	c.retriesTotal.Store(0)
	c.lastSyncDurationMS.Store(0)
	c.blocksSentTotal.Store(0)
	c.blocksReceivedTotal.Store(0)
	c.blocksDeduplicatedTotal.Store(0)
}
