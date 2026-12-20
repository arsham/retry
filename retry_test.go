package retry_test

import (
	"context"
	"testing"
	"time"

	"github.com/arsham/retry/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRetryCallbackSlice(t *testing.T) {
	t.Parallel()
	r := retry.Retry{Attempts: 1}
	var calls []int
	first := func() error {
		calls = append(calls, 1)
		return nil
	}
	rest := []func() error{
		func() error {
			calls = append(calls, 2)
			return nil
		},
		func() error {
			calls = append(calls, 3)
			return nil
		},
	}
	require.NoError(t, r.Do(first, rest...))
	require.NoError(t, r.DoContext(context.Background(), first, rest...))
	assert.Equal(t, []int{1, 2, 3, 1, 2, 3}, calls)
}

func TestRetry_Do(t *testing.T) {
	t.Parallel()
	t.Run("Return", testRetryDoReturn)
	t.Run("Zero", testRetryDoZero)
	t.Run("Stopping", testRetryDoStopping)
	t.Run("Panic", testRetryDoPanic)
	t.Run("Sleep", testRetryDoSleep)
	t.Run("MultiFunc", testRetryDoMultiFunc)
	t.Run("ErrorIs", testRetryDoErrorIs)
}

func testRetryDoReturn(t *testing.T) {
	t.Parallel()
	l := &retry.Retry{
		Attempts: 10,
	}
	err := l.Do(func() error {
		return nil
	})
	require.NoError(t, err)

	calls := -1
	err = l.Do(func() error {
		calls++
		if calls < 4 {
			return assert.AnError
		}
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 4, calls, "expected 3 calls")

	err = l.Do(func() error {
		return assert.AnError
	})
	require.EqualError(t, err, assert.AnError.Error())

	l = &retry.Retry{
		Attempts: -1,
	}
	err = l.Do(func() error {
		t.Error("didn't expect to be called")
		return nil
	})
	require.NoError(t, err)
}

func testRetryDoZero(t *testing.T) {
	t.Parallel()
	l := &retry.Retry{}
	calls := 0
	err := l.Do(func() error {
		calls++
		return nil
	})
	require.NoError(t, err)
	assert.Zero(t, calls, "expected zero calls")

	l.Attempts = 10
	err = l.Do(func() error {
		calls++
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 1, calls, "expected 1 call")
}

func testRetryDoStopping(t *testing.T) {
	t.Parallel()
	l := &retry.Retry{
		Attempts: 10,
	}
	calls := 0
	err := l.Do(func() error {
		calls++
		if calls >= 4 {
			return &retry.StopError{Err: assert.AnError}
		}
		return assert.AnError
	})
	assert.Equal(t, 4, calls)
	assert.Equal(t, err, assert.AnError)
}

func testRetryDoPanic(t *testing.T) {
	t.Parallel()
	l := &retry.Retry{
		Attempts: 3,
	}
	calls := -1
	require.NotPanics(t, func() {
		err := l.Do(func() error {
			calls++
			if calls < l.Attempts-1 {
				panic(assert.AnError)
			}
			return nil
		})
		require.NoError(t, err)
	})

	require.NotPanics(t, func() {
		err := l.Do(func() error {
			panic(assert.AnError)
		})
		require.ErrorIs(t, err, assert.AnError)
	})

	require.NotPanics(t, func() {
		err := l.Do(func() error {
			panic(assert.AnError.Error())
		})
		require.Error(t, err)
	})
}

func testRetryDoSleep(t *testing.T) {
	t.Parallel()
	var waits []int
	r := retry.Retry{Attempts: 3, Delay: 5 * time.Millisecond}
	r.Method = func(attempt int, delay time.Duration) time.Duration {
		waits = append(waits, attempt)
		return retry.StandardDelay(attempt, delay)
	}
	start := time.Now()
	calls := 0
	err := r.Do(func() error {
		calls++
		assert.GreaterOrEqual(t, time.Since(start), time.Duration(calls-1)*r.Delay)
		return assert.AnError
	})
	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, 3, calls)
	assert.Equal(t, []int{1, 2}, waits)
}

func TestRetrySingleAttempt(t *testing.T) {
	t.Parallel()
	r := retry.Retry{Attempts: 1, Method: func(int, time.Duration) time.Duration {
		t.Fatal("unexpected delay after last attempt")
		return 0
	}}
	require.ErrorIs(t, r.Do(func() error { return assert.AnError }), assert.AnError)
}

func TestRetryCancelBackoff(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	r := retry.Retry{Attempts: 2, Method: func(int, time.Duration) time.Duration {
		time.AfterFunc(10*time.Millisecond, cancel)
		return 2 * time.Second
	}}
	start := time.Now()
	err := r.DoContext(ctx, func() error {
		calls++
		return assert.AnError
	})
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, calls)
	assert.Less(t, time.Since(start), time.Second)
}

