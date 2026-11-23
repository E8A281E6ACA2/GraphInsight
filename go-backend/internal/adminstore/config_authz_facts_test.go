package adminstore

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func configTestID(n int64) configIntFact     { return configIntFact{configValue, n} }
func configTestText(s string) configTextFact { return configTextFact{configValue, s} }
func configTestBase(p configPermission) configFacts {
	c := &configReadContext{configTestID(7), p, configTimeFact{configTimeFiniteZoned, time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)}}
	n := configTextFact{state: configNull}
	f := configFacts{context: c,
		bindings: []configBindingFact{{configTestID(101), configTestID(7), configTestID(11), configTestText("global"), n, n, n, configTimeFact{state: configTimeNull}}},
		roles:    []configRoleFact{{configTestID(11)}}, edges: []configEdgeFact{{configTestID(201), configTestID(11), configTestID(31)}},
		directory: []configDirectoryFact{{configTestID(31), configTestText("config:read")}}}
	if p == configWrite {
		f.directory = append(f.directory, configDirectoryFact{configTestID(32), configTestText("config:write")})
	}
	configTestDomains(&f)
	return f
}

// Test-only synthetic query assertions. This never loads or proves real data.
func configTestDomains(f *configFacts) {
	mk := func(k configStageKind, ids []int64, codes []string) configReadStage {
		return configReadStage{configStageComplete, k, f.context, ids, codes, true, true, true, true, true, true, true, true, true}
	}
	roles, perms := []int64{}, []int64{}
	for _, b := range f.bindings {
		if !configTestHasID(roles, b.roleID.value) {
			roles = append(roles, b.roleID.value)
		}
	}
	for _, e := range f.edges {
		if !configTestHasID(perms, e.permissionID.value) {
			perms = append(perms, e.permissionID.value)
		}
	}
	codes := []string{string(f.context.permission)}
	for _, d := range f.directory {
		if configTestHasID(perms, d.id.value) && !configTestHasCode(codes, d.code.value) {
			codes = append(codes, d.code.value)
		}
	}
	f.s0 = mk(configS0, []int64{f.context.userID.value}, nil)
	f.s1 = mk(configS1, []int64{f.context.userID.value}, nil)
	f.s2 = mk(configS2, roles, nil)
	f.s3 = mk(configS3, roles, nil)
	f.s4 = mk(configS4, perms, []string{string(f.context.permission)})
	f.s4b = mk(configS4b, nil, codes)
	f.codeDirectory = append([]configDirectoryFact(nil), f.directory...)
}
func configTestHasID(xs []int64, x int64) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
func configTestHasCode(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
func configTestNonTarget(f *configFacts) {
	b := f.bindings[0]
	b.id = configTestID(102)
	b.roleID = configTestID(12)
	f.bindings = append(f.bindings, b)
	b.id = configTestID(103)
	f.bindings = append(f.bindings, b)
	f.roles = append(f.roles, configRoleFact{configTestID(12)})
	f.edges = append(f.edges, configEdgeFact{configTestID(202), configTestID(12), configTestID(32)})
	f.directory = append(f.directory, configDirectoryFact{configTestID(32), configTestText("config:write")})
	configTestDomains(f)
}
func configTestExpect(t *testing.T, f configFacts, p configPermission, want configClassification) {
	t.Helper()
	if got := classifyConfigFacts(f, p); got != want {
		t.Fatalf("classification=%v want=%v", got, want)
	}
}

func TestGI070OfflineCoreDeveloper(t *testing.T) {
	t.Run("01_permissions", func(t *testing.T) {
		for _, p := range []configPermission{configRead, configWrite} {
			for _, edgeP := range []configPermission{configRead, configWrite} {
				t.Run(string(p)+"_edge_"+string(edgeP), func(t *testing.T) {
					f := configTestBase(p)
					if edgeP == configWrite {
						f.edges[0].permissionID = configTestID(32)
						f.directory = []configDirectoryFact{{configTestID(32), configTestText("config:write")}}
						if p == configRead {
							f.directory = append(f.directory, configDirectoryFact{configTestID(31), configTestText("config:read")})
						}
						configTestDomains(&f)
					}
					want := configDeny
					if p == edgeP {
						want = configAllow
					}
					configTestExpect(t, f, p, want)
				})
			}
		}
	})
	t.Run("02_empty_domains", func(t *testing.T) {
		for _, kind := range []string{"no_binding", "no_edge", "non_target", "skip"} {
			t.Run(kind, func(t *testing.T) {
				f := configTestBase(configRead)
				switch kind {
				case "no_binding", "skip":
					f.bindings = nil
					f.roles = nil
					f.edges = nil
				case "no_edge":
					f.edges = nil
				case "non_target":
					f.edges[0].permissionID = configTestID(32)
					f.directory = append(f.directory, configDirectoryFact{configTestID(32), configTestText("config:write")})
				}
				configTestDomains(&f)
				if kind == "skip" {
					f.s2.state = configStageEmptySkip
					f.s3.state = configStageEmptySkip
				}
				configTestExpect(t, f, configRead, configDeny)
			})
		}
	})
	t.Run("03_multiple_paths", func(t *testing.T) {
		for _, sameRole := range []bool{true, false} {
			t.Run(fmt.Sprint(sameRole), func(t *testing.T) {
				f := configTestBase(configRead)
				if sameRole {
					f.edges = append(f.edges, configEdgeFact{configTestID(202), configTestID(11), configTestID(32)})
					f.directory = append(f.directory, configDirectoryFact{configTestID(32), configTestText("other:read")})
				} else {
					b := f.bindings[0]
					b.id = configTestID(102)
					b.roleID = configTestID(12)
					f.bindings = append(f.bindings, b)
					f.roles = append(f.roles, configRoleFact{configTestID(12)})
					f.edges = append(f.edges, configEdgeFact{configTestID(202), configTestID(12), configTestID(31)})
				}
				configTestDomains(&f)
				configTestExpect(t, f, configRead, configAllow)
			})
		}
	})
	t.Run("04_local_scopes", func(t *testing.T) {
		for _, s := range []string{"tenant", "project", "kb"} {
			for _, withGrant := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s_grant_%v", s, withGrant), func(t *testing.T) {
					f := configTestBase(configRead)
					b := f.bindings[0]
					b.scope = configTestText(s)
					b.tenant = configTestText("t")
					b.project = configTestText("p")
					b.kb = configTestText("k")
					if withGrant {
						b.id = configTestID(102)
						f.bindings = append(f.bindings, b)
					} else {
						f.bindings[0] = b
					}
					configTestDomains(&f)
					want := configDeny
					if withGrant {
						want = configAllow
					}
					configTestExpect(t, f, configRead, want)
				})
			}
		}
	})
	t.Run("05_scope_anomalies", func(t *testing.T) {
		mutations := []func(*configBindingFact){func(b *configBindingFact) { b.scope = configTextFact{state: configNull} }}
		for _, s := range []string{"", "GLOBAL", " global", "global ", "unknown"} {
			s := s
			mutations = append(mutations, func(b *configBindingFact) { b.scope = configTestText(s) })
		}
		for field := 0; field < 3; field++ {
			field := field
			for _, v := range []string{"x", " ", "\t"} {
				v := v
				mutations = append(mutations, func(b *configBindingFact) {
					fs := []*configTextFact{&b.tenant, &b.project, &b.kb}
					*fs[field] = configTestText(v)
				})
			}
		}
		for field, s := range []string{"tenant", "project", "kb"} {
			field, s := field, s
			for _, v := range []configTextFact{{state: configNull}, configTestText(""), configTestText(" \t")} {
				v := v
				mutations = append(mutations, func(b *configBindingFact) {
					b.scope = configTestText(s)
					fs := []*configTextFact{&b.tenant, &b.project, &b.kb}
					*fs[field] = v
				})
			}
			for other := 0; other < 3; other++ {
				if other == field {
					continue
				}
				other := other
				mutations = append(mutations, func(b *configBindingFact) {
					b.scope = configTestText(s)
					fs := []*configTextFact{&b.tenant, &b.project, &b.kb}
					*fs[field] = configTestText("ok")
					*fs[other] = configTestText(" ")
				})
			}
		}
		for i, mutate := range mutations {
			for _, withGrant := range []bool{false, true} {
				t.Run(fmt.Sprintf("%d_grant_%v", i, withGrant), func(t *testing.T) {
					f := configTestBase(configRead)
					b := f.bindings[0]
					mutate(&b)
					if withGrant {
						b.id = configTestID(102)
						f.bindings = append(f.bindings, b)
					} else {
						f.bindings[0] = b
					}
					configTestDomains(&f)
					configTestExpect(t, f, configRead, configIndeterminate)
				})
			}
		}
		t.Run("null_empty_global", func(t *testing.T) {
			f := configTestBase(configRead)
			f.bindings[0].tenant = configTestText("")
			f.bindings[0].project = configTestText("")
			f.bindings[0].kb = configTestText("")
			configTestExpect(t, f, configRead, configAllow)
		})
	})
	t.Run("06_time_boundaries", func(t *testing.T) {
		for _, delta := range []int{-1, 0, 1} {
			for _, zoned := range []bool{false, true} {
				t.Run(fmt.Sprintf("%d_offset_%v", delta, zoned), func(t *testing.T) {
					f := configTestBase(configRead)
					v := f.context.t0.value.Add(time.Duration(delta) * time.Second)
					if zoned {
						v = v.In(time.FixedZone("plus8", 8*3600))
					}
					f.bindings[0].expires = configTimeFact{configTimeFiniteZoned, v}
					want := configDeny
					if delta > 0 {
						want = configAllow
					}
					configTestExpect(t, f, configRead, want)
				})
			}
		}
		t.Run("null", func(t *testing.T) { configTestExpect(t, configTestBase(configRead), configRead, configAllow) })
	})
	t.Run("07_illegal_times", func(t *testing.T) {
		for _, s := range []configTimeState{configTimeDecodeFailure, configTimeNull, configTimeUnparseable, configTimeUnzoned, configTimePositiveInfinity, configTimeNegativeInfinity, 99} {
			for _, target := range []string{"t0", "expiry"} {
				if target == "expiry" && s == configTimeNull {
					continue
				}
				t.Run(fmt.Sprintf("%s_%d", target, s), func(t *testing.T) {
					f := configTestBase(configRead)
					if target == "t0" {
						f.context.t0.state = s
					} else {
						f.bindings[0].expires.state = s
					}
					configTestExpect(t, f, configRead, configIndeterminate)
				})
			}
		}
	})
	t.Run("08_binding_duplicates", func(t *testing.T) {
		for _, delta := range []int{-1, 0, 1} {
			t.Run(fmt.Sprint(delta), func(t *testing.T) {
				f := configTestBase(configRead)
				b := f.bindings[0]
				b.id = configTestID(102)
				b.tenant = configTestText("")
				b.expires = configTimeFact{configTimeFiniteZoned, f.context.t0.value.Add(time.Duration(delta) * time.Second)}
				f.bindings = append(f.bindings, b)
				configTestExpect(t, f, configRead, configIndeterminate)
			})
		}
	})
	t.Run("09_non_target_exception", func(t *testing.T) {
		for _, kind := range []string{"logical_only", "physical", "decode_scope", "decode_expiry", "edge_duplicate", "now_target", "semantic_bad"} {
			t.Run(kind, func(t *testing.T) {
				f := configTestBase(configRead)
				configTestNonTarget(&f)
				want := configIndeterminate
				switch kind {
				case "logical_only":
					want = configAllow
				case "physical":
					f.bindings[2].id = f.bindings[1].id
				case "decode_scope":
					f.bindings[1].scope.state = configDecodeFailure
				case "decode_expiry":
					f.bindings[1].expires.state = configTimeDecodeFailure
				case "edge_duplicate":
					e := f.edges[1]
					e.id = configTestID(203)
					f.edges = append(f.edges, e)
				case "now_target":
					f.context.permission = configWrite
					configTestDomains(&f)
				case "semantic_bad":
					f.bindings[1].scope = configTestText("BAD")
					f.bindings[1].expires.state = configTimeUnzoned
					want = configAllow
				}
				configTestExpect(t, f, f.context.permission, want)
			})
		}
	})
	t.Run("10_structure", func(t *testing.T) {
		cases := []func(*configFacts){
			func(f *configFacts) { f.roles = nil }, func(f *configFacts) { f.directory = nil },
			func(f *configFacts) { f.bindings[0].id = configTestID(0) }, func(f *configFacts) { f.bindings[0].userID = configTestID(8) },
			func(f *configFacts) { f.bindings[0].roleID.state = configNull }, func(f *configFacts) { f.edges[0].roleID = configTestID(12) },
			func(f *configFacts) { f.edges[0].permissionID.state = configDecodeFailure }, func(f *configFacts) { f.edges[0].id = configTestID(-1) },
			func(f *configFacts) { f.bindings = append(f.bindings, f.bindings[0]) }, func(f *configFacts) { f.roles = append(f.roles, f.roles[0]) },
			func(f *configFacts) { f.edges = append(f.edges, f.edges[0]) }, func(f *configFacts) { f.directory = append(f.directory, f.directory[0]) },
			func(f *configFacts) { e := f.edges[0]; e.id = configTestID(202); f.edges = append(f.edges, e) },
			func(f *configFacts) { f.roles = append(f.roles, configRoleFact{configTestID(12)}) },
		}
		for i, mutate := range cases {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				f := configTestBase(configRead)
				mutate(&f)
				configTestExpect(t, f, configRead, configIndeterminate)
			})
		}
		t.Run("cross_table_same_id", func(t *testing.T) {
			f := configTestBase(configRead)
			f.bindings[0].id = configTestID(11)
			f.edges[0].id = configTestID(11)
			configTestExpect(t, f, configRead, configAllow)
		})
	})
	t.Run("11_directory_closure", func(t *testing.T) {
		for _, kind := range []string{"missing_target_empty", "duplicate_target_empty", "missing_write", "s4b_missing", "s4b_mismatch", "s4b_duplicate_code", "s4b_missing_nonP", "s4b_outside", "s4_extra"} {
			t.Run(kind, func(t *testing.T) {
				f := configTestBase(configRead)
				switch kind {
				case "missing_target_empty", "duplicate_target_empty":
					f.bindings = nil
					f.roles = nil
					f.edges = nil
					if kind == "missing_target_empty" {
						f.directory = nil
					} else {
						d := f.directory[0]
						d.id = configTestID(32)
						f.directory = append(f.directory, d)
					}
					configTestDomains(&f)
				case "missing_write":
					f = configTestBase(configWrite)
					f.directory = f.directory[:1]
					configTestDomains(&f)
				case "s4b_missing":
					f.codeDirectory = nil
				case "s4b_mismatch":
					f.codeDirectory[0].id = configTestID(32)
				case "s4b_duplicate_code":
					d := f.codeDirectory[0]
					d.id = configTestID(32)
					f.codeDirectory = append(f.codeDirectory, d)
				case "s4b_missing_nonP":
					configTestNonTarget(&f)
					f.codeDirectory = f.codeDirectory[:1]
				case "s4b_outside":
					f.codeDirectory = append(f.codeDirectory, configDirectoryFact{configTestID(32), configTestText("other:read")})
				case "s4_extra":
					f.directory = append(f.directory, configDirectoryFact{configTestID(32), configTestText("other:read")})
				}
				configTestExpect(t, f, f.context.permission, configIndeterminate)
			})
		}
	})
	t.Run("12_code_bytes", func(t *testing.T) {
		codes := []string{"Config:read", "config:Read", " config:read", "config:read ", "é:read", "a", "a:b:c", ":a", "a:", "1a:b", "a:1b", "a:b!", "a\x00:b", "a:" + strings.Repeat("b", 98), "a:" + strings.Repeat("b", 99), "a_0-z:b_9"}
		for i, code := range codes {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				f := configTestBase(configRead)
				configTestNonTarget(&f)
				f.directory[1].code = configTestText(code)
				configTestDomains(&f)
				want := configIndeterminate
				if i == 13 || i == 15 {
					want = configAllow
				}
				configTestExpect(t, f, configRead, want)
			})
		}
		t.Run("null", func(t *testing.T) {
			f := configTestBase(configRead)
			f.directory[0].code.state = configNull
			configTestExpect(t, f, configRead, configIndeterminate)
		})
	})
	t.Run("13_stages", func(t *testing.T) {
		for stage := 0; stage < 6; stage++ {
			for failure := 0; failure < 18; failure++ {
				t.Run(fmt.Sprintf("%d_%d", stage, failure), func(t *testing.T) {
					f := configTestBase(configRead)
					stages := []*configReadStage{&f.s0, &f.s1, &f.s2, &f.s3, &f.s4, &f.s4b}
					s := stages[stage]
					switch failure {
					case 0:
						s.state = configStageIncomplete
					case 1:
						s.state = configStageFailed
					case 2:
						s.state = configStageEmptySkip
					case 3:
						s.eof = false
					case 4:
						s.scanned = false
					case 5:
						s.iterated = false
					case 6:
						s.closed = false
					case 7:
						s.authoritative = false
					case 8:
						s.visible = false
					case 9:
						s.physical = false
					case 10:
						s.nonNullKeys = false
					case 11:
						s.exactBytes = false
					case 12:
						s.context = nil
					case 13:
						c := *f.context
						s.context = &c
					case 14:
						s.kind = 0
					case 15:
						s.ids = append(s.ids, 999)
					case 16:
						s.codes = append(s.codes, "other:read")
					case 17:
						s.context = &configReadContext{}
					}
					configTestExpect(t, f, configRead, configIndeterminate)
				})
			}
		}
		for stage := 0; stage < 6; stage++ {
			t.Run(fmt.Sprintf("empty_incomplete_%d", stage), func(t *testing.T) {
				f := configTestBase(configRead)
				f.bindings = nil
				f.roles = nil
				f.edges = nil
				configTestDomains(&f)
				stages := []*configReadStage{&f.s0, &f.s1, &f.s2, &f.s3, &f.s4, &f.s4b}
				stages[stage].state = configStageIncomplete
				configTestExpect(t, f, configRead, configIndeterminate)
			})
		}
	})
	t.Run("14_commit_contract_model", func(t *testing.T) {
		// This is ONLY a contract model, not a production consumer or issuer.
		consume := func(result configClassification, phase string) configClassification {
			if phase != "commit_success" {
				return configIndeterminate
			}
			return result
		}
		for _, p := range []configPermission{configRead, configWrite} {
			for _, phase := range []string{"pending", "failed", "unknown", "rollback", "commit_success"} {
				t.Run(string(p)+"_"+phase, func(t *testing.T) {
					f := configTestBase(p)
					result := classifyConfigFacts(f, p)
					want := configAllow
					if p == configWrite {
						want = configDeny
					}
					if result != want {
						t.Fatalf("tentative=%v want=%v", result, want)
					}
					if phase != "commit_success" {
						want = configIndeterminate
					}
					if got := consume(result, phase); got != want {
						t.Fatalf("model=%v want=%v", got, want)
					}
				})
			}
		}
	})
	t.Run("15_recovery_expiry", func(t *testing.T) {
		for _, kind := range []string{"allow", "deny", "still_bad", "relabel_only", "natural_A", "natural_B", "renewed_C"} {
			t.Run(kind, func(t *testing.T) {
				old := configTestBase(configRead)
				old.s3.state = configStageFailed
				configTestExpect(t, old, configRead, configIndeterminate)
				fresh := configTestBase(configRead)
				want := configAllow
				switch kind {
				case "deny":
					fresh.edges = nil
					configTestDomains(&fresh)
					want = configDeny
				case "still_bad":
					fresh.s4b.closed = false
					want = configIndeterminate
				case "relabel_only":
					fresh = old
					c := *old.context
					fresh.context = &c
					want = configIndeterminate
				case "natural_A", "natural_B", "renewed_C":
					expiry := fresh.context.t0.value.Add(time.Second)
					fresh.bindings[0].expires = configTimeFact{configTimeFiniteZoned, expiry}
					if kind != "natural_A" {
						fresh.context.t0.value = expiry
					}
					if kind == "natural_B" {
						want = configDeny
					}
					if kind == "renewed_C" {
						fresh.bindings[0].expires.value = expiry.Add(time.Second)
					}
				}
				configTestExpect(t, fresh, configRead, want)
			})
		}
	})
	t.Run("16_invariants", func(t *testing.T) {
		t.Run("order_repeat_no_mutation", func(t *testing.T) {
			f := configTestBase(configRead)
			configTestNonTarget(&f)
			before := fmt.Sprintf("%#v %#v %#v", f.bindings, f.edges, f.directory)
			for i := 0; i < 10; i++ {
				configTestExpect(t, f, configRead, configAllow)
			}
			after := fmt.Sprintf("%#v %#v %#v", f.bindings, f.edges, f.directory)
			if before != after {
				t.Fatal("mutated rows")
			}
			reverse := func(v interface{}) {
				s := reflect.ValueOf(v)
				swap := reflect.Swapper(v)
				for i, j := 0, s.Len()-1; i < j; i, j = i+1, j-1 {
					swap(i, j)
				}
			}
			reverse(f.bindings)
			reverse(f.roles)
			reverse(f.edges)
			reverse(f.directory)
			reverse(f.codeDirectory)
			reverse(f.s4.ids)
			reverse(f.s4b.codes)
			configTestExpect(t, f, configRead, configAllow)
		})
		for _, p := range []configPermission{"", "config:delete", "CONFIG:READ", " config:read"} {
			t.Run("bad_permission_"+string(p), func(t *testing.T) { configTestExpect(t, configTestBase(configRead), p, configIndeterminate) })
		}
		for _, kind := range []string{"nil", "permission", "user_null", "user_zero", "foreign_context"} {
			t.Run(kind, func(t *testing.T) {
				f := configTestBase(configRead)
				switch kind {
				case "nil":
					f.context = nil
				case "permission":
					f.context.permission = configWrite
				case "user_null":
					f.context.userID.state = configNull
				case "user_zero":
					f.context.userID.value = 0
				case "foreign_context":
					f.context = configTestBase(configRead).context
				}
				configTestExpect(t, f, configRead, configIndeterminate)
			})
		}
	})
}
