package types

import "iter"

func MapSlice[In, Out any](seq iter.Seq[In], f func(In) Out) []Out {
	return mapSliceAppend([]Out{}, seq, f)
}

func mapSliceAppend[In, Out any](dst []Out, seq iter.Seq[In], f func(In) Out) []Out {
	for v := range seq {
		dst = append(dst, f(v))
	}
	return dst
}
