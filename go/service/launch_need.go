package service

import "math"

// LaunchFacts are an offer's memory facts as a launch reads them. Files is
// the bytes of the files the launch loads. Peak is the measured need at the
// offer's own settings, used only when HasPeak. MaxContext is the context a
// launch at the offer's own settings holds; Slots below one reads as one.
type LaunchFacts struct {
	Files           int64
	Base            int64
	Peak            int64
	HasPeak         bool
	KVBytesPerToken int64
	MaxContext      int64
	Slots           int64
}

// LaunchNeed is the memory one launch needs. With no chosen context it is
// the measured peak where stated, and never less than the files. Otherwise, and whenever chosenContext is
// positive, it is the files, plus KVBytesPerToken times the context times
// the slots, plus Base, where the context is chosenContext or else
// MaxContext. Negative numbers count as zero and a sum past the largest
// int64 stops there.
func LaunchNeed(f LaunchFacts, chosenContext int64) int64 {
	if chosenContext <= 0 && f.HasPeak && f.Peak > 0 {
		return max(f.Peak, f.Files)
	}
	context := f.MaxContext
	if chosenContext > 0 {
		context = chosenContext
	}
	slots := max(f.Slots, 1)
	need := addNeed(max(f.Files, 0), max(f.Base, 0))
	kv := max(f.KVBytesPerToken, 0)
	if kv > 0 && context > 0 {
		if kv > math.MaxInt64/context/slots {
			return math.MaxInt64
		}
		need = addNeed(need, kv*context*slots)
	}
	return need
}

func addNeed(a, b int64) int64 {
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}
