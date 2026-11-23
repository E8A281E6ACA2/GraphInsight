"""Structured logging with deterministic secret and prompt/answer redaction."""
import logging
import json
from datetime import datetime
from typing import Any, Dict, Optional, List
from logging.handlers import RotatingFileHandler
from pathlib import Path

from .redaction import REDACTED_VALUE, redact_structure, redact_text


class LogConfig:
    """Logger configuration."""

    def __init__(
        self,
        level: str = "INFO",
        format_type: str = "json",
        output: str = "both",
        log_dir: str = "logs",
        log_file: str = "app.log",
        max_bytes: int = 10 * 1024 * 1024,
        backup_count: int = 5,
        sensitive_fields: Optional[List[str]] = None
    ):
        self.level = level
        self.format_type = format_type
        self.output = output
        self.log_dir = log_dir
        self.log_file = log_file
        self.max_bytes = max_bytes
        self.backup_count = backup_count
        self.sensitive_fields = sensitive_fields or [
            "password", "token", "api_key", "secret", "authorization"
        ]


class SensitiveDataFilter:
    """Recursive redaction filter (no partial prefix/suffix leakage)."""

    def __init__(self, sensitive_fields: List[str]):
        self.sensitive_fields = [field.lower() for field in sensitive_fields]

    def mask_value(self, value: str) -> str:
        if not value:
            return value
        return REDACTED_VALUE

    def filter_text(self, value: str) -> str:
        return redact_text(value) or ""

    def filter_dict(self, data: Dict[str, Any]) -> Dict[str, Any]:
        if not isinstance(data, dict):
            return redact_structure(data)
        filtered: Dict[str, Any] = {}
        for key, value in data.items():
            key_lower = str(key).lower()
            is_custom_sensitive = any(sensitive in key_lower for sensitive in self.sensitive_fields)
            if is_custom_sensitive and isinstance(value, str):
                filtered[key] = REDACTED_VALUE
            else:
                filtered[key] = redact_structure(value, key_hint=str(key))
        return filtered


class JSONFormatter(logging.Formatter):
    """JSON log formatter with full message, context, and exception scrubbing."""

    def __init__(self, sensitive_filter: SensitiveDataFilter):
        super().__init__()
        self.sensitive_filter = sensitive_filter

    def format(self, record: logging.LogRecord) -> str:
        log_data: Dict[str, Any] = {
            "timestamp": datetime.utcnow().strftime("%Y-%m-%dT%H:%M:%S.%fZ"),
            "level": record.levelname,
            "module": record.module,
            "function": record.funcName,
            "line": record.lineno,
            "message": self.sensitive_filter.filter_text(record.getMessage()),
        }
        if hasattr(record, "context"):
            log_data["context"] = self.sensitive_filter.filter_dict(record.context)
        if record.exc_info:
            log_data["exception"] = self.sensitive_filter.filter_text(
                self.formatException(record.exc_info)
            )
        if hasattr(record, "trace_id"):
            log_data["trace_id"] = redact_text(str(record.trace_id), structural=True)
        return json.dumps(log_data, ensure_ascii=False, default=str)


class TextFormatter(logging.Formatter):
    """Text log formatter with full secret/prompt scrubbing."""

    def __init__(self, sensitive_filter: Optional[SensitiveDataFilter] = None):
        super().__init__(
            fmt="%(asctime)s - %(name)s - %(levelname)s - %(message)s",
            datefmt="%Y-%m-%d %H:%M:%S"
        )
        self.sensitive_filter = sensitive_filter or SensitiveDataFilter(
            ["password", "token", "api_key", "secret", "authorization"]
        )

    def format(self, record: logging.LogRecord) -> str:
        return self.sensitive_filter.filter_text(super().format(record))


class StructuredLogger:
    """Singleton structured logger."""

    _instance = None
    _initialized = False

    def __new__(cls, config: Optional[LogConfig] = None):
        if cls._instance is None:
            cls._instance = super().__new__(cls)
        return cls._instance

    def __init__(self, config: Optional[LogConfig] = None):
        if self._initialized:
            return
        self.config = config or LogConfig()
        self.sensitive_filter = SensitiveDataFilter(self.config.sensitive_fields)
        self.logger = logging.getLogger("graphinsight")
        self.logger.setLevel(getattr(logging, self.config.level.upper()))
        self.logger.handlers.clear()
        self._setup_handlers()
        self._initialized = True

    def _setup_handlers(self):
        if self.config.output in ["file", "both"]:
            self._add_file_handler()
        if self.config.output in ["console", "both"]:
            self._add_console_handler()

    def _add_file_handler(self):
        log_dir = Path(self.config.log_dir)
        log_dir.mkdir(parents=True, exist_ok=True)
        log_path = log_dir / self.config.log_file
        file_handler = RotatingFileHandler(
            filename=str(log_path),
            maxBytes=self.config.max_bytes,
            backupCount=self.config.backup_count,
            encoding="utf-8"
        )
        formatter = (
            JSONFormatter(self.sensitive_filter)
            if self.config.format_type == "json"
            else TextFormatter(self.sensitive_filter)
        )
        file_handler.setFormatter(formatter)
        self.logger.addHandler(file_handler)

    def _add_console_handler(self):
        console_handler = logging.StreamHandler()
        console_handler.setFormatter(TextFormatter(self.sensitive_filter))
        self.logger.addHandler(console_handler)

    def _log(
        self,
        level: int,
        message: str,
        context: Optional[Dict[str, Any]] = None,
        trace_id: Optional[str] = None,
        exc_info: bool = False
    ):
        extra: Dict[str, Any] = {}
        if context is not None:
            extra["context"] = self.sensitive_filter.filter_dict(context)
        if trace_id:
            extra["trace_id"] = redact_text(str(trace_id), structural=True)
        self.logger.log(level, self.sensitive_filter.filter_text(message), extra=extra, exc_info=exc_info)

    def debug(self, message: str, context: Optional[Dict[str, Any]] = None, trace_id: Optional[str] = None):
        self._log(logging.DEBUG, message, context, trace_id)

    def info(self, message: str, context: Optional[Dict[str, Any]] = None, trace_id: Optional[str] = None):
        self._log(logging.INFO, message, context, trace_id)

    def warning(self, message: str, context: Optional[Dict[str, Any]] = None, trace_id: Optional[str] = None):
        self._log(logging.WARNING, message, context, trace_id)

    def error(
        self,
        message: str,
        context: Optional[Dict[str, Any]] = None,
        trace_id: Optional[str] = None,
        exc_info: bool = False
    ):
        self._log(logging.ERROR, message, context, trace_id, exc_info)

    def critical(
        self,
        message: str,
        context: Optional[Dict[str, Any]] = None,
        trace_id: Optional[str] = None,
        exc_info: bool = False
    ):
        self._log(logging.CRITICAL, message, context, trace_id, exc_info)


_logger_instance: Optional[StructuredLogger] = None


def get_logger(config: Optional[LogConfig] = None) -> StructuredLogger:
    global _logger_instance
    if _logger_instance is None:
        _logger_instance = StructuredLogger(config)
    return _logger_instance


def init_logger(config: Optional[LogConfig] = None):
    global _logger_instance
    _logger_instance = StructuredLogger(config)
    return _logger_instance


logger = get_logger()
