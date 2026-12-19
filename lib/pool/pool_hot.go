package pool

func run[In, Out any, W Worker[In, Out]](w W, in []In, out []Out) {
	for i, x := range in {
		out[i] = w.Do(x)
	}
}

func (q *queue) take(items int) (lo, hi int, ok bool) {
	hi = int(q.next.Add(batch))
	lo = hi - batch
	return lo, min(hi, items), lo < items
}
