"""
多媒体文件服务与 MediaAsset 160x160 缩略图缓存
"""
import hashlib
import json
import os
from pathlib import Path
import shutil
from typing import Any, Dict, List, Mapping, Optional, Sequence, Tuple
from fastapi.responses import FileResponse
from fastapi import HTTPException
from sqlalchemy import text
from config import get_settings

try:
    from PIL import Image
except Exception:  # pragma: no cover - optional runtime dependency fallback
    Image = None

settings = get_settings()


class MediaService:
    """多媒体文件服务类"""
    
    def __init__(self):
        self.media_dir = os.path.join(
            os.path.dirname(os.path.dirname(__file__)),
            settings.media_storage_path
        )
        os.makedirs(self.media_dir, exist_ok=True)
    
    def get_file_path(self, filename: str) -> str:
        """
        获取文件完整路径
        
        Args:
            filename: 文件名
        
        Returns:
            文件完整路径
        """
        return os.path.join(self.media_dir, filename)
    
    def file_exists(self, filename: str) -> bool:
        """
        检查文件是否存在
        
        Args:
            filename: 文件名
        
        Returns:
            文件是否存在
        """
        file_path = self.get_file_path(filename)
        return os.path.isfile(file_path)
    
    def get_content_type(self, filename: str) -> str:
        """
        根据文件扩展名获取 Content-Type
        
        Args:
            filename: 文件名
        
        Returns:
            Content-Type
        """
        ext = filename.lower().split('.')[-1]
        
        content_types = {
            # 图片
            'jpg': 'image/jpeg',
            'jpeg': 'image/jpeg',
            'png': 'image/png',
            'gif': 'image/gif',
            'webp': 'image/webp',
            'svg': 'image/svg+xml',
            
            # 视频
            'mp4': 'video/mp4',
            'webm': 'video/webm',
            'ogg': 'video/ogg',
            'avi': 'video/x-msvideo',
            'mov': 'video/quicktime',
            
            # 音频
            'mp3': 'audio/mpeg',
            'wav': 'audio/wav',
            'ogg': 'audio/ogg',
            'flac': 'audio/flac',
            'm4a': 'audio/mp4',
            
            # 文档
            'pdf': 'application/pdf',
            'doc': 'application/msword',
            'docx': 'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
        }
        
        return content_types.get(ext, 'application/octet-stream')
    
    def serve_file(self, filename: str) -> FileResponse:
        """
        提供文件服务
        
        Args:
            filename: 文件名
        
        Returns:
            FileResponse
        
        Raises:
            HTTPException: 文件不存在时抛出
        """
        if not self.file_exists(filename):
            raise HTTPException(
                status_code=404,
                detail={
                    "error": "File not found",
                    "code": "FILE_NOT_FOUND",
                    "message": f"Media file '{filename}' does not exist"
                }
            )
        
        file_path = self.get_file_path(filename)
        content_type = self.get_content_type(filename)
        
        return FileResponse(
            path=file_path,
            media_type=content_type,
            filename=filename
        )

    def ensure_thumbnail(
        self,
        source_path: str | Path,
        thumb_rel_path: str,
        *,
        size: Tuple[int, int] = (160, 160),
    ) -> Tuple[str, Optional[int], Optional[int]]:
        """Read-only thumbnail generator with 160x160 cache under <media_dir>/thumbs/."""
        src = Path(source_path)
        if not src.is_file():
            raise FileNotFoundError(f"media source not found: {src}")
        clean_rel = str(thumb_rel_path or "").lstrip("/")
        if ".." in Path(clean_rel).parts:
            raise PermissionError(f"invalid thumb_rel_path: {thumb_rel_path}")
        dest = Path(self.media_dir) / clean_rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        orig_w: Optional[int] = None
        orig_h: Optional[int] = None
        if dest.exists() and dest.stat().st_size > 0:
            if Image is not None:
                try:
                    with Image.open(src) as im:
                        orig_w, orig_h = im.size
                except Exception:
                    pass
            return clean_rel, orig_w, orig_h

        if Image is not None:
            try:
                with Image.open(src) as im:
                    orig_w, orig_h = im.size
                    thumb = im.copy()
                    if thumb.mode not in ("RGB", "RGBA"):
                        thumb = thumb.convert("RGB")
                    thumb.thumbnail(size)
                    fmt = "WEBP" if dest.suffix.lower() == ".webp" else "JPEG"
                    if fmt == "JPEG" and thumb.mode == "RGBA":
                        thumb = thumb.convert("RGB")
                    thumb.save(dest, format=fmt, quality=82)
                    return clean_rel, orig_w, orig_h
            except Exception:
                pass
        shutil.copy2(src, dest)
        return clean_rel, orig_w, orig_h

    def register_readonly_media_file(
        self,
        source_path: str | Path,
        *,
        kb_id: str,
        doc_id: str,
        work_id: str = "",
        media_kind: str = "image",
        page_idx: Optional[int] = None,
        pdf_page_number: Optional[int] = None,
        bbox: Optional[Sequence[Any]] = None,
        caption: str = "",
        adjacent_context: str = "",
    ) -> Dict[str, Any]:
        """Copy read-only image asset into media storage and generate 160x160 thumbnail cache."""
        src = Path(source_path)
        if not src.is_file():
            raise FileNotFoundError(f"media source not found: {src}")
        h = hashlib.sha256()
        with src.open("rb") as fh:
            for block in iter(lambda: fh.read(1024 * 1024), b""):
                h.update(block)
        file_sha = h.hexdigest()
        ext = src.suffix.lower() or ".jpg"
        safe_kb = "".join(ch if ch.isalnum() or ch in ("_", "-") else "_" for ch in str(kb_id or "kb"))[:48]
        storage_rel = f"assets/{safe_kb}/{file_sha[:24]}{ext}"
        dest = Path(self.media_dir) / storage_rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        if not dest.exists():
            shutil.copy2(src, dest)

        thumb_ext = ".webp" if Image is not None else ext
        thumb_rel, width, height = self.ensure_thumbnail(src, f"thumbs/{safe_kb}/{file_sha[:24]}_160{thumb_ext}")
        mid_mat = f"{kb_id}|{doc_id}|{page_idx}|{file_sha}"
        media_id = hashlib.sha256(mid_mat.encode("utf-8")).hexdigest()[:32]
        return {
            "media_id": media_id,
            "kb_id": kb_id,
            "doc_id": doc_id,
            "work_id": work_id,
            "media_kind": media_kind,
            "storage_key": storage_rel,
            "thumbnail_key": thumb_rel,
            "sha256": file_sha,
            "mime_type": self.get_content_type(src.name),
            "width": width,
            "height": height,
            "page_idx": page_idx,
            "pdf_page_number": pdf_page_number,
            "bbox_json": json.dumps(list(bbox or []), ensure_ascii=False),
            "caption": str(caption or ""),
            "adjacent_context": str(adjacent_context or ""),
        }


