package main

import "github.com/svnbjrn/spoon/internal/atlas"

// ledgerMeta carries the run provenance the atlas ledger can know from flags.
func (d detailOptions) ledgerMeta(expected ...int) atlas.LedgerMeta {
	m := atlas.LedgerMeta{
		SubtractedUpstream: d.subtractUpstream,
		SubtractedRef:      d.subtractRef,
		ReplayRepo:         d.replayRepo,
		ReplayRef:          d.replayRef,
	}
	if len(expected) > 0 {
		m.ExpectedForks = expected[0]
	}
	return m
}
