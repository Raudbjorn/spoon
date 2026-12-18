package main

import "testing"

func TestLedgerMetaFromOptions(t *testing.T) {
	d := detailOptions{subtractUpstream: "ggml-org/llama.cpp", subtractRef: "master", replayRepo: "Raudbjorn/ggml-llama.cpp", replayRef: "a276d32747"}
	m := d.ledgerMeta()
	if m.SubtractedUpstream != "ggml-org/llama.cpp" || m.SubtractedRef != "master" {
		t.Fatalf("%+v", m)
	}
	if m.ReplayRepo != "Raudbjorn/ggml-llama.cpp" || m.ReplayRef != "a276d32747" {
		t.Fatalf("%+v", m)
	}
}
