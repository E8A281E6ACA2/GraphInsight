# syntax=docker/dockerfile:1
ARG PYTHON_IMAGE=python:3.12-slim

FROM ${PYTHON_IMAGE} AS runtime
ARG PIP_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PIP_DISABLE_PIP_VERSION_CHECK=1 \
    MEDIA_STORAGE_PATH=/app/media \
    DOCUMENT_STORAGE_PATH=/app/documents \
    PYTHONPATH=/app

RUN apt-get update && apt-get install -y --no-install-recommends \
    libjpeg62-turbo \
    libwebp7 \
    zlib1g \
    curl \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY requirements.txt /app/requirements.txt
RUN pip install --no-cache-dir -i "${PIP_INDEX_URL}" -r /app/requirements.txt "pillow>=10.0,<14.0" lxml

COPY . /app
RUN addgroup --system graphinsight && adduser --system --ingroup graphinsight graphinsight && \
    mkdir -p /app/media /app/documents /app/logs && \
    chown -R graphinsight:graphinsight /app

VOLUME ["/app/media", "/app/documents"]
EXPOSE 8010

USER graphinsight
HEALTHCHECK --interval=15s --timeout=5s --start-period=15s --retries=5 \
    CMD curl -fsS http://127.0.0.1:8010/health >/dev/null 2>&1 || exit 1

CMD ["uvicorn", "main:app", "--host", "0.0.0.0", "--port", "8010"]
