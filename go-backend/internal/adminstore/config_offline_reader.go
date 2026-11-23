package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// This deliberately unexported, unwired reader records conditional interface
// observations only. No operation here establishes a trusted database proof.
type configReaderState uint8

const (
	configReaderStarting configReaderState = iota
	configReaderPaused
	configReaderReading
	configReaderFinished
	configReaderRejected
	configReaderFailed
	configReaderAborted
)

type configReaderResult uint8

const (
	configReaderUnavailable configReaderResult = iota
	configReaderIdentityRejected
	configReaderTentativeReadObservation
)

type configReaderDiagnostic struct {
	stage    configStageKind
	category string
}
type configReadObservation struct {
	facts             configFacts
	commitAckObserved bool
}

// A private pointer wrapper supplies comparable session identity even when the
// caller's valid Context has a slice/map-bearing dynamic value. Its embedded
// original context is forwarded unchanged to database/sql.
type configReaderContext struct{ context.Context }

type configReaderSession struct {
	state configReaderState
	ctx   context.Context
	tx    *sql.Tx
	// Immutable ownership associations, checked before using the session. Cleanup
	// always targets ownedTx, never an accidentally substituted transaction.
	ownedCtx          *configReaderContext
	ownedTx           *sql.Tx
	readContext       *configReadContext
	subject           string
	facts             configFacts
	diagnostics       []configReaderDiagnostic
	rollbackAttempted bool
}

const configIdentitySQL = "SELECT id,is_active,statement_timestamp() AS t0 FROM admin_users WHERE email=$1 OR username=$1"
const configBindingsSQL = "SELECT id,user_id,role_id,scope_type,tenant_id,project_id,kb_id,expires_at FROM admin_user_role_bindings WHERE user_id=$1"

func beginConfigOfflineIdentity(ctx context.Context, db *sql.DB, subject string, p configPermission) (*configReaderSession, configReaderResult) {
	owner := &configReaderContext{Context: ctx}
	s := &configReaderSession{state: configReaderStarting, ctx: owner, ownedCtx: owner, subject: subject}
	if ctx == nil || db == nil || (p != configRead && p != configWrite) {
		s.fail(configS0, "input")
		return s, configReaderUnavailable
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		s.fail(configS0, "begin")
		return s, configReaderUnavailable
	}
	s.tx, s.ownedTx = tx, tx
	c := &configReadContext{permission: p}
	s.readContext, c.userID = c, configIntFact{}
	s.facts.context = c
	st := &s.facts.s0
	*st = configReadStage{kind: configS0, context: c}
	var users []struct {
		id     configIntFact
		active bool
		t0     configTimeFact
	}
	ok := s.readStage(st, configIdentitySQL, []any{subject}, []string{"id", "is_active", "t0"}, []string{"int", "bool", "time"}, func(r *sql.Rows) error {
		var id configIntScanner
		var active configBoolScanner
		var t0 configTimeScanner
		if err := r.Scan(&id, &active, &t0); err != nil {
			return err
		}
		if !configPositiveID(id.fact) || t0.fact.state != configTimeFiniteZoned {
			return errors.New("identity")
		}
		users = append(users, struct {
			id     configIntFact
			active bool
			t0     configTimeFact
		}{id.fact, active.value, t0.fact})
		return nil
	})
	if !ok {
		s.fail(configS0, "identity_read")
		return s, configReaderUnavailable
	}
	if len(users) > 1 {
		s.fail(configS0, "identity_cardinality")
		return s, configReaderUnavailable
	}
	if len(users) == 0 || !users[0].active {
		s.state = configReaderRejected
		s.rollback()
		s.facts = configFacts{}
		return s, configReaderIdentityRejected
	}
	c.userID, c.t0 = users[0].id, users[0].t0
	st.ids = []int64{c.userID.value}
	s.state = configReaderPaused
	return s, configReaderTentativeReadObservation // only a paused handle, no facts output
}