func TestRetryDeadline(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	r := retry.Retry{Attempts: 2, Delay: 2 * time.Second}
	calls := 0
	start := time.Now()
	err := r.DoContext(ctx, func() error {
		calls++
		return assert.AnError
	})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, 1, calls)
	assert.Less(t, time.Since(start), time.Second)
}

func TestRetryMaxDelay(t *testing.T) {
	t.Parallel()
	r := retry.Retry{Attempts: 2, Delay: 2 * time.Second, MaxDelay: 5 * time.Millisecond}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	start := time.Now()
	err := r.DoContext(ctx, func() error { return assert.AnError })
	require.ErrorIs(t, err, assert.AnError)
	assert.GreaterOrEqual(t, time.Since(start), r.MaxDelay)
	assert.Less(t, time.Since(start), time.Second)
}

func TestIncrementalDelay(t *testing.T) {
	t.Parallel()
	assert.Equal(t, time.Duration(0), retry.IncrementalDelay(1, 0))
	assert.Equal(t, time.Second, retry.IncrementalDelay(2, time.Second))
	capped := retry.IncrementalDelayMax(250 * time.Millisecond)
	assert.Equal(t, 250*time.Millisecond, capped(3, 100*time.Millisecond))
	assert.Equal(t, 250*time.Millisecond, capped(2, 1<<62))
	for range 100 {
		got := capped(2, 110*time.Millisecond)
		assert.GreaterOrEqual(t, got, 220*time.Millisecond)
		assert.LessOrEqual(t, got, 250*time.Millisecond)
		assert.Less(t, capped(1, 100*time.Millisecond), 150*time.Millisecond)
	}
}

func testRetryDoMultiFunc(t *testing.T) {
	t.Parallel()
	t.Run("FirstErrors", testRetryDoMultiFuncFirstErrors)
	t.Run("SecondErrors", testRetryDoMultiFuncSecondErrors)
	t.Run("NoErrors", testRetryDoMultiFuncNoErrors)
}

func testRetryDoMultiFuncFirstErrors(t *testing.T) {
	t.Parallel()
	l := &retry.Retry{
		Attempts: 3,
	}
	err := l.Do(func() error {
		return assert.AnError
	}, func() error {
		t.Error("should not be called")
		return nil
	})
	assert.ErrorIs(t, err, assert.AnError)
}

func testRetryDoMultiFuncSecondErrors(t *testing.T) {
	t.Parallel()
	l := &retry.Retry{
		Attempts: 3,
	}

	calls := 0
	err := l.Do(func() error {
		calls++
		return nil
	}, func() error {
		return assert.AnError
	})
	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, 3, calls)
}

func testRetryDoMultiFuncNoErrors(t *testing.T) {
	t.Parallel()
	l := &retry.Retry{
		Attempts: 3,
	}

	calls := 0
	err := l.Do(func() error {
		calls++
		return nil
	}, func() error {
		calls++
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 2, calls)
}

func testRetryDoErrorIs(t *testing.T) {
	t.Parallel()
	r := &retry.Retry{
		Attempts: 1,
	}
	err := r.Do(func() error {
		return &retry.StopError{
			Err: &retry.StopError{Err: assert.AnError},
		}
	})

	assert.ErrorIs(t, err, assert.AnError, err)
}

func TestRetry_DoContext(t *testing.T) {
	t.Parallel()
	// Since the Do() uses the DoContext() method internally, there is no point
	// duplicating the effort. We just test some cases.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	r := &retry.Retry{
		Attempts: 100,
		Delay:    time.Millisecond,
	}
	calls := 0
	err := r.DoContext(ctx, func() error {
		calls++
		if calls < 3 {
			return assert.AnError
		}
		return nil
	}, func() error {
		if calls > 5 {
			cancel()
		}
		return assert.AnError
	})

	assert.Equal(t, 6, calls)
	require.ErrorIs(t, err, context.Canceled, err)

	err = r.DoContext(ctx, func() error {
		cancel()
		return nil
	}, func() error {
		panic("should not happen")
	})

	assert.ErrorIs(t, err, context.Canceled, err)
}

func TestRetryCancelLastAttempt(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := retry.Retry{Attempts: 1}
	err := r.DoContext(ctx, func() error {
		cancel()
		return assert.AnError
	})
	require.ErrorIs(t, err, context.Canceled)
}
