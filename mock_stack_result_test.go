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

package mockey

import (
	"context"
	"reflect"
	"runtime"
	"testing"
)

// When the stack does not move on its own, the hook must not move it either.
//
// Here the caller keeps *stackResultOpt on its own stack (the target lets it
// not escape), the hook stores that argument, checks it, and returns a fresh
// heap value holding a slice -- the shape of a typical MockUnsafe(...).To(...)
// in a business test. Nothing in the call grows the stack. If mocking forces
// a copystack anyway and then rewrites argument words by hand, the result can
// be corrupted: the slice's backing array is collected and reused while the
// caller still holds it, or the GC aborts with "found bad pointer in Go heap".

type stackResultOpt struct{ URI string }

type stackResultURL struct {
	URI  string
	List []string
}

//go:noinline
func stackResultTarget(ctx context.Context, opt *stackResultOpt) *stackResultURL {
	if ctx == nil || opt == nil || opt.URI == "" {
		return nil
	}
	return &stackResultURL{URI: opt.URI + "-real", List: []string{opt.URI}}
}

//go:noinline
func callStackResultTarget(ctx context.Context, uri string) *stackResultURL {
	opt := &stackResultOpt{URI: uri} // does not escape: lives in this frame
	return stackResultTarget(ctx, opt)
}

func TestHookResultSurvivesWithoutStackMove(t *testing.T) {
	const iterations = 300
	bad := 0
	for i := 0; i < iterations; i++ {
		var captured *stackResultOpt
		var got *stackResultURL
		PatchConvey("hook result", t, func() {
			MockUnsafe(stackResultTarget).To(func(ctx context.Context, opt *stackResultOpt) *stackResultURL {
				captured = opt
				if ctx == nil || opt == nil || opt.URI != "u" {
					return nil
				}
				return &stackResultURL{URI: "packed", List: []string{"url1", "url2"}}
			}).Build()
			got = callStackResultTarget(context.Background(), "u")
			for k := 0; k < 3; k++ {
				runtime.GC()
				_ = make([]byte, 1<<16)
			}
		})
		if got == nil || got.URI != "packed" || !reflect.DeepEqual(got.List, []string{"url1", "url2"}) {
			bad++
		}
		runtime.KeepAlive(captured)
	}
	if bad > 0 {
		t.Fatalf("hook result corrupted in %d/%d iterations", bad, iterations)
	}
}
