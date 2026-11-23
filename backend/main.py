"""
GraphInsight Backend API
多模态知识图谱可视化平台后端服务
"""
from fastapi import FastAPI, HTTPException
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse
from fastapi import Request, status
import os
from config import get_settings
from api.route_registry import register_internal_capability_routes
from admin.api.route_registry import register_internal_admin_capability_routes

# 导入核心模块
from core import (
    init_logger,
    LogConfig,
    RequestLoggingMiddleware,
    RateLimitMiddleware,
    ErrorHandlingMiddleware,
    DEFAULT_RATE_LIMITS,
    DEFAULT_RATE_LIMIT_EXEMPT_PATHS,
    AppException,
    ErrorCode,
    success_response,
    error_response,
)

# 获取配置
settings = get_settings()
BUILD_TAG = "strict-latest-2026-04-01"

# 初始化日志系统
init_logger(LogConfig(
    level="INFO",
    format_type="json",
    output="both",
    log_dir="logs",
    log_file="app.log"
))

# 创建 FastAPI 应用
app = FastAPI(
    title="GraphInsight API",
    description="多模态知识图谱可视化平台 API",
    version="2.0.0",  # 升级版本号
    docs_url="/docs",
    redoc_url="/redoc"
)

# 注册全局异常处理器
@app.exception_handler(AppException)
async def app_exception_handler(request: Request, exc: AppException):
    """应用异常处理"""
    return JSONResponse(
        status_code=exc.status_code,
        content=error_response(
            message=exc.message,
            code=exc.status_code,
            error_code=exc.error_code,
            error_type=type(exc).__name__,
            details=exc.details
        )
    )


@app.exception_handler(HTTPException)
async def http_exception_handler(request: Request, exc: HTTPException):
    """HTTP 异常统一包装，确保错误码和响应结构一致"""
    trace_id = getattr(request.state, "trace_id", None)
    message = exc.detail if isinstance(exc.detail, str) else "请求失败"
    error_code = {
        status.HTTP_401_UNAUTHORIZED: ErrorCode.UNAUTHORIZED,
        status.HTTP_403_FORBIDDEN: ErrorCode.FORBIDDEN,
        status.HTTP_404_NOT_FOUND: ErrorCode.NOT_FOUND,
        status.HTTP_405_METHOD_NOT_ALLOWED: ErrorCode.METHOD_NOT_ALLOWED,
        status.HTTP_429_TOO_MANY_REQUESTS: ErrorCode.RATE_LIMIT_EXCEEDED,
    }.get(exc.status_code, str(exc.status_code))
    return JSONResponse(
        status_code=exc.status_code,
        content=error_response(
            message=message,
            code=exc.status_code,
            error_code=error_code,
            error_type="HTTPException",
            details={"path": str(request.url.path), "method": request.method, "trace_id": trace_id},
        ),
        headers=exc.headers or None,
    )


@app.exception_handler(Exception)
async def general_exception_handler(request: Request, exc: Exception):
    """通用异常处理"""
    return JSONResponse(
        status_code=status.HTTP_500_INTERNAL_SERVER_ERROR,
        content=error_response(
            message="系统内部错误",
            code=status.HTTP_500_INTERNAL_SERVER_ERROR,
            error_code="5000",
            error_type="InternalError"
        )
    )


# 配置中间件（顺序很重要：从下到上执行）
# 1. CORS（最先执行）
app.add_middleware(
    CORSMiddleware,
    allow_origins=[
        "http://localhost:5173",  # Vite 默认端口
        "http://localhost:5174",  # Vite 备用端口
        "http://localhost:3000",  # 备用端口
    ],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)

# 2. 错误处理中间件
app.add_middleware(ErrorHandlingMiddleware, debug=False)

# 3. 限流中间件
app.add_middleware(
    RateLimitMiddleware,
    default_limit=60,
    path_limits=DEFAULT_RATE_LIMITS,
    exempt_paths=DEFAULT_RATE_LIMIT_EXEMPT_PATHS,
)

# 4. 请求日志中间件（最后执行，记录所有请求）
app.add_middleware(RequestLoggingMiddleware)


# 创建 media 目录（如果不存在）
MEDIA_DIR = os.path.join(os.path.dirname(__file__), settings.media_storage_path)
os.makedirs(MEDIA_DIR, exist_ok=True)

