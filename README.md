# Logic Auth

自建登录服务（Go + Gin + Zap + MySQL + Redis）：短 Access JWT + Redis Session/Refresh + `ver` 缓存，支持多设备与改密全登出。

## 存储分工


| 数据                                      | 位置                            | 说明                     |
| --------------------------------------- | ----------------------------- | ---------------------- |
| 用户账号 / 密码哈希 / `credentials_version` 权威值 | **MySQL**                     | 持久化                    |
| Session / Refresh                       | **Redis**                     | 热路径，带 TTL              |
| `ver` 缓存                                | **Redis** `auth:ver:{userID}` | 鉴权时读 Redis，避免每次打 MySQL |


```bash
cp .env.example .env   # 设置 JWT_SECRET
make docker-up
```

本地开发：

```bash
make mysql-only   # 起 MySQL + Redis
make run
```

## 配置

优先级：环境变量 > YAML (`-config`) > 默认值。

关键变量：`DB_DSN`、`REDIS_ADDR`、`JWT_SECRET`、`ACCESS_TOKEN_TTL`、`REFRESH_TOKEN_TTL`。

## 接口


| 方法     | 路径                             | 说明           |
| ------ | ------------------------------ | ------------ |
| POST   | `/api/v1/auth/register`        | 注册           |
| POST   | `/api/v1/auth/login`           | 登录           |
| POST   | `/api/v1/auth/refresh`         | 刷新           |
| GET    | `/api/v1/auth/me`              | 当前用户         |
| POST   | `/api/v1/auth/logout`          | 登出当前设备       |
| POST   | `/api/v1/auth/logout-all`      | 全登出（`ver++`） |
| GET    | `/api/v1/auth/sessions`        | 设备列表         |
| DELETE | `/api/v1/auth/sessions/:id`    | 踢设备          |
| POST   | `/api/v1/auth/change-password` | 改密并全踢        |


需鉴权接口带：`Authorization: Bearer <access_token>`。

## Redis Key


| Key                           | 用途                  |
| ----------------------------- | ------------------- |
| `auth:ver:{userID}`           | credentials version |
| `auth:session:{sid}`          | session JSON        |
| `auth:refresh:{hash}`         | refresh → sid       |
| `auth:user_sessions:{userID}` | 用户 session id 集合    |


## MySQL 初始化

`deploy/mysql/01_schema.sql`（仅 `users` 表）。Compose 首次空卷自动执行；否则：

```bash
make mysql-init
```

## Make

| 命令 | 说明 |
|------|------|
| `make run` / `make build` | 本地运行 / 出 `bin/server` |
| `make docker-up` | mysql + redis + auth |
| `make mysql-only` | 只起 mysql + redis |
| `make mysql-init` | 手动导 SQL |

依赖只提交 `go.mod` / `go.sum`，不提交 `vendor/`。Docker 构建使用 `GOPROXY=https://goproxy.cn,direct`。若 `docker-up` 长时间无进展，多半是容器内拉模块慢，可先 `make mysql-only && make run` 本地跑。

