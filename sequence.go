package openddl

const segmentSize = 1024

// A sequence uses ordinary append for small lists. Once the first backing
// array fills at or above segmentSize, keep it and fill fixed-size segments.
// Only a successfully parsed list needs a contiguous result.
type sequence[T any] struct {
	segments [][]T
	tail     []T
	saved    int
}

func (q *sequence[T]) len() int { return q.saved + len(q.tail) }

func (q *sequence[T]) add(x T) {
	if len(q.tail) == cap(q.tail) && len(q.tail) >= segmentSize {
		q.saveTail()
	}
	q.tail = append(q.tail, x)
}

func (q *sequence[T]) saveTail() {
	q.segments = append(q.segments, q.tail)
	q.saved += len(q.tail)
	q.tail = make([]T, 0, segmentSize)
}

func (q *sequence[T]) finish() []T {
	if q.saved == 0 {
		return q.tail
	}
	out := make([]T, 0, q.len())
	for _, segment := range q.segments {
		out = append(out, segment...)
	}
	return append(out, q.tail...)
}
