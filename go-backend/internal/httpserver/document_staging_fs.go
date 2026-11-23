package httpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/scope"
)

const (
	documentsStagingDirName        = ".staging"
	documentStagingPayloadFileName = "payload.bin"
	documentStagingManifestFile    = "manifest.json"
	DocumentStagingGracePeriodDefault = 5 * time.Minute
	maxDocumentReadBytes           = int64(64 << 20)
)

var (
	errDocumentTooLarge       = errors.New("document exceeds maximum allowed size")
	errDocumentIntegrityError = errors.New("document content integrity check failed")
)

// StagingManifest 是 .staging/<staging_id>/manifest.json 的无密钥运维清单（F-L01-01）。
// 严禁包含原始 Idempotency-Key、token、密码或宿主机绝对路径。
type StagingManifest struct {
	StagingID            string `json:"staging_id"`
	KBID                 string `json:"kb_id"`
	TenantID             string `json:"tenant_id"`
	ProjectID            string `json:"project_id"`
	PrincipalID          *int   `json:"principal_id,omitempty"`
	IdempotencyKeySHA256 string `json:"idempotency_key_sha256"`
	RequestFingerprint   string `json:"request_fingerprint"`
	OriginalName         string `json:"original_name"`
	Size                 int64  `json:"size"`
	SHA256               string `json:"sha256"`
	CreatedAtUnix        int64  `json:"created_at_unix"`
}

type StagedUploadArtifact struct {
	Manifest      StagingManifest
	StagingDir    string
	PayloadPath   string
	ManifestPath  string
	StagedRelPath string
}

type ReconcileReport struct {
	Scanned          int
	SkippedBound     int
	SkippedActive    int
	CollectedOrphans []string
	CollectedStaged  []string
}

func CanonicalUploadRequestFingerprint(kbID string, sanitizedFilename string, payloadSHA256 string) string {
	raw := strings.TrimSpace(kbID) + "|" + strings.TrimSpace(sanitizedFilename) + "|" + strings.ToLower(strings.TrimSpace(payloadSHA256))
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func HashOptionalStringSHA256(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:])
}

