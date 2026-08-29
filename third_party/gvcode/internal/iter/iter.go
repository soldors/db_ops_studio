package iter

type Seq[T any] func(yield func(T) bool)

func Pull[T any](seq Seq[T]) (func() (T, bool), func()) {
	values := make(chan T)
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		seq(func(v T) bool {
			select {
			case values <- v:
				return true
			case <-done:
				return false
			}
		})
		close(values)
	}()
	var zero T
	return func() (T, bool) {
			v, ok := <-values
			if !ok {
				return zero, false
			}
			return v, true
		}, func() {
			select {
			case <-done:
			default:
				close(done)
			}
			<-finished
		}
}
