package adminstore

import (
	"strings"
	"time"
)

// This file only classifies supplied facts provisionally. None of these types,
// stage assertions, or results prove a database read or confer authorization.
// There is deliberately no adapter, committed result, or proof constructor.
type configClassification uint8

const (
	configIndeterminate configClassification = iota
	configAllow
	configDeny
)

type configPermission string

const (
	configRead  configPermission = "config:read"
	configWrite configPermission = "config:write"
)

// Zero is unknown/undecodable, never SQL NULL. Values are retained even when
// invalid; a loader must not normalize, filter, or deduplicate physical rows.
type configValueState uint8

const (
	configDecodeFailure configValueState = iota
	configNull
	configValue
)

type configIntFact struct {
	state configValueState
	value int64
}

type configTextFact struct {
	state configValueState
	value string
}

// Time is already typed by the (future) adapter. No timestamp syntax, default
// timezone, infinity conversion, or database precision policy is defined here.
type configTimeState uint8

const (
	configTimeDecodeFailure configTimeState = iota
	configTimeNull
	configTimeFiniteZoned
	configTimeUnparseable
	configTimeUnzoned
	configTimePositiveInfinity
	configTimeNegativeInfinity
)

type configTimeFact struct {
	state configTimeState
	value time.Time
}

type configReadContext struct {
	userID     configIntFact
	permission configPermission
	t0         configTimeFact
}

type configStageState uint8

const (
	configStageIncomplete configStageState = iota
	configStageComplete
	configStageEmptySkip
	configStageFailed
)

type configStageKind uint8

const (
	configS0 configStageKind = iota + 1
	configS1
	configS2
	configS3
	configS4
	configS4b
)

// These are synthetic condition assertions, NOT trusted completeness proofs.
// Each stage carries its exact query domain (sets, not deduplicated row data).
// S0/S1: ids={U}; S2/S3: reachable role IDs; S4: edge permission IDs,
// codes={P}; S4b: ids empty, codes={P plus resolved reachable codes}.
type configReadStage struct {
	state                             configStageState
	kind                              configStageKind
	context                           *configReadContext
	ids                               []int64
	codes                             []string
	eof, scanned, iterated, closed    bool
	authoritative, visible            bool
	physical, nonNullKeys, exactBytes bool
}

type configBindingFact struct {
	id, userID, roleID         configIntFact
	scope, tenant, project, kb configTextFact
	expires                    configTimeFact
}

type configRoleFact struct{ id configIntFact }
type configEdgeFact struct{ id, roleID, permissionID configIntFact }
type configDirectoryFact struct {
	id   configIntFact
	code configTextFact
}

type configFacts struct {
	context                  *configReadContext
	s0, s1, s2, s3, s4, s4b  configReadStage
	bindings                 []configBindingFact
	roles                    []configRoleFact
	edges                    []configEdgeFact
	directory, codeDirectory []configDirectoryFact
}