// WriteStagedUploadFile 将上传流原子写入 <kb_doc_root>/.staging/<staging_id>/{payload.bin,manifest.json}。
// 若写入或清单生成失败，在返回错误前自动清理半成品目录；若成功后发生 DB 不可用，由调用方保留暂存目录以便灾后发现。
func WriteStagedUploadFile(
	kbRoot string,
	kb adminstore.KnowledgeBaseItem,
	sanitizedFilename string,
	principalID *int,
	idempotencyKey string,
	src io.Reader,
) (StagedUploadArtifact, error) {
	if strings.TrimSpace(kbRoot) == "" || strings.TrimSpace(sanitizedFilename) == "" || src == nil {
		return StagedUploadArtifact{}, errors.New("invalid staged upload arguments")
	}

	stagingID := scope.NewUUID()
	stagingBase := filepath.Join(kbRoot, documentsStagingDirName)
	stagingDir := filepath.Join(stagingBase, stagingID)
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return StagedUploadArtifact{}, fmt.Errorf("create staging dir failed: %w", err)
	}

	cleanupOnFailure := true
	defer func() {
		if cleanupOnFailure {
			_ = os.RemoveAll(stagingDir)
		}
	}()

	payloadTmp := filepath.Join(stagingDir, documentStagingPayloadFileName+".tmp")
	payloadPath := filepath.Join(stagingDir, documentStagingPayloadFileName)

	tmpFile, err := os.OpenFile(payloadTmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return StagedUploadArtifact{}, fmt.Errorf("open staging payload tmp failed: %w", err)
	}
	hasher := sha256.New()
	limited := io.LimitReader(src, maxDocumentReadBytes+1)
	written, copyErr := io.Copy(tmpFile, io.TeeReader(limited, hasher))
	syncErr := error(nil)
	if copyErr == nil {
		syncErr = tmpFile.Sync()
	}
	closeErr := tmpFile.Close()
	if copyErr != nil {
		return StagedUploadArtifact{}, fmt.Errorf("write staging payload failed: %w", copyErr)
	}
	if syncErr != nil {
		return StagedUploadArtifact{}, fmt.Errorf("sync staging payload failed: %w", syncErr)
	}
	if closeErr != nil {
		return StagedUploadArtifact{}, fmt.Errorf("close staging payload failed: %w", closeErr)
	}
	if written > maxDocumentReadBytes {
		return StagedUploadArtifact{}, errDocumentTooLarge
	}

	if err := os.Rename(payloadTmp, payloadPath); err != nil {
		return StagedUploadArtifact{}, fmt.Errorf("finalize staging payload failed: %w", err)
	}
	info, err := os.Stat(payloadPath)
	if err != nil {
		return StagedUploadArtifact{}, fmt.Errorf("stat staging payload failed: %w", err)
	}
	shaHex := hex.EncodeToString(hasher.Sum(nil))

	manifest := StagingManifest{
		StagingID:            stagingID,
		KBID:                 kb.ID,
		TenantID:             kb.TenantID,
		ProjectID:            kb.ProjectID,
		PrincipalID:          principalID,
		IdempotencyKeySHA256: HashOptionalStringSHA256(idempotencyKey),
		RequestFingerprint:   CanonicalUploadRequestFingerprint(kb.ID, sanitizedFilename, shaHex),
		OriginalName:         sanitizedFilename,
		Size:                 info.Size(),
		SHA256:               shaHex,
		CreatedAtUnix:        time.Now().Unix(),
	}
	rawManifest, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return StagedUploadArtifact{}, fmt.Errorf("marshal staging manifest failed: %w", err)
	}
	manifestTmp := filepath.Join(stagingDir, documentStagingManifestFile+".tmp")
	manifestPath := filepath.Join(stagingDir, documentStagingManifestFile)
	mf, err := os.OpenFile(manifestTmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return StagedUploadArtifact{}, fmt.Errorf("open staging manifest tmp failed: %w", err)
	}
	_, mfWriteErr := mf.Write(rawManifest)
	mfSyncErr := error(nil)
	if mfWriteErr == nil {
		mfSyncErr = mf.Sync()
	}
	mfCloseErr := mf.Close()
	if mfWriteErr != nil {
		return StagedUploadArtifact{}, fmt.Errorf("write staging manifest failed: %w", mfWriteErr)
	}
	if mfSyncErr != nil {
		return StagedUploadArtifact{}, fmt.Errorf("sync staging manifest failed: %w", mfSyncErr)
	}
	if mfCloseErr != nil {
		return StagedUploadArtifact{}, fmt.Errorf("close staging manifest failed: %w", mfCloseErr)
	}
	if err := os.Rename(manifestTmp, manifestPath); err != nil {
		return StagedUploadArtifact{}, fmt.Errorf("finalize staging manifest failed: %w", err)
	}

	cleanupOnFailure = false
	stagedRelPath := documentsStagingDirName + "/" + stagingID + "/" + documentStagingPayloadFileName
	return StagedUploadArtifact{
		Manifest:      manifest,
		StagingDir:    stagingDir,
		PayloadPath:   payloadPath,
		ManifestPath:  manifestPath,
		StagedRelPath: stagedRelPath,
	}, nil
}

