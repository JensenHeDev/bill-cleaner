package review

import (
	"github.com/JensenHeDev/bill-cleaner/internal/engine"
)

type LoadAudit func() (engine.AuditConfig, error)

func (q *queue) reaudit(revision int64, load LoadAudit) (engine.AuditStats, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if revision != q.revision {
		return engine.AuditStats{}, errConflict
	}
	config, err := load()
	if err != nil {
		return engine.AuditStats{}, err
	}
	stats, err := q.report.Reaudit(config, q.save)
	if err != nil {
		return engine.AuditStats{}, err
	}
	if stats.Updated > 0 {
		q.groups = map[merchantGroup]int{}
		q.totals = aggregate{}
		clear(q.blocks)
		for i := range q.report.Entries {
			q.adjust(i, &q.report.Entries[i], 1)
		}
		q.offsets.peers = nil
		q.revision++
	}
	return stats, nil
}