func (s *configReaderSession) note(k configStageKind, category string) {
	s.diagnostics = append(s.diagnostics, configReaderDiagnostic{k, category})
}
func (s *configReaderSession) rollback() {
	if s.rollbackAttempted || s.ownedTx == nil {
		return
	}
	s.rollbackAttempted = true
	if err := s.ownedTx.Rollback(); err != nil {
		category := "rollback"
		if errors.Is(err, sql.ErrTxDone) {
			category = "rollback_tx_done"
		}
		s.note(0, category)
	}
}
func (s *configReaderSession) fail(k configStageKind, category string) {
	s.note(k, category)
	s.state = configReaderFailed
	s.rollback()
	s.facts = configFacts{}
}

// abort is synchronous single-owner cleanup, not a concurrent cancellation API.
func (s *configReaderSession) abort() {
	if s == nil {
		return
	}
	if s.state == configReaderReading {
		s.note(0, "invalid_lifecycle")
		return
	}
	if s.state != configReaderPaused && s.state != configReaderStarting {
		return
	}
	s.state = configReaderAborted
	s.rollback()
	s.facts = configFacts{}
}
func (s *configReaderSession) cancelled() bool {
	return s.ctx == nil || s.ctx.Err() != nil
}
func (s *configReaderSession) readRelations() (configReaderResult, *configReadObservation) {
	if s == nil {
		return configReaderUnavailable, nil
	}
	if s.state != configReaderPaused {
		s.note(0, "invalid_lifecycle")
		return configReaderUnavailable, nil
	}
	if s.ctx == nil || s.ownedCtx == nil || s.ctx != s.ownedCtx || s.tx == nil || s.tx != s.ownedTx || s.readContext == nil || s.facts.context != s.readContext {
		s.fail(0, "invalid_lifecycle")
		return configReaderUnavailable, nil
	}
	if s.cancelled() {
		s.fail(0, "cancelled")
		return configReaderUnavailable, nil
	}
	s.state = configReaderReading
	if !s.relations() {
		s.fail(0, "relations")
		return configReaderUnavailable, nil
	}
	if s.cancelled() {
		s.fail(0, "cancelled")
		return configReaderUnavailable, nil
	}
	if err := s.tx.Commit(); err != nil {
		s.fail(0, "commit_unavailable")
		return configReaderUnavailable, nil
	}
	s.state = configReaderFinished
	o := &configReadObservation{facts: s.facts, commitAckObserved: true}
	s.facts = configFacts{} // never replay facts on subsequent calls
	return configReaderTentativeReadObservation, o
}

