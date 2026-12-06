package adminstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrOntologyProfileNotFound      = errors.New("ontology profile not found")
	ErrOntologyProfileConflict      = errors.New("ontology profile name or id already exists")
	ErrInvalidOntologyProfile       = errors.New("invalid ontology profile")
)

type OntologyProfileRecord struct {
	ProfileID    string    `json:"profile_id"`
	Name         string    `json:"name"`
	Version      string    `json:"version"`
	Description  string    `json:"description"`
	SchemaJSON   string    `json:"schema_json"`
	SchemaSHA256 string    `json:"schema_sha256"`
	IsBuiltin    bool      `json:"is_builtin"`
	CreatedBy    *int      `json:"created_by,omitempty"`
	UpdatedBy    *int      `json:"updated_by,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type CreateOntologyProfileInput struct {
	ProfileID   string
	Name        string
	Version     string
	Description string
	SchemaJSON  string
	IsBuiltin   bool
	ActorID     *int
}

type UpdateOntologyProfileInput struct {
	Name        *string
	Version     *string
	Description *string
	SchemaJSON  *string
	ActorID     *int
}

type BindOntologyProfileInput struct {
	KBID                 string
	ProfileID            string
	KBKind               string
	SourceKBIDs          []string
	ExtractionPolicyJSON string
	ChunkingProfileJSON  string
	ActorID              *int
}

var forbiddenOntologyClassNames = map[string]struct{}{
	"entity":  {},
	"node":    {},
	"thing":   {},
	"object":  {},
	"item":    {},
	"unknown": {},
}

var compoundClassSeparators = []string{"与", "和", "及", "/", "&", "、"}

func ValidateAtomicOntologySchema(rawSchema string) (string, string, error) {
	trimmed := strings.TrimSpace(rawSchema)
	if trimmed == "" {
		return "", "", fmt.Errorf("%w: schema_json is required", ErrInvalidOntologyProfile)
	}
	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return "", "", fmt.Errorf("%w: schema_json must be a JSON object: %v", ErrInvalidOntologyProfile, err)
	}

	rawTypes, ok := obj["entity_types"].([]interface{})
	if !ok {
		rawTypes, ok = obj["object_types"].([]interface{})
	}
	if !ok || len(rawTypes) == 0 {
		return "", "", fmt.Errorf("%w: ontology must declare non-empty entity_types", ErrInvalidOntologyProfile)
	}

	allowedSet := make(map[string]struct{}, len(rawTypes))
	for _, entry := range rawTypes {
		var etype string
		switch v := entry.(type) {
		case string:
			etype = strings.TrimSpace(v)
		case map[string]interface{}:
			if s, ok := v["name"].(string); ok {
				etype = strings.TrimSpace(s)
			} else if s, ok := v["type"].(string); ok {
				etype = strings.TrimSpace(s)
			}
		}
		if etype == "" {
			return "", "", fmt.Errorf("%w: entity_types contains blank entry", ErrInvalidOntologyProfile)
		}
		if _, banned := forbiddenOntologyClassNames[strings.ToLower(etype)]; banned {
			return "", "", fmt.Errorf("%w: entity_type %q is forbidden in formal typed ontology", ErrInvalidOntologyProfile, etype)
		}
		for _, sep := range compoundClassSeparators {
			if strings.Contains(etype, sep) {
				return "", "", fmt.Errorf("%w: compound entity_type %q violates atomic naming rule", ErrInvalidOntologyProfile, etype)
			}
		}
		if _, dup := allowedSet[etype]; dup {
			return "", "", fmt.Errorf("%w: duplicate entity_type %q", ErrInvalidOntologyProfile, etype)
		}
		allowedSet[etype] = struct{}{}
	}

	var rawPreds map[string]interface{}
	if p, ok := obj["predicate_rules"].(map[string]interface{}); ok {
		rawPreds = p
	} else if p, ok := obj["predicates"].(map[string]interface{}); ok {
		rawPreds = p
	} else if specs, ok := obj["predicate_specs"].([]interface{}); ok {
		rawPreds = make(map[string]interface{}, len(specs))
		for _, item := range specs {
			m, ok := item.(map[string]interface{})
			if !ok {
				return "", "", fmt.Errorf("%w: predicate_specs entries must be JSON objects", ErrInvalidOntologyProfile)
			}
			pName, _ := m["predicate"].(string)
			pName = strings.TrimSpace(pName)
			if pName == "" {
				return "", "", fmt.Errorf("%w: predicate_specs entry missing predicate name", ErrInvalidOntologyProfile)
			}
			rawPreds[pName] = m
		}
	}
	for predName, rawRule := range rawPreds {
		pName := strings.TrimSpace(predName)
		if pName == "" {
			return "", "", fmt.Errorf("%w: predicate_rules contains blank predicate", ErrInvalidOntologyProfile)
		}
		if rawRule == nil {
			continue
		}
		ruleMap, ok := rawRule.(map[string]interface{})
		if !ok {
			return "", "", fmt.Errorf("%w: predicate %q rule must be null or object", ErrInvalidOntologyProfile, pName)
		}
		if sameType, _ := ruleMap["same_type"].(bool); sameType {
			continue
		}
		validateSide := func(rawSide interface{}, sideName string) error {
			arr, ok := rawSide.([]interface{})
			if !ok || len(arr) == 0 {
				return fmt.Errorf("%w: predicate %q %s must be non-empty list", ErrInvalidOntologyProfile, pName, sideName)
			}
			for _, item := range arr {
				s := strings.TrimSpace(fmt.Sprint(item))
				if _, exists := allowedSet[s]; !exists {
					return fmt.Errorf("%w: predicate %q references unknown %s entity_type %q", ErrInvalidOntologyProfile, pName, sideName, s)
				}
			}
			return nil
		}
		subjRaw := ruleMap["subject_types"]
		if subjRaw == nil {
			subjRaw = ruleMap["subjects"]
		}
		if subjRaw == nil {
			subjRaw = ruleMap["source_types"]
		}
		objRaw := ruleMap["object_types"]
		if objRaw == nil {
			objRaw = ruleMap["objects"]
		}
		if objRaw == nil {
			objRaw = ruleMap["target_types"]
		}
		if err := validateSide(subjRaw, "subject_types"); err != nil {
			return "", "", err
		}
		if err := validateSide(objRaw, "object_types"); err != nil {
			return "", "", err
		}
	}

	canonicalBytes, err := json.Marshal(obj)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256(canonicalBytes)
	return string(canonicalBytes), hex.EncodeToString(sum[:]), nil
}

func (c *Client) ListOntologyProfiles(ctx context.Context) ([]OntologyProfileRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	rows, err := c.db.QueryContext(ctx, `
		SELECT profile_id, name, version, description, schema_json, schema_sha256,
		       is_builtin, created_by, updated_by, created_at, updated_at
		FROM kb_ontology_profiles
		WHERE deleted_at IS NULL
		ORDER BY is_builtin DESC, created_at ASC, profile_id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list ontology profiles failed: %w", err)
	}
	defer rows.Close()

	var items []OntologyProfileRecord
	for rows.Next() {
		var rec OntologyProfileRecord
		var createdBy, updatedBy sql.NullInt64
		if scanErr := rows.Scan(
			&rec.ProfileID, &rec.Name, &rec.Version, &rec.Description,
			&rec.SchemaJSON, &rec.SchemaSHA256, &rec.IsBuiltin,
			&createdBy, &updatedBy, &rec.CreatedAt, &rec.UpdatedAt,
		); scanErr != nil {
			return nil, fmt.Errorf("scan ontology profile failed: %w", scanErr)
		}
		if createdBy.Valid {
			v := int(createdBy.Int64)
			rec.CreatedBy = &v
		}
		if updatedBy.Valid {
			v := int(updatedBy.Int64)
			rec.UpdatedBy = &v
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (c *Client) GetOntologyProfile(ctx context.Context, profileID string) (OntologyProfileRecord, error) {
	if c == nil || c.db == nil {
		return OntologyProfileRecord{}, errors.New("admin store is not initialized")
	}
	pid := strings.TrimSpace(profileID)
	if pid == "" {
		return OntologyProfileRecord{}, ErrOntologyProfileNotFound
	}
	var rec OntologyProfileRecord
	var createdBy, updatedBy sql.NullInt64
	err := c.db.QueryRowContext(ctx, `
		SELECT profile_id, name, version, description, schema_json, schema_sha256,
		       is_builtin, created_by, updated_by, created_at, updated_at
		FROM kb_ontology_profiles
		WHERE profile_id = $1 AND deleted_at IS NULL
	`, pid).Scan(
		&rec.ProfileID, &rec.Name, &rec.Version, &rec.Description,
		&rec.SchemaJSON, &rec.SchemaSHA256, &rec.IsBuiltin,
		&createdBy, &updatedBy, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return OntologyProfileRecord{}, ErrOntologyProfileNotFound
	}
	if err != nil {
		return OntologyProfileRecord{}, fmt.Errorf("get ontology profile failed: %w", err)
	}
	if createdBy.Valid {
		v := int(createdBy.Int64)
		rec.CreatedBy = &v
	}
	if updatedBy.Valid {
		v := int(updatedBy.Int64)
		rec.UpdatedBy = &v
	}
	return rec, nil
}

func (c *Client) CreateOntologyProfile(ctx context.Context, input CreateOntologyProfileInput) (OntologyProfileRecord, error) {
	if c == nil || c.db == nil {
		return OntologyProfileRecord{}, errors.New("admin store is not initialized")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return OntologyProfileRecord{}, fmt.Errorf("%w: name is required", ErrInvalidOntologyProfile)
	}
	canonicalJSON, sha, err := ValidateAtomicOntologySchema(input.SchemaJSON)
	if err != nil {
		return OntologyProfileRecord{}, err
	}
	pid := strings.TrimSpace(input.ProfileID)
	if pid == "" {
		pid = generateScopedUID("onto")
	}
	version := strings.TrimSpace(input.Version)
	if version == "" {
		version = "1.0"
	}
	now := time.Now().UTC()
	var actorArg interface{}
	if input.ActorID != nil {
		actorArg = *input.ActorID
	}

	_, err = c.db.ExecContext(ctx, `
		INSERT INTO kb_ontology_profiles (
			profile_id, name, version, description, schema_json, schema_sha256,
			is_builtin, created_by, updated_by, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8, $9, $9)
	`, pid, name, version, strings.TrimSpace(input.Description), canonicalJSON, sha, input.IsBuiltin, actorArg, now)
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "duplicate") || strings.Contains(lower, "unique") {
			return OntologyProfileRecord{}, ErrOntologyProfileConflict
		}
		return OntologyProfileRecord{}, fmt.Errorf("create ontology profile failed: %w", err)
	}
	return c.GetOntologyProfile(ctx, pid)
}