print("Public Python business compatibility routes removed; Python exposes only /api/internal/* capability entrypoints.")


@app.on_event("startup")
async def startup_event():
    """应用启动事件"""
    print("GraphInsight API 启动中...")
    print(f"媒体文件目录: {MEDIA_DIR}")
    print(f"Neo4j URI: {settings.neo4j_uri}")
    print(f"Neo4j Config Source Mode: {getattr(settings, 'neo4j_config_source', 'env')}")
    print(f"API 文档: http://{settings.api_host}:{settings.api_port}/docs")
    print(f"Admin Config Mode: {BUILD_TAG} (ai_service upsert enabled)")

    # 初始化管理系统数据库 (O1: OPS_STARTUP_READONLY=true 时严禁执行 init_db() DDL/DML 或隐式修复)
    startup_readonly = os.getenv("OPS_STARTUP_READONLY", "false").strip().lower() in {"1", "true", "yes", "on"}
    if startup_readonly:
        from admin.database import SessionLocal
        from admin.services import job_service
        from services.ops_switchover_service import validate_startup_protocol_compatibility

        db = SessionLocal()
        try:
            expected_proto = int(os.getenv("OPS_EXPECTED_PROTOCOL_VERSION", "1") or "1")
            expected_reader = int(os.getenv("OPS_EXPECTED_READER_VERSION", "1") or "1")
            expected_schema = os.getenv("OPS_EXPECTED_SCHEMA_VERSION", "").strip() or None
            validate_startup_protocol_compatibility(
                db,
                expected_protocol_version=expected_proto,
                expected_reader_version=expected_reader,
                expected_schema_version=expected_schema,
            )
        finally:
            db.close()
        job_service.start_background_worker()
        print("管理系统只读启动协议校验通过")
        return

    try:
        from admin.database import init_db
        from admin.services import job_service
        init_db()
        job_service.start_background_worker()
        print("管理系统数据库初始化成功")
    except Exception as e:
        print(f"警告: 管理系统数据库初始化失败: {str(e)}")


@app.on_event("shutdown")
async def shutdown_event():
    """应用关闭事件"""
    try:
        from admin.services import job_service
        from services.ops_drain_service import graceful_drain_worker_and_close

        graceful_drain_worker_and_close(job_service)
    except Exception as exc:
        print(f"警告: 后台任务 worker 停止失败: {str(exc)}")
    print("GraphInsight API 关闭")


@app.get("/")
async def root():
    """根路径"""
    return success_response(
        data={
            "name": "GraphInsight API",
            "version": "2.0.0",
            "status": "running",
            "docs": "/docs",
            "features": [
                "多模态知识图谱可视化",
                "自然语言转 Cypher",
                "管理系统",
                "系统监控"
            ]
        },
        message="欢迎使用 GraphInsight API"
    )


@app.get("/health")
async def health_check():
    """健康检查（公开接口）"""
    runtime_neo4j = {
        "uri": settings.neo4j_uri,
        "source": getattr(settings, "neo4j_config_source", "env"),
        "mode": getattr(settings, "neo4j_config_source", "env"),
        "connected": False,
    }
    try:
        from services.neo4j_service import get_neo4j_service

        runtime_neo4j = get_neo4j_service().get_runtime_connection_info()
    except Exception as exc:
        # 健康检查不应因 Neo4j 初始化失败而直接抛错
        runtime_neo4j["error"] = str(exc)

    return success_response(
        data={
            "status": "healthy" if runtime_neo4j.get("connected") else "degraded",
            "neo4j": runtime_neo4j,
            "media_dir": MEDIA_DIR,
            "build_tag": BUILD_TAG,
        },
        message="服务正常"
    )

register_internal_capability_routes(app)

register_internal_admin_capability_routes(app)
print("Public Python admin compatibility routes removed; only /api/internal/jobs/wake remains.")

# 注意：旧的管理路由已移除，管理后台只允许使用 admin.api.endpoints 下的标准化 API。


if __name__ == "__main__":
    import uvicorn
    uvicorn.run(
        app,
        host=settings.api_host,
        port=settings.api_port,
        log_level="info"
    )