// readStage consumes precisely one result set, including tail errors, before
// explicit Close. The driver/stdlib may automatically close at EOF. Diagnostics
// are categories, never SQL values or driver error text (which can contain data).
func (s *configReaderSession) readStage(st *configReadStage, query string, args []any, columns, kinds []string, scan func(*sql.Rows) error) bool {
	st.state = configStageFailed
	if s.cancelled() {
		s.note(st.kind, "cancelled")
		return false
	}
	rows, err := s.tx.QueryContext(s.ownedCtx.Context, query, args...)
	if err != nil {
		s.note(st.kind, "query")
		return false
	}
	good := true
	cols, err := rows.Columns()
	if err != nil || len(cols) != len(columns) {
		good = false
		s.note(st.kind, "columns")
	}
	if good {
		for i, col := range cols {
			if col != columns[i] {
				good = false
				s.note(st.kind, "columns")
				break
			}
		}
	}
	if good {
		types, e := rows.ColumnTypes()
		if e != nil || len(types) != len(kinds) {
			good = false
			s.note(st.kind, "column_types")
		} else {
			for i, t := range types {
				if !configReaderTypeAllowed(kinds[i], t.DatabaseTypeName()) {
					good = false
					s.note(st.kind, "column_types")
					break
				}
			}
		}
	}
	if good {
		for {
			if s.cancelled() {
				good = false
				s.note(st.kind, "cancelled")
				break
			}
			if !rows.Next() {
				st.eof = true
				break
			}
			if err := scan(rows); err != nil {
				good = false
				s.note(st.kind, "scan")
				break
			}
			if s.cancelled() {
				good = false
				s.note(st.kind, "cancelled")
				break
			}
		}
	}
	if err := rows.Err(); err != nil {
		good = false
		s.note(st.kind, "iterate")
	}
	if good {
		if rows.NextResultSet() {
			good = false
			s.note(st.kind, "extra_result_set")
		}
		if err := rows.Err(); err != nil {
			good = false
			s.note(st.kind, "result_set_tail")
		}
	}
	if err := rows.Close(); err != nil {
		good = false
		s.note(st.kind, "close")
	}
	st.closed = true
	if err := rows.Err(); err != nil {
		good = false
		s.note(st.kind, "rows_tail")
	}
	if s.cancelled() {
		good = false
		s.note(st.kind, "cancelled")
	}
	if good {
		st.state = configStageComplete
		st.scanned = true
		st.iterated = true
	}
	return good
}
func configReaderTypeAllowed(kind, name string) bool {
	switch kind {
	case "int":
		return name == "INT2" || name == "INT4" || name == "INT8"
	case "bool":
		return name == "BOOL"
	case "text":
		return name == "TEXT" || name == "VARCHAR"
	case "time":
		return name == "TIMESTAMPTZ"
	}
	return false
}

type configIntScanner struct{ fact configIntFact }

func (v *configIntScanner) Scan(src any) error {
	v.fact = configIntFact{}
	switch x := src.(type) {
	case nil:
		v.fact.state = configNull
	case int64:
		v.fact = configIntFact{configValue, x}
	default:
		return errors.New("integer_decode")
	}
	return nil
}

type configBoolScanner struct{ value bool }

func (v *configBoolScanner) Scan(src any) error {
	x, ok := src.(bool)
	if !ok {
		return errors.New("boolean_decode")
	}
	v.value = x
	return nil
}

type configTextScanner struct{ fact configTextFact }

func (v *configTextScanner) Scan(src any) error {
	v.fact = configTextFact{}
	var text string
	switch x := src.(type) {
	case nil:
		v.fact.state = configNull
		return nil
	case string:
		text = x
	case []byte:
		text = string(x)
	default:
		return errors.New("text_decode")
	}
	if !utf8.ValidString(text) {
		return errors.New("text_encoding")
	}
	v.fact = configTextFact{configValue, text}
	return nil
}

type configTimeScanner struct{ fact configTimeFact }

func (v *configTimeScanner) Scan(src any) error {
	v.fact = configTimeFact{}
	switch x := src.(type) {
	case nil:
		v.fact.state = configTimeNull
	case time.Time:
		v.fact = configTimeFact{configTimeFiniteZoned, x.Round(0)}
	case string:
		switch x {
		case "infinity":
			v.fact.state = configTimePositiveInfinity
		case "-infinity":
			v.fact.state = configTimeNegativeInfinity
		default:
			return errors.New("time_decode")
		}
	default:
		return errors.New("time_decode")
	}
	return nil
}

