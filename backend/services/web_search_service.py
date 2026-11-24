"""Pluggable SSRF-guarded Web Search Service (GI-WO-120.03)."""
from __future__ import annotations

import html
import ipaddress
import re
import socket
from dataclasses import dataclass
from typing import Any, Callable, Dict, List, Optional
from urllib.parse import quote_plus, urlparse

import httpx


ALLOWED_SEARCH_PROVIDERS = ("duckduckgo", "searxng", "tavily", "bing")
MAX_TIMEOUT_SECONDS = 10.0
MAX_RESULTS_CAP = 10

_CGNAT_NET = ipaddress.ip_network("100.64.0.0/10")
_IMDS_V6_NET = ipaddress.ip_network("fd00:ec2::254/128")
_ZERO_V4_NET = ipaddress.ip_network("0.0.0.0/8")

_SCRIPT_STYLE_RE = re.compile(r"<(script|style)\b[^>]*>.*?</\1>", re.IGNORECASE | re.DOTALL)
_HTML_TAG_RE = re.compile(r"<[^>]+>")
_WS_RE = re.compile(r"\s+")


class WebSearchError(RuntimeError):
    """Base error for web search validation and execution."""


class WebSearchSSRFError(WebSearchError):
    """Raised when a web search target URL violates SSRF IP/host policy."""


@dataclass(frozen=True)
class WebSearchResult:
    title: str
    url: str
    snippet: str
    provider: str
    rank: int


def sanitize_search_snippet(raw: str, max_chars: int = 400) -> str:
    text = str(raw or "")
    text = _SCRIPT_STYLE_RE.sub(" ", text)
    text = _HTML_TAG_RE.sub(" ", text)
    text = html.unescape(text)
    text = _WS_RE.sub(" ", text).strip()
    if len(text) > max_chars:
        text = text[: max_chars - 1].rstrip() + "…"
    return text


def _is_blocked_ip(ip_obj: ipaddress.IPv4Address | ipaddress.IPv6Address) -> bool:
    if (
        ip_obj.is_private
        or ip_obj.is_loopback
        or ip_obj.is_link_local
        or ip_obj.is_multicast
        or ip_obj.is_reserved
        or ip_obj.is_unspecified
    ):
        return True
    if ip_obj.version == 4 and (ip_obj in _CGNAT_NET or ip_obj in _ZERO_V4_NET):
        return True
    if ip_obj.version == 6 and ip_obj in _IMDS_V6_NET:
        return True
    if ip_obj.version == 6 and getattr(ip_obj, "ipv4_mapped", None) is not None:
        return _is_blocked_ip(ip_obj.ipv4_mapped)
    return False


def validate_web_search_url(
    raw_url: str,
    *,
    resolver: Optional[Callable[..., List[tuple[Any, ...]]]] = None,
) -> str:
    """Validate URL scheme, host, DNS resolution, and block private/link-local/CGNAT IPs (ADV-16A-03)."""
    url = str(raw_url or "").strip()
    if not url:
        raise WebSearchSSRFError("web search URL must not be empty")
    parsed = urlparse(url)
    if parsed.scheme.lower() not in {"http", "https"}:
        raise WebSearchSSRFError(f"unsupported URL scheme: {parsed.scheme}")
    if parsed.username or parsed.password:
        raise WebSearchSSRFError("URL userinfo is forbidden")
    host = (parsed.hostname or "").strip().lower()
    if not host:
        raise WebSearchSSRFError("URL hostname is required")
    if host in {"localhost", "localhost.localdomain"} or host.endswith(".internal") or host.endswith(".local"):
        raise WebSearchSSRFError(f"blocked internal hostname: {host}")

    port = parsed.port or (443 if parsed.scheme.lower() == "https" else 80)

    try:
        direct_ip = ipaddress.ip_address(host)
    except ValueError:
        direct_ip = None
    if direct_ip is not None:
        if _is_blocked_ip(direct_ip):
            raise WebSearchSSRFError(f"blocked IP address: {host}")
        return url

    lookup = resolver or socket.getaddrinfo
    try:
        addr_infos = lookup(host, port, type=socket.SOCK_STREAM)
    except OSError as exc:
        raise WebSearchSSRFError(f"DNS resolution failed for {host}: {exc}") from exc
    if not addr_infos:
        raise WebSearchSSRFError(f"DNS resolution returned no addresses for {host}")

    for info in addr_infos:
        sockaddr = info[4]
        if not sockaddr:
            continue
        raw_ip = str(sockaddr[0]).split("%", 1)[0]
        try:
            ip_obj = ipaddress.ip_address(raw_ip)
        except ValueError as exc:
            raise WebSearchSSRFError(f"invalid resolved IP for {host}: {raw_ip}") from exc
        if _is_blocked_ip(ip_obj):
            raise WebSearchSSRFError(f"resolved IP {raw_ip} for {host} is in blocked range")
    return url


