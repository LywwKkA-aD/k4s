package main

// idleGCPercent is the GOGC k4s runs with. An idle dashboard keeps about
// 3 MB of live heap; at the runtime's default of 100 the heap grows to
// twice that between collections, and the scavenger keeps those pages
// resident, so up to half of the heap's resident set is garbage waiting
// for the next cycle. At 50 an idle dashboard holds 1.5 to 2 MB less (the
// E6 budget is 40 MB on a Pi) for a few more collections of a small heap,
// each a few milliseconds of CPU.
const idleGCPercent = 50

// gcTarget returns the GC percent main sets, and false when the
// environment names GOGC itself: an explicit choice, even an empty one,
// wins over k4s's.
func gcTarget(lookupEnv func(string) (string, bool)) (int, bool) {
	if _, set := lookupEnv("GOGC"); set {
		return 0, false
	}
	return idleGCPercent, true
}