// ScanStagingManifests 仅基于本地文件系统扫描 <kb_doc_root>/.staging/*/manifest.json（不依赖 PostgreSQL 存活）。
func ScanStagingManifests(cfg config.Config, kb adminstore.KnowledgeBaseItem) ([]StagingManifest, error) {
	kbRoot, scopeErr := kbDocumentStorageRoot(cfg, kb)
	if scopeErr != nil {
		return nil, errors.New(scopeErr.Message)
	}
	stagingBase := filepath.Join(kbRoot, documentsStagingDirName)
	entries, err := os.ReadDir(stagingBase)
	if err != nil {
		if os.IsNotExist(err) {
			return []StagingManifest{}, nil
		}
		return nil, err
	}
	manifests := make([]StagingManifest, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dirName := strings.TrimSpace(entry.Name())
		if dirName == "" || dirName == "." || dirName == ".." || strings.ContainsAny(dirName, `/\`) {
			continue
		}
		manifestPath := filepath.Join(stagingBase, dirName, documentStagingManifestFile)
		raw, readErr := os.ReadFile(manifestPath)
		if readErr != nil {
			continue
		}
		var m StagingManifest
		if unmarshalErr := json.Unmarshal(raw, &m); unmarshalErr != nil {
			continue
		}
		if strings.TrimSpace(m.StagingID) != dirName || strings.TrimSpace(m.KBID) != kb.ID {
			continue
		}
		manifests = append(manifests, m)
	}
	sort.Slice(manifests, func(i, j int) bool {
		if manifests[i].CreatedAtUnix == manifests[j].CreatedAtUnix {
			return manifests[i].StagingID < manifests[j].StagingID
		}
		return manifests[i].CreatedAtUnix < manifests[j].CreatedAtUnix
	})
	return manifests, nil
}

// ReconcileStagedOrphans 生产入口：未指定或 <=0 的 gracePeriod 自动规范为 DocumentStagingGracePeriodDefault (5m)。
// 对任何 DB 连通/查询错误严格 fail-closed（0 删除）。
func ReconcileStagedOrphans(
	ctx context.Context,
	cfg config.Config,
	kb adminstore.KnowledgeBaseItem,
	store adminDocumentLifecycleStore,
	cleanerOwner string,
	gracePeriod time.Duration,
	now time.Time,
) (ReconcileReport, error) {
	if gracePeriod <= 0 {
		gracePeriod = DocumentStagingGracePeriodDefault
	}
	return reconcileStagedOrphans(ctx, cfg, kb, store, cleanerOwner, gracePeriod, now)
}

// ReconcileStagedOrphansForTest 允许显式传入 gracePeriod=0 用于单元/集成测试，仍严格 fail-closed。
func ReconcileStagedOrphansForTest(
	ctx context.Context,
	cfg config.Config,
	kb adminstore.KnowledgeBaseItem,
	store adminDocumentLifecycleStore,
	cleanerOwner string,
	gracePeriod time.Duration,
	now time.Time,
) (ReconcileReport, error) {
	if gracePeriod < 0 {
		gracePeriod = 0
	}
	return reconcileStagedOrphans(ctx, cfg, kb, store, cleanerOwner, gracePeriod, now)
}

func reconcileStagedOrphans(
	ctx context.Context,
	cfg config.Config,
	kb adminstore.KnowledgeBaseItem,
	store adminDocumentLifecycleStore,
	cleanerOwner string,
	gracePeriod time.Duration,
	now time.Time,
) (ReconcileReport, error) {
	var report ReconcileReport
	if store == nil {
		return report, errors.New("reconcile fail-closed: lifecycle store unavailable")
	}
	cleanerOwner = strings.TrimSpace(cleanerOwner)
	if cleanerOwner == "" {
		cleanerOwner = "orphan-reconciler"
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	kbRoot, scopeErr := kbDocumentStorageRoot(cfg, kb)
	if scopeErr != nil {
		return report, errors.New(scopeErr.Message)
	}
	manifests, err := ScanStagingManifests(cfg, kb)
	if err != nil {
		return report, err
	}
	report.Scanned = len(manifests)
	cutoff := now.Add(-gracePeriod)

	for _, m := range manifests {
		stagingDir := filepath.Join(kbRoot, documentsStagingDirName, m.StagingID)
		row, getErr := store.GetDocumentStaging(ctx, m.StagingID)
		if getErr != nil && !errors.Is(getErr, adminstore.ErrStagingNotFound) {
			return report, fmt.Errorf("reconcile aborted on store error (0 further deletions): %w", getErr)
		}
		if errors.Is(getErr, adminstore.ErrStagingNotFound) {
			if m.CreatedAtUnix <= 0 || now.Unix()-m.CreatedAtUnix < int64(gracePeriod.Seconds()) {
				report.SkippedActive++
				continue
			}
			// ADV-6A-02: 仅二次核查 document_upload_stagings 中 staging_id 是否已提交为 bound/staged，
			// 绝不以 sha256 去查询 knowledge_base_documents（重复内容失败留下的孤儿同样需要回收）。
			recheckRow, recheckErr := store.GetDocumentStaging(ctx, m.StagingID)
			if recheckErr != nil && !errors.Is(recheckErr, adminstore.ErrStagingNotFound) {
				return report, fmt.Errorf("reconcile aborted on recheck store error: %w", recheckErr)
			}
			if recheckErr == nil {
				if recheckRow.State == adminstore.StagingStateBound || recheckRow.BoundDocID != nil {
					report.SkippedBound++
					continue
				}
				report.SkippedActive++
				continue
			}
			if rmErr := os.RemoveAll(stagingDir); rmErr != nil {
				return report, rmErr
			}
			report.CollectedOrphans = append(report.CollectedOrphans, m.StagingID)
			continue
		}

		if row.KBID != kb.ID {
			continue
		}
		if row.State == adminstore.StagingStateBound || row.BoundDocID != nil {
			report.SkippedBound++
			continue
		}
		if row.State == adminstore.StagingStateCollectible || row.State == adminstore.StagingStateCollected {
			continue
		}
		eligible := row.State == adminstore.StagingStateAbandoned ||
			(row.State == adminstore.StagingStateStaged && !row.CreatedAt.After(cutoff))
		if !eligible {
			report.SkippedActive++
			continue
		}

		claimed, ok, claimErr := store.ClaimStagingForCollection(ctx, m.StagingID, kb.ID, cleanerOwner, cutoff)
		if claimErr != nil {
			return report, fmt.Errorf("reconcile aborted on claim error: %w", claimErr)
		}
		if !ok {
			report.SkippedBound++
			continue
		}
		if rmErr := os.RemoveAll(stagingDir); rmErr != nil {
			return report, rmErr
		}
		if compErr := store.CompleteStagingCollection(ctx, m.StagingID, claimed.StateEpoch); compErr != nil {
			return report, compErr
		}
		report.CollectedStaged = append(report.CollectedStaged, m.StagingID)
	}
	return report, nil
}

// materializeExclusiveDocumentFile 以排他方式（os.Link / O_CREATE|O_EXCL）将已校验字节
// 落盘到 <kbRoot>/<finalRelative>，绝不静默覆盖既有活跃文档（BLOCKER-6A-02）。
func materializeExclusiveDocumentFile(
	kbRoot string,
	sourcePath string,
	baseRelative string,
	expectedSize int64,
	expectedSHA256 string,
	tempPrefix string,
) (string, string, error) {
	if err := validateRelativeSegments(baseRelative); err != nil {
		return "", "", err
	}
	srcFile, err := os.Open(sourcePath)
	if err != nil {
		return "", "", err
	}
	defer srcFile.Close()

	tempPath := filepath.Join(kbRoot, tempPrefix+scope.NewUUID()+".tmp")
	defer func() {
		_ = os.Remove(tempPath)
	}()

	tmpFile, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", "", err
	}
	hasher := sha256.New()
	actualSize, copyErr := io.Copy(tmpFile, io.TeeReader(srcFile, hasher))
	syncErr := error(nil)
	if copyErr == nil {
		syncErr = tmpFile.Sync()
	}
	closeErr := tmpFile.Close()
	if copyErr != nil {
		return "", "", copyErr
	}
	if syncErr != nil {
		return "", "", syncErr
	}
	if closeErr != nil {
		return "", "", closeErr
	}

	actualSHA := hex.EncodeToString(hasher.Sum(nil))
	if actualSize != expectedSize {
		return "", "", errDocumentIntegrityError
	}
	if trimmed := strings.TrimSpace(expectedSHA256); trimmed != "" && !strings.EqualFold(actualSHA, trimmed) {
		return "", "", errDocumentIntegrityError
	}

	// 确认目标子目录存在
	firstTarget := filepath.Join(kbRoot, filepath.FromSlash(baseRelative))
	if err := os.MkdirAll(filepath.Dir(firstTarget), 0o755); err != nil {
		return "", "", err
	}

	stamp := time.Now().Unix()
	tryLinkOrExclusive := func(candidateRel string) (string, string, bool, error) {
		candidatePath := filepath.Join(kbRoot, filepath.FromSlash(candidateRel))
		linkErr := os.Link(tempPath, candidatePath)
		if linkErr == nil {
			return candidateRel, candidatePath, true, nil
		}
		if errors.Is(linkErr, os.ErrExist) {
			return "", "", false, nil
		}
		// Fallback on filesystems without hard-link support: O_CREATE|O_EXCL copy.
		f, openErr := os.OpenFile(candidatePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(openErr, os.ErrExist) {
			return "", "", false, nil
		}
		if openErr != nil {
			return "", "", false, openErr
		}
		srcReopen, rErr := os.Open(tempPath)
		if rErr != nil {
			_ = f.Close()
			_ = os.Remove(candidatePath)
			return "", "", false, rErr
		}
		_, cErr := io.Copy(f, srcReopen)
		_ = srcReopen.Close()
		sErr := error(nil)
		if cErr == nil {
			sErr = f.Sync()
		}
		clErr := f.Close()
		if cErr != nil || sErr != nil || clErr != nil {
			_ = os.Remove(candidatePath)
			if cErr != nil {
				return "", "", false, cErr
			}
			if sErr != nil {
				return "", "", false, sErr
			}
			return "", "", false, clErr
		}
		return candidateRel, candidatePath, true, nil
	}

	if rel, full, created, err := tryLinkOrExclusive(baseRelative); err != nil {
		return "", "", err
	} else if created {
		return rel, full, nil
	}

	stamped := renameRelativeWithStamp(baseRelative, stamp)
	if rel, full, created, err := tryLinkOrExclusive(stamped); err != nil {
		return "", "", err
	} else if created {
		return rel, full, nil
	}

	for idx := 1; idx <= 10_000; idx++ {
		indexed := renameRelativeWithStampIndex(baseRelative, stamp, idx)
		if rel, full, created, err := tryLinkOrExclusive(indexed); err != nil {
			return "", "", err
		} else if created {
			return rel, full, nil
		}
	}
	return "", "", errors.New("exhausted exclusive document filename candidates")
}

func renameRelativeWithStamp(relPath string, stamp int64) string {
	dir := filepath.Dir(filepath.FromSlash(relPath))
	base := filepath.Base(filepath.FromSlash(relPath))
	renamed := renameDocumentWithStamp(base, stamp)
	if dir == "." || dir == "" {
		return renamed
	}
	return filepath.ToSlash(filepath.Join(dir, renamed))
}

func renameRelativeWithStampIndex(relPath string, stamp int64, idx int) string {
	dir := filepath.Dir(filepath.FromSlash(relPath))
	base := filepath.Base(filepath.FromSlash(relPath))
	renamed := renameDocumentWithStampIndex(base, stamp, idx)
	if dir == "." || dir == "" {
		return renamed
	}
	return filepath.ToSlash(filepath.Join(dir, renamed))
}

// readVerifiedDocumentBytes 在发送任何 HTTP 响应头或正文前完成有界读取、大小与 SHA-256 校验（ADV-6A-03）。
func readVerifiedDocumentBytes(kbRoot string, filePath string, expectedSize int64, expectedSHA256 string) ([]byte, string, error) {
	if expectedSize < 0 || expectedSize > maxDocumentReadBytes {
		return nil, "", errDocumentIntegrityError
	}
	info, err := os.Lstat(filePath)
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, "", errDocumentIntegrityError
	}
	resolvedRoot, rErr := filepath.EvalSymlinks(kbRoot)
	resolvedTarget, tErr := filepath.EvalSymlinks(filePath)
	if rErr != nil || tErr != nil {
		return nil, "", errDocumentIntegrityError
	}
	rel, relErr := filepath.Rel(resolvedRoot, resolvedTarget)
	if relErr != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, "", errDocumentIntegrityError
	}
	if info.Size() > maxDocumentReadBytes || info.Size() != expectedSize {
		return nil, "", errDocumentIntegrityError
	}

	f, err := os.Open(resolvedTarget)
	if err != nil {
		return nil, "", errDocumentIntegrityError
	}
	defer f.Close()

	var buf bytes.Buffer
	if expectedSize > 0 {
		buf.Grow(int(expectedSize))
	}
	hasher := sha256.New()
	n, copyErr := io.Copy(&buf, io.TeeReader(io.LimitReader(f, maxDocumentReadBytes+1), hasher))
	if copyErr != nil || n > maxDocumentReadBytes || n != expectedSize {
		return nil, "", errDocumentIntegrityError
	}
	actualSHA := hex.EncodeToString(hasher.Sum(nil))
	if trimmed := strings.TrimSpace(expectedSHA256); trimmed != "" && !strings.EqualFold(actualSHA, trimmed) {
		return nil, "", errDocumentIntegrityError
	}
	return buf.Bytes(), actualSHA, nil
}

func safeDocumentDownloadFilename(name string) string {
	trimmed := strings.TrimSpace(name)
	var b strings.Builder
	for _, r := range trimmed {
		switch r {
		case '"', '\\', '/', '\r', '\n', ';':
			b.WriteByte('_')
		default:
			if r < 0x20 || r == 0x7f {
				continue
			}
			b.WriteRune(r)
		}
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "document"
	}
	return cleaned
}

func safeDocumentContentType(mimeTypePtr *string, filename string) string {
	candidate := ""
	if mimeTypePtr != nil {
		candidate = strings.TrimSpace(*mimeTypePtr)
	}
	if candidate == "" {
		ext := strings.ToLower(filepath.Ext(filename))
		switch ext {
		case ".txt", ".md", ".markdown", ".log":
			candidate = "text/plain; charset=utf-8"
		case ".csv":
			candidate = "text/csv; charset=utf-8"
		case ".json":
			candidate = "application/json; charset=utf-8"
		case ".pdf":
			candidate = "application/pdf"
		case ".docx":
			candidate = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
		}
	}
	lower := strings.ToLower(candidate)
	if candidate == "" || strings.Contains(lower, "html") || strings.Contains(lower, "svg") || strings.Contains(lower, "javascript") {
		return "application/octet-stream"
	}
	return candidate
}

func writeDocumentVersionHeader(version int) string {
	if version < 1 {
		version = 1
	}
	return strconv.Itoa(version)
}
