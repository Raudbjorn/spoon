package main

import "github.com/svnbjrn/spoon/internal/atlas"

// ledgerMeta carries the run provenance the atlas ledger can know from flags.
func (d detailOptions) ledgerMeta() atlas.LedgerMeta {
	return atlas.LedgerMeta{
		SubtractedUpstream: d.subtractUpstream,
		SubtractedRef:      d.subtractRef,
		ReplayRepo:         d.replayRepo,
		ReplayRef:          d.replayRef,
	}
}
