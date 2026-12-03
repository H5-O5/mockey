/*
 * Copyright 2022 ByteDance Inc.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package tool

import (
	"reflect"
	"testing"
)

// A StackGuard runs on every mocked call. It may only follow a stack move,
// never cause one: a forced copystack invalidates every heap copy the hook
// made of a stack argument, even when nothing else would have moved the stack.
func TestStackGuardDoesNotMoveStack(t *testing.T) {
	type result struct {
		before, after gStack
	}
	done := make(chan result)
	go func() {
		// A fresh goroutine starts on a small stack, so any headroom
		// reservation would have to grow it.
		before := currentStack(getG())
		sg := NewStackGuard()
		x := 1
		args := []reflect.Value{reflect.ValueOf(&x)}
		sg.Fix(args)
		sg.Release(args)
		done <- result{before, currentStack(getG())}
	}()
	r := <-done
	if r.before != r.after {
		t.Fatalf("StackGuard moved the stack: [0x%x,0x%x) -> [0x%x,0x%x)",
			r.before.lo, r.before.hi, r.after.lo, r.after.hi)
	}
}
