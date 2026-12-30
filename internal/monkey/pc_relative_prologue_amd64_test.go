//go:build amd64 && !windows
// +build amd64,!windows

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

package monkey

import (
	"reflect"
	"testing"

	"github.com/bytedance/mockey/internal/monkey/common"
	"github.com/bytedance/mockey/internal/monkey/inst"
)

// pcRelPrologueTarget mirrors the shape that regressed in real Go builds
// (ti/netlink httpclient.New3PGClient): the function entry is the runtime
// stack-check prologue -- CMP RSP-ish stack bounds followed by a PC-relative
// JBE -- then ordinary body. The legacy twelve-byte trampoline can relocate
// that prefix, so PatchValue must keep using it instead of rerouting through
// the five-byte E9 relay. On an optimized build (app/go drops -N once the fork
// is served) the relay path entered the hook twice for such targets, which
// showed up as call-count assertions seeing 2 instead of 1.
//
//go:noinline
func pcRelPrologueTarget(a int) int {
	if a > 0 {
		return a * 2
	}
	return pcRelPrologueGlobal
}

var pcRelPrologueGlobal = 7

// prefixHasPCRelative reports whether the first legacy cut contains a
// PC-relative instruction. The test skips when the compiler emitted a prologue
// without one (e.g. -N / very small functions), because the routing decision
// under test only applies in that case.
func prefixHasPCRelative(t *testing.T, addr uintptr) bool {
	t.Helper()
	code := common.BytesOf(addr, 64)
	idx, ok := inst.TryDisassemble(code, len(inst.BranchInto(0)), true)
	if !ok {
		t.Fatalf("could not disassemble target entry")
	}
	return inst.HasPCRelative(code[:idx])
}

func TestPatchPrefersLegacyRelocateForPCRelativePrologue(t *testing.T) {
	addr := reflect.ValueOf(pcRelPrologueTarget).Pointer()
	if !prefixHasPCRelative(t, addr) {
		t.Skip("compiler emitted no PC-relative instruction in the entry prefix")
	}

	var calls int
	var proxy func(int) int
	patch := PatchFunc(pcRelPrologueTarget, func(a int) int {
		calls++
		return -1
	}, &proxy, false)
	defer patch.Unpatch()

	if patch.shortBranch {
		t.Fatal("PC-relative prologue took the five-byte short relay; legacy relocation should be preferred")
	}

	if got := pcRelPrologueTarget(3); got != -1 {
		t.Fatalf("patched target = %d, want -1", got)
	}
	if calls != 1 {
		t.Fatalf("hook entered %d times for one call, want 1", calls)
	}

	// Origin must still work through the relocated trampoline.
	if got := proxy(3); got != 6 {
		t.Fatalf("origin(3) = %d, want 6", got)
	}
	if calls != 1 {
		t.Fatalf("origin call entered hook %d times, want 1 (proxy bypasses hook)", calls)
	}
}

// TestPatchPrefersLegacyRelocateForPCRelativePrologueRepeated mirrors a
// multi-subtest fixture: re-patching the same target after Unpatch must keep
// the same routing and the call count must stay exact.
func TestPatchPCRelativePrologueRepeated(t *testing.T) {
	addr := reflect.ValueOf(pcRelPrologueTarget).Pointer()
	if !prefixHasPCRelative(t, addr) {
		t.Skip("compiler emitted no PC-relative instruction in the entry prefix")
	}

	for i := 0; i < 3; i++ {
		calls := 0
		var proxy func(int) int
		patch := PatchFunc(pcRelPrologueTarget, func(a int) int {
			calls++
			return -1
		}, &proxy, false)

		if got := pcRelPrologueTarget(2); got != -1 {
			t.Fatalf("iter %d: patched target = %d, want -1", i, got)
		}
		if calls != 1 {
			t.Fatalf("iter %d: hook entered %d times, want 1", i, calls)
		}
		if patch.shortBranch {
			t.Fatalf("iter %d: unexpectedly took the short relay", i)
		}
		patch.Unpatch()
		if got := pcRelPrologueTarget(2); got != 4 {
			t.Fatalf("iter %d: after unpatch = %d, want 4", i, got)
		}
	}
}