func configReaderIDs(set map[int64]bool) []int64 {
	ids := make([]int64, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}
func configReaderSlots(n, offset int, code bool) string {
	slots := make([]string, n)
	for i := range slots {
		slots[i] = fmt.Sprintf("$%d", i+offset)
		if code {
			slots[i] = "convert_to(" + slots[i] + "::text,'UTF8')"
		}
	}
	return strings.Join(slots, ",")
}
func configReaderIDArgs(ids []int64) []any {
	a := make([]any, len(ids))
	for i, id := range ids {
		a[i] = id
	}
	return a
}
func (s *configReaderSession) stage(k configStageKind, ids []int64, codes []string) configReadStage {
	return configReadStage{kind: k, context: s.readContext, ids: ids, codes: codes}
}
func (s *configReaderSession) relations() bool {
	f := &s.facts
	u := s.readContext.userID.value
	p := string(s.readContext.permission)
	f.s1 = s.stage(configS1, []int64{u}, nil)
	if !s.readStage(&f.s1, configBindingsSQL, []any{u}, []string{"id", "user_id", "role_id", "scope_type", "tenant_id", "project_id", "kb_id", "expires_at"}, []string{"int", "int", "int", "text", "text", "text", "text", "time"}, func(r *sql.Rows) error {
		var id, user, role configIntScanner
		var scope, tenant, project, kb configTextScanner
		var expiry configTimeScanner
		if err := r.Scan(&id, &user, &role, &scope, &tenant, &project, &kb, &expiry); err != nil {
			return err
		}
		f.bindings = append(f.bindings, configBindingFact{id.fact, user.fact, role.fact, scope.fact, tenant.fact, project.fact, kb.fact, expiry.fact})
		return nil
	}) {
		return false
	}
	roleSet := map[int64]bool{}
	bindingIDs := map[int64]bool{}
	for _, b := range f.bindings {
		if !configPositiveID(b.id) || bindingIDs[b.id.value] || !configPositiveID(b.userID) || b.userID.value != u || !configPositiveID(b.roleID) {
			s.note(configS1, "binding_structure")
			return false
		}
		bindingIDs[b.id.value] = true
		roleSet[b.roleID.value] = true
	}
	ids := configReaderIDs(roleSet)
	f.s2 = s.stage(configS2, ids, nil)
	f.s3 = s.stage(configS3, append([]int64(nil), ids...), nil)
	if len(ids) == 0 {
		f.s2.state = configStageEmptySkip
		f.s3.state = configStageEmptySkip
	} else {
		args := configReaderIDArgs(ids)
		slots := configReaderSlots(len(ids), 1, false)
		if !s.readStage(&f.s2, "SELECT id FROM admin_roles WHERE id IN ("+slots+")", args, []string{"id"}, []string{"int"}, func(r *sql.Rows) error {
			var id configIntScanner
			if err := r.Scan(&id); err != nil {
				return err
			}
			f.roles = append(f.roles, configRoleFact{id.fact})
			return nil
		}) {
			return false
		}
		roles := map[int64]bool{}
		for _, r := range f.roles {
			if !configPositiveID(r.id) || roles[r.id.value] || !roleSet[r.id.value] {
				s.note(configS2, "role_structure")
				return false
			}
			roles[r.id.value] = true
		}
		if len(roles) != len(roleSet) {
			s.note(configS2, "role_missing")
			return false
		}
		if !s.readStage(&f.s3, "SELECT id,role_id,permission_id FROM admin_role_permissions WHERE role_id IN ("+slots+")", args, []string{"id", "role_id", "permission_id"}, []string{"int", "int", "int"}, func(r *sql.Rows) error {
			var id, role, permission configIntScanner
			if err := r.Scan(&id, &role, &permission); err != nil {
				return err
			}
			f.edges = append(f.edges, configEdgeFact{id.fact, role.fact, permission.fact})
			return nil
		}) {
			return false
		}
	}
	edgeIDs := map[int64]bool{}
	edgeKeys := map[[2]int64]bool{}
	permissions := map[int64]bool{}
	for _, e := range f.edges {
		key := [2]int64{e.roleID.value, e.permissionID.value}
		if !configPositiveID(e.id) || edgeIDs[e.id.value] || !configPositiveID(e.roleID) || !roleSet[e.roleID.value] || !configPositiveID(e.permissionID) || edgeKeys[key] {
			s.note(configS3, "edge_structure")
			return false
		}
		edgeIDs[e.id.value] = true
		edgeKeys[key] = true
		permissions[e.permissionID.value] = true
	}
	permissionIDs := configReaderIDs(permissions)
	f.s4 = s.stage(configS4, permissionIDs, []string{p})
	query := "SELECT id,code FROM admin_permissions WHERE convert_to(code,'UTF8')=convert_to($1::text,'UTF8')"
	args := []any{p}
	args = append(args, configReaderIDArgs(permissionIDs)...)
	if len(permissionIDs) > 0 {
		query += " OR id IN (" + configReaderSlots(len(permissionIDs), 2, false) + ")"
	}
	if !s.readDirectory(&f.s4, query, args, &f.directory) {
		return false
	}
	directory := map[int64]string{}
	codeIDs := map[string]int64{}
	for _, d := range f.directory {
		if !configPositiveID(d.id) || !configCodeValid(d.code) {
			s.note(configS4, "directory_decode")
			return false
		}
		code := d.code.value
		if _, ok := directory[d.id.value]; ok {
			s.note(configS4, "directory_duplicate")
			return false
		}
		if _, ok := codeIDs[code]; ok {
			s.note(configS4, "code_duplicate")
			return false
		}
		if code != p && !permissions[d.id.value] {
			s.note(configS4, "directory_domain")
			return false
		}
		directory[d.id.value] = code
		codeIDs[code] = d.id.value
	}
	if _, ok := codeIDs[p]; !ok {
		s.note(configS4, "target_missing")
		return false
	}
	codeSet := map[string]bool{p: true}
	for id := range permissions {
		code, ok := directory[id]
		if !ok {
			s.note(configS4, "permission_missing")
			return false
		}
		codeSet[code] = true
	}
	codes := make([]string, 0, len(codeSet))
	for code := range codeSet {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	f.s4b = s.stage(configS4b, nil, codes)
	args = make([]any, len(codes))
	for i, code := range codes {
		args[i] = code
	}
	if !s.readDirectory(&f.s4b, "SELECT id,code FROM admin_permissions WHERE convert_to(code,'UTF8') IN ("+configReaderSlots(len(codes), 1, true)+")", args, &f.codeDirectory) {
		return false
	}
	seenIDs := map[int64]bool{}
	seenCodes := map[string]bool{}
	for _, d := range f.codeDirectory {
		if !configPositiveID(d.id) || !configCodeValid(d.code) || seenIDs[d.id.value] || seenCodes[d.code.value] || !codeSet[d.code.value] || codeIDs[d.code.value] != d.id.value {
			s.note(configS4b, "code_structure")
			return false
		}
		seenIDs[d.id.value] = true
		seenCodes[d.code.value] = true
	}
	if len(seenCodes) != len(codeSet) {
		s.note(configS4b, "code_missing")
		return false
	}
	// The same P-only semantic boundary as the frozen classifier; no synthetic
	// completeness flags are manufactured to obtain a classification here.
	pRoles := map[int64]bool{}
	for _, e := range f.edges {
		if directory[e.permissionID.value] == p {
			pRoles[e.roleID.value] = true
		}
	}
	keys := map[struct {
		user, role                 int64
		scope, tenant, project, kb string
	}]bool{}
	for _, b := range f.bindings {
		if !pRoles[b.roleID.value] {
			continue
		}
		key := struct {
			user, role                 int64
			scope, tenant, project, kb string
		}{b.userID.value, b.roleID.value, configKeyText(b.scope), configKeyText(b.tenant), configKeyText(b.project), configKeyText(b.kb)}
		if keys[key] || !configScopeValid(b) || (b.expires.state != configTimeNull && b.expires.state != configTimeFiniteZoned) {
			s.note(configS1, "binding_semantics")
			return false
		}
		keys[key] = true
	}
	return true
}
func (s *configReaderSession) readDirectory(st *configReadStage, query string, args []any, out *[]configDirectoryFact) bool {
	return s.readStage(st, query, args, []string{"id", "code"}, []string{"int", "text"}, func(r *sql.Rows) error {
		var id configIntScanner
		var code configTextScanner
		if err := r.Scan(&id, &code); err != nil {
			return err
		}
		*out = append(*out, configDirectoryFact{id.fact, code.fact})
		return nil
	})
}
