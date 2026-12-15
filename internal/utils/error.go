package utils

// type Errorable[T, U any]

func OrElse[T, U any](v func(t ...U) (T, error), deflt T) T {
	n, err := v()
	if err != nil {
		return deflt
	}
	return n
}

func OrZero[T any](v T, err error) T {
	if err != nil {
		var zero T
		return zero
	}
	return v
}
