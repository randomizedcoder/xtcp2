package nfsmutate

// Rng is a small deterministic generator (splitmix64): a run's changes are
// repeated by the run's seed alone, and nothing in the generator depends
// on the platform or on the order of a map.
type Rng struct {
	state uint64
}

// New is the generator at SEED.
func New(seed uint64) *Rng {
	return &Rng{state: seed}
}

// Next gives the generator's next 64 bits.
func (r *Rng) Next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// NextN gives a number from 0 to N-1; N is not 0.
func (r *Rng) NextN(n uint64) uint64 {
	return r.Next() % n
}