def _default_endpoint(provider_type: str, base_url: str) -> str:
    clean = str(base_url or "").strip().rstrip("/")
    if provider_type == "duckduckgo":
        return clean or "https://api.duckduckgo.com/"
    if provider_type == "searxng":
        if not clean:
            raise WebSearchError("searxng requires base_url")
        return f"{clean}/search" if not clean.endswith("/search") else clean
    if provider_type == "tavily":
        return clean or "https://api.tavily.com/search"
    if provider_type == "bing":
        return clean or "https://api.bing.microsoft.com/v7.0/search"
    raise WebSearchError(f"unsupported provider_type: {provider_type}")


class WebSearchService:
    """Pluggable web search service with SSRF protection and snippet sanitization."""

    def search(
        self,
        query: str,
        *,
        provider_type: str = "duckduckgo",
        base_url: str = "",
        api_key: str = "",
        max_results: int = 5,
        timeout_seconds: float = 8.0,
        http_client: Optional[httpx.Client] = None,
        resolver: Optional[Callable[..., List[tuple[Any, ...]]]] = None,
    ) -> List[WebSearchResult]:
        clean_query = str(query or "").strip()
        if not clean_query:
            return []
        ptype = str(provider_type or "duckduckgo").strip().lower()
        if ptype not in ALLOWED_SEARCH_PROVIDERS:
            raise WebSearchError(f"unsupported provider_type: {ptype}")

        capped_results = max(1, min(MAX_RESULTS_CAP, int(max_results)))
        bounded_timeout = max(1.0, min(MAX_TIMEOUT_SECONDS, float(timeout_seconds)))
        endpoint = validate_web_search_url(_default_endpoint(ptype, base_url), resolver=resolver)

        close_client = False
        client = http_client
        if client is None:
            client = httpx.Client(timeout=bounded_timeout, follow_redirects=False)
            close_client = True

        try:
            if ptype == "duckduckgo":
                resp = client.get(
                    endpoint,
                    params={"q": clean_query, "format": "json", "no_html": "1", "skip_disambig": "1"},
                    timeout=bounded_timeout,
                )
                resp.raise_for_status()
                return self._parse_duckduckgo(resp.json(), capped_results)

            if ptype == "searxng":
                resp = client.get(
                    endpoint,
                    params={"q": clean_query, "format": "json"},
                    timeout=bounded_timeout,
                )
                resp.raise_for_status()
                return self._parse_searxng(resp.json(), capped_results)

            if ptype == "tavily":
                headers = {"Content-Type": "application/json"}
                body: Dict[str, Any] = {
                    "query": clean_query,
                    "max_results": capped_results,
                    "search_depth": "basic",
                }
                if api_key.strip():
                    body["api_key"] = api_key.strip()
                    headers["Authorization"] = f"Bearer {api_key.strip()}"
                resp = client.post(endpoint, json=body, headers=headers, timeout=bounded_timeout)
                resp.raise_for_status()
                return self._parse_tavily(resp.json(), capped_results)

            if ptype == "bing":
                headers = {}
                if api_key.strip():
                    headers["Ocp-Apim-Subscription-Key"] = api_key.strip()
                resp = client.get(
                    f"{endpoint}?q={quote_plus(clean_query)}&count={capped_results}",
                    headers=headers,
                    timeout=bounded_timeout,
                )
                resp.raise_for_status()
                return self._parse_bing(resp.json(), capped_results)
        finally:
            if close_client:
                client.close()
        return []

    @staticmethod
    def _parse_duckduckgo(payload: Dict[str, Any], limit: int) -> List[WebSearchResult]:
        out: List[WebSearchResult] = []
        abstract = sanitize_search_snippet(str(payload.get("AbstractText") or ""))
        abstract_url = str(payload.get("AbstractURL") or "").strip()
        heading = sanitize_search_snippet(str(payload.get("Heading") or "DuckDuckGo Summary"), max_chars=120)
        if abstract:
            out.append(
                WebSearchResult(
                    title=heading or "Summary",
                    url=abstract_url,
                    snippet=abstract,
                    provider="duckduckgo",
                    rank=1,
                )
            )
        for topic in payload.get("RelatedTopics") or []:
            if len(out) >= limit:
                break
            if isinstance(topic, dict) and topic.get("Text"):
                text = sanitize_search_snippet(str(topic.get("Text") or ""))
                url = str(topic.get("FirstURL") or "").strip()
                if text:
                    out.append(
                        WebSearchResult(
                            title=text[:80],
                            url=url,
                            snippet=text,
                            provider="duckduckgo",
                            rank=len(out) + 1,
                        )
                    )
        return out[:limit]

    @staticmethod
    def _parse_searxng(payload: Dict[str, Any], limit: int) -> List[WebSearchResult]:
        out: List[WebSearchResult] = []
        for item in (payload.get("results") or [])[:limit]:
            if not isinstance(item, dict):
                continue
            out.append(
                WebSearchResult(
                    title=sanitize_search_snippet(str(item.get("title") or ""), max_chars=160),
                    url=str(item.get("url") or "").strip(),
                    snippet=sanitize_search_snippet(str(item.get("content") or item.get("snippet") or "")),
                    provider="searxng",
                    rank=len(out) + 1,
                )
            )
        return out

    @staticmethod
    def _parse_tavily(payload: Dict[str, Any], limit: int) -> List[WebSearchResult]:
        out: List[WebSearchResult] = []
        for item in (payload.get("results") or [])[:limit]:
            if not isinstance(item, dict):
                continue
            out.append(
                WebSearchResult(
                    title=sanitize_search_snippet(str(item.get("title") or ""), max_chars=160),
                    url=str(item.get("url") or "").strip(),
                    snippet=sanitize_search_snippet(str(item.get("content") or "")),
                    provider="tavily",
                    rank=len(out) + 1,
                )
            )
        return out

    @staticmethod
    def _parse_bing(payload: Dict[str, Any], limit: int) -> List[WebSearchResult]:
        web_pages = (payload.get("webPages") or {}).get("value") or []
        out: List[WebSearchResult] = []
        for item in web_pages[:limit]:
            if not isinstance(item, dict):
                continue
            out.append(
                WebSearchResult(
                    title=sanitize_search_snippet(str(item.get("name") or ""), max_chars=160),
                    url=str(item.get("url") or "").strip(),
                    snippet=sanitize_search_snippet(str(item.get("snippet") or "")),
                    provider="bing",
                    rank=len(out) + 1,
                )
            )
        return out


_DEFAULT_WEB_SEARCH_SERVICE = WebSearchService()


def search_web(
    query: str,
    *,
    provider_type: str = "duckduckgo",
    base_url: str = "",
    api_key: str = "",
    max_results: int = 5,
    timeout_seconds: float = 8.0,
    http_client: Optional[httpx.Client] = None,
    resolver: Optional[Callable[..., List[tuple[Any, ...]]]] = None,
) -> List[Dict[str, Any]]:
    """Top-level convenience wrapper returning dict hits via WebSearchService."""
    results = _DEFAULT_WEB_SEARCH_SERVICE.search(
        query,
        provider_type=provider_type,
        base_url=base_url,
        api_key=api_key,
        max_results=max_results,
        timeout_seconds=timeout_seconds,
        http_client=http_client,
        resolver=resolver,
    )
    return [r.to_dict() for r in results]