// classifyConfigFacts has no I/O, clock read, mutation, or production consumer.
// ALLOW/DENY are tentative even when every supplied assertion is satisfied.
func classifyConfigFacts(f configFacts, p configPermission) configClassification {
	c := f.context
	if (p != configRead && p != configWrite) || c == nil || c.permission != p ||
		!configPositiveID(c.userID) || c.t0.state != configTimeFiniteZoned {
		return configIndeterminate
	}
	u := map[int64]bool{c.userID.value: true}
	if !configStageMatches(f.s0, c, configS0, u, nil, false) ||
		!configStageMatches(f.s1, c, configS1, u, nil, false) {
		return configIndeterminate
	}
	roleDomain := map[int64]bool{}
	bindingIDs := map[int64]bool{}
	for _, b := range f.bindings {
		if !configPositiveID(b.id) || bindingIDs[b.id.value] || !configPositiveID(b.userID) ||
			b.userID.value != c.userID.value || !configPositiveID(b.roleID) ||
			!configTextDecoded(b.scope) || !configTextDecoded(b.tenant) ||
			!configTextDecoded(b.project) || !configTextDecoded(b.kb) ||
			!configTimeDecoded(b.expires) {
			return configIndeterminate
		}
		bindingIDs[b.id.value] = true
		roleDomain[b.roleID.value] = true
	}
	if !configStageMatches(f.s2, c, configS2, roleDomain, nil, len(roleDomain) == 0) ||
		!configStageMatches(f.s3, c, configS3, roleDomain, nil, len(roleDomain) == 0) {
		return configIndeterminate
	}
	roles := map[int64]bool{}
	for _, r := range f.roles {
		if !configPositiveID(r.id) || roles[r.id.value] || !roleDomain[r.id.value] {
			return configIndeterminate
		}
		roles[r.id.value] = true
	}
	if len(roles) != len(roleDomain) {
		return configIndeterminate
	}
	edgeIDs := map[int64]bool{}
	edgeKeys := map[[2]int64]bool{}
	permissionDomain := map[int64]bool{}
	for _, e := range f.edges {
		key := [2]int64{e.roleID.value, e.permissionID.value}
		if !configPositiveID(e.id) || edgeIDs[e.id.value] || !configPositiveID(e.roleID) ||
			!roles[e.roleID.value] || !configPositiveID(e.permissionID) || edgeKeys[key] {
			return configIndeterminate
		}
		edgeIDs[e.id.value], edgeKeys[key] = true, true
		permissionDomain[e.permissionID.value] = true
	}
	if !configStageMatches(f.s4, c, configS4, permissionDomain, map[string]bool{string(p): true}, false) {
		return configIndeterminate
	}
	directory := map[int64]string{}
	codes := map[string]int64{}
	for _, d := range f.directory {
		if !configPositiveID(d.id) || !configCodeValid(d.code) {
			return configIndeterminate
		}
		code := d.code.value
		if _, exists := directory[d.id.value]; exists {
			return configIndeterminate
		}
		if _, exists := codes[code]; exists || (code != string(p) && !permissionDomain[d.id.value]) {
			return configIndeterminate
		}
		directory[d.id.value], codes[code] = code, d.id.value
	}
	if _, exists := codes[string(p)]; !exists {
		return configIndeterminate
	}
	for id := range permissionDomain {
		if _, exists := directory[id]; !exists {
			return configIndeterminate
		}
	}
	codeDomain := map[string]bool{string(p): true}
	for id := range permissionDomain {
		codeDomain[directory[id]] = true
	}
	if !configStageMatches(f.s4b, c, configS4b, nil, codeDomain, false) {
		return configIndeterminate
	}
	seenIDs := map[int64]bool{}
	seenCodes := map[string]bool{}
	for _, d := range f.codeDirectory {
		if !configPositiveID(d.id) || !configCodeValid(d.code) || seenIDs[d.id.value] ||
			seenCodes[d.code.value] || !codeDomain[d.code.value] || codes[d.code.value] != d.id.value {
			return configIndeterminate
		}
		seenIDs[d.id.value], seenCodes[d.code.value] = true, true
	}
	if len(seenCodes) != len(codeDomain) {
		return configIndeterminate
	}
	pRoles := map[int64]bool{}
	for _, e := range f.edges {
		if directory[e.permissionID.value] == string(p) {
			pRoles[e.roleID.value] = true
		}
	}
	// NULL and empty string coincide only in this P-specific logical key.
	type bindingKey struct {
		user, role                 int64
		scope, tenant, project, kb string
	}
	keys := map[bindingKey]bool{}
	allow := false
	for _, b := range f.bindings {
		if !pRoles[b.roleID.value] {
			continue // Structural and decoding checks above still apply.
		}
		key := bindingKey{b.userID.value, b.roleID.value, configKeyText(b.scope),
			configKeyText(b.tenant), configKeyText(b.project), configKeyText(b.kb)}
		if keys[key] || !configScopeValid(b) ||
			(b.expires.state != configTimeNull && b.expires.state != configTimeFiniteZoned) {
			return configIndeterminate
		}
		keys[key] = true
		if b.scope.value == "global" && (b.expires.state == configTimeNull || b.expires.value.After(c.t0.value)) {
			allow = true
		}
	}
	if allow {
		return configAllow
	}
	return configDeny
}

func configPositiveID(v configIntFact) bool   { return v.state == configValue && v.value > 0 }
func configTextDecoded(v configTextFact) bool { return v.state == configNull || v.state == configValue }
func configTimeDecoded(v configTimeFact) bool {
	return v.state >= configTimeNull && v.state <= configTimeNegativeInfinity
}
func configKeyText(v configTextFact) string {
	if v.state == configNull {
		return ""
	}
	return v.value
}

func configScopeValid(b configBindingFact) bool {
	if b.scope.state != configValue {
		return false
	}
	fields := [3]configTextFact{b.tenant, b.project, b.kb}
	required := -1
	switch b.scope.value {
	case "global":
	case "tenant":
		required = 0
	case "project":
		required = 1
	case "kb":
		required = 2
	default:
		return false
	}
	for i, field := range fields {
		value := configKeyText(field)
		if b.scope.value == "global" && value != "" {
			return false
		}
		if (i == required && value == "") || (value != "" && strings.TrimSpace(value) == "") {
			return false
		}
	}
	return true
}

func configCodeValid(v configTextFact) bool {
	if v.state != configValue || len(v.value) > 100 {
		return false
	}
	parts := strings.Split(v.value, ":")
	if len(parts) != 2 {
		return false
	}
	for _, part := range parts {
		if len(part) == 0 || part[0] < 'a' || part[0] > 'z' {
			return false
		}
		for i := 1; i < len(part); i++ {
			c := part[i]
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
				return false
			}
		}
	}
	return true
}

func configStageMatches(s configReadStage, c *configReadContext, kind configStageKind,
	ids map[int64]bool, codes map[string]bool, maySkip bool) bool {
	if s.context != c || s.kind != kind || !configIDDomain(s.ids, ids) || !configCodeDomain(s.codes, codes) {
		return false
	}
	if s.state == configStageEmptySkip {
		// Only S2/S3 have empty predecessor domains. Their predecessors were
		// validated before this call; their returned rows are checked separately.
		return maySkip && len(ids) == 0 && len(codes) == 0
	}
	return s.state == configStageComplete && s.eof && s.scanned && s.iterated && s.closed &&
		s.authoritative && s.visible && s.physical && s.nonNullKeys && s.exactBytes
}

func configIDDomain(actual []int64, expected map[int64]bool) bool {
	if len(actual) != len(expected) {
		return false
	}
	seen := map[int64]bool{}
	for _, id := range actual {
		if !expected[id] || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}
func configCodeDomain(actual []string, expected map[string]bool) bool {
	if len(actual) != len(expected) {
		return false
	}
	seen := map[string]bool{}
	for _, code := range actual {
		if !expected[code] || seen[code] {
			return false
		}
		seen[code] = true
	}
	return true
}