def persist_media_assets_to_pg(
    target_engine,
    *,
    assets: Sequence[Mapping[str, Any]],
    links: Sequence[Mapping[str, Any]],
) -> Dict[str, int]:
    """Idempotently persist MediaAsset & Entity-Media link rows to PG/SQLite."""
    up_assets = 0
    up_links = 0
    dialect = str(target_engine.dialect.name or "").lower()
    with target_engine.begin() as conn:
        for a in assets:
            params = {
                "media_id": str(a["media_id"]),
                "kb_id": str(a["kb_id"]),
                "doc_id": a.get("doc_id"),
                "work_id": a.get("work_id"),
                "media_kind": str(a.get("media_kind") or "image"),
                "storage_key": str(a["storage_key"]),
                "thumbnail_key": a.get("thumbnail_key"),
                "sha256": a.get("sha256"),
                "mime_type": a.get("mime_type"),
                "width": a.get("width"),
                "height": a.get("height"),
                "page_idx": a.get("page_idx"),
                "pdf_page_number": a.get("pdf_page_number"),
                "bbox_json": str(a.get("bbox_json") or "[]"),
                "caption": str(a.get("caption") or ""),
                "adjacent_context": str(a.get("adjacent_context") or ""),
            }
            if dialect == "postgresql":
                conn.execute(
                    text(
                        """
                        INSERT INTO kb_media_assets (
                            media_id, kb_id, doc_id, work_id, media_kind, storage_key, thumbnail_key,
                            sha256, mime_type, width, height, page_idx, pdf_page_number, bbox_json, caption, adjacent_context
                        ) VALUES (
                            :media_id, :kb_id, :doc_id, :work_id, :media_kind, :storage_key, :thumbnail_key,
                            :sha256, :mime_type, :width, :height, :page_idx, :pdf_page_number, :bbox_json, :caption, :adjacent_context
                        )
                        ON CONFLICT (media_id) DO UPDATE SET
                            thumbnail_key = EXCLUDED.thumbnail_key,
                            caption = EXCLUDED.caption
                        """
                    ),
                    params,
                )
            else:
                conn.execute(
                    text(
                        """
                        INSERT OR REPLACE INTO kb_media_assets (
                            media_id, kb_id, doc_id, work_id, media_kind, storage_key, thumbnail_key,
                            sha256, mime_type, width, height, page_idx, pdf_page_number, bbox_json, caption, adjacent_context
                        ) VALUES (
                            :media_id, :kb_id, :doc_id, :work_id, :media_kind, :storage_key, :thumbnail_key,
                            :sha256, :mime_type, :width, :height, :page_idx, :pdf_page_number, :bbox_json, :caption, :adjacent_context
                        )
                        """
                    ),
                    params,
                )
            up_assets += 1

        for l in links:
            lparams = {
                "link_id": str(l["link_id"]),
                "kb_id": str(l["kb_id"]),
                "entity_key": str(l["entity_key"]),
                "media_id": str(l["media_id"]),
                "role": str(l.get("role") or "illustration"),
                "bbox_json": str(l.get("bbox_json") or "[]"),
                "basis": str(l.get("basis") or "caption_match"),
                "confidence": l.get("confidence"),
                "review_status": str(l.get("review_status") or "auto_verified"),
            }
            if dialect == "postgresql":
                conn.execute(
                    text(
                        """
                        INSERT INTO kb_entity_media_links (
                            link_id, kb_id, entity_key, media_id, role, bbox_json, basis, confidence, review_status
                        ) VALUES (
                            :link_id, :kb_id, :entity_key, :media_id, :role, :bbox_json, :basis, :confidence, :review_status
                        )
                        ON CONFLICT (link_id) DO UPDATE SET
                            confidence = EXCLUDED.confidence,
                            basis = EXCLUDED.basis
                        """
                    ),
                    lparams,
                )
            else:
                conn.execute(
                    text(
                        """
                        INSERT OR REPLACE INTO kb_entity_media_links (
                            link_id, kb_id, entity_key, media_id, role, bbox_json, basis, confidence, review_status
                        ) VALUES (
                            :link_id, :kb_id, :entity_key, :media_id, :role, :bbox_json, :basis, :confidence, :review_status
                        )
                        """
                    ),
                    lparams,
                )
            up_links += 1
    return {"assets": up_assets, "links": up_links}


# 全局媒体服务实例
_media_service: Optional[MediaService] = None


def get_media_service() -> MediaService:
    """获取媒体服务单例"""
    global _media_service
    if _media_service is None:
        _media_service = MediaService()
    return _media_service