func (c *Client) UpdateOntologyProfile(ctx context.Context, profileID string, input UpdateOntologyProfileInput) (OntologyProfileRecord, error) {
	if c == nil || c.db == nil {
		return OntologyProfileRecord{}, errors.New("admin store is not initialized")
	}
	cur, err := c.GetOntologyProfile(ctx, profileID)
	if err != nil {
		return OntologyProfileRecord{}, err
	}
	if input.Name != nil {
		trimmed := strings.TrimSpace(*input.Name)
		if trimmed == "" {
			return OntologyProfileRecord{}, fmt.Errorf("%w: name cannot be blank", ErrInvalidOntologyProfile)
		}
		cur.Name = trimmed
	}
	if input.Version != nil {
		trimmed := strings.TrimSpace(*input.Version)
		if trimmed != "" {
			cur.Version = trimmed
		}
	}
	if input.Description != nil {
		cur.Description = strings.TrimSpace(*input.Description)
	}
	if input.SchemaJSON != nil {
		canonicalJSON, sha, valErr := ValidateAtomicOntologySchema(*input.SchemaJSON)
		if valErr != nil {
			return OntologyProfileRecord{}, valErr
		}
		cur.SchemaJSON = canonicalJSON
		cur.SchemaSHA256 = sha
	}
	var actorArg interface{}
	if input.ActorID != nil {
		actorArg = *input.ActorID
	}
	now := time.Now().UTC()
	_, err = c.db.ExecContext(ctx, `
		UPDATE kb_ontology_profiles
		SET name = $1, version = $2, description = $3, schema_json = $4, schema_sha256 = $5,
		    updated_by = $6, updated_at = $7
		WHERE profile_id = $8 AND deleted_at IS NULL
	`, cur.Name, cur.Version, cur.Description, cur.SchemaJSON, cur.SchemaSHA256, actorArg, now, cur.ProfileID)
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "duplicate") || strings.Contains(lower, "unique") {
			return OntologyProfileRecord{}, ErrOntologyProfileConflict
		}
		return OntologyProfileRecord{}, fmt.Errorf("update ontology profile failed: %w", err)
	}
	return c.GetOntologyProfile(ctx, cur.ProfileID)
}

