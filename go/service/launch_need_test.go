package service

import "testing"

func TestLaunchNeedIsPeakWhereStatedElseTheSum(t *testing.T) {
	facts := LaunchFacts{Files: 100, Base: 10, KVBytesPerToken: 2, MaxContext: 50, Slots: 3}
	if got := LaunchNeed(facts, 0); got != 100+10+2*50*3 {
		t.Fatalf("need without a peak: %d", got)
	}
	facts.Peak, facts.HasPeak = 1000, true
	if got := LaunchNeed(facts, 0); got != 1000 {
		t.Fatalf("need with a peak: %d", got)
	}
	if got := LaunchNeed(facts, 20); got != 100+10+2*20*3 {
		t.Fatalf("need at a chosen context: %d", got)
	}
	if got := LaunchNeed(LaunchFacts{Files: 7}, 0); got != 7 {
		t.Fatalf("need of files alone: %d", got)
	}
}

func TestLaunchNeedPeakNeverUndercutsTheFiles(t *testing.T) {
	facts := LaunchFacts{Files: 20 << 30, Peak: 1, HasPeak: true}
	if got := LaunchNeed(facts, 0); got != 20<<30 {
		t.Fatalf("a stated peak of one byte gives a need of %d for 20 GiB of files", got)
	}
	facts.Peak = 30 << 30
	if got := LaunchNeed(facts, 0); got != 30<<30 {
		t.Fatalf("a peak above the files gives %d", got)
	}
}