func (c *Client) SoftDeleteOntologyProfile(ctx context.Context, profileID string) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	res, err := c.db.ExecContext(ctx, `
		UPDATE kb_ontology_profiles SET deleted_at = $1, updated_at = $1
		WHERE profile_id = $2 AND deleted_at IS NULL
	`, time.Now().UTC(), strings.TrimSpace(profileID))
	if err != nil {
		return fmt.Errorf("delete ontology profile failed: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrOntologyProfileNotFound
	}
	return nil
}

func (c *Client) BindOntologyProfileToKB(ctx context.Context, input BindOntologyProfileInput) (KnowledgeBaseItem, error) {
	if c == nil || c.db == nil {
		return KnowledgeBaseItem{}, errors.New("admin store is not initialized")
	}
	if _, err := c.GetOntologyProfile(ctx, input.ProfileID); err != nil {
		return KnowledgeBaseItem{}, err
	}
	kbID := strings.TrimSpace(strings.ToLower(input.KBID))
	if kbID == "" {
		return KnowledgeBaseItem{}, ErrKBNotFound
	}
	kbKind := strings.TrimSpace(strings.ToLower(input.KBKind))
	if kbKind == "" {
		kbKind = "standard"
	}
	if kbKind != "standard" && kbKind != "federation_bridge" {
		return KnowledgeBaseItem{}, fmt.Errorf("%w: kb_kind must be standard or federation_bridge", ErrInvalidOntologyProfile)
	}
	sourceJSONBytes, _ := json.Marshal(input.SourceKBIDs)
	if input.SourceKBIDs == nil {
		sourceJSONBytes = []byte("[]")
	}
	extPolicy := strings.TrimSpace(input.ExtractionPolicyJSON)
	if extPolicy == "" {
		extPolicy = "{}"
	}
	chunkProf := strings.TrimSpace(input.ChunkingProfileJSON)
	if chunkProf == "" {
		chunkProf = "{}"
	}

	res, err := c.db.ExecContext(ctx, `
		UPDATE knowledge_bases
		SET ontology_profile_id = $1,
		    kb_kind = $2,
		    source_kb_ids = $3,
		    extraction_policy_json = $4,
		    chunking_profile_json = $5,
		    updated_at = $6
		WHERE id = $7
	`, strings.TrimSpace(input.ProfileID), kbKind, string(sourceJSONBytes), extPolicy, chunkProf, time.Now().UTC(), kbID)
	if err != nil {
		return KnowledgeBaseItem{}, fmt.Errorf("bind ontology profile failed: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return KnowledgeBaseItem{}, ErrKBNotFound
	}
	return c.GetKnowledgeBase(ctx, kbID)
}
