[English](README.md)

<p align="center">
  <img src="apps/website/public/favicon.svg" alt="OpenTickly 图标" width="72" height="72">
</p>

# OpenTickly

[![PostgreSQL](https://img.shields.io/badge/Database-PostgreSQL-336791)](https://www.postgresql.org/)
[![Docker](https://img.shields.io/badge/Docker-Compose-blue)](https://docs.docker.com/compose/)
[![License: AGPL v3](https://img.shields.io/badge/License-AGPL%20v3-blue.svg)](https://www.gnu.org/licenses/agpl-3.0)

![跟 AI 说一句就记好时间，问一句就算清一周花在哪，再和 Toggl 逐条对比](promo/opentickly.zh.webp)

OpenTickly 是一个免费、隐私优先、对 AI 友好的 Toggl 替代品。

Toggl 是个很棒的产品，但太贵，数据也不真正属于你。它的 API 每小时只能调 30 次，AI Agent 一分钟就能用完。

OpenTickly 的用法和 Toggl 保持一致：数据可以完整地从 Toggl 搬过来，也可以随时再搬回去，一条都不丢。原来的工作流和习惯都不用改，只是更便宜、更隐私、对 AI 更友好。

![Screenshot](apps/landing/public/hero/opentickly-calendar-view.webp)

## 与 AI 集成

### 内置 MCP 服务

OpenTickly 自带 [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) 服务，地址是 `https://your-instance.example/mcp`（Streamable HTTP）。按常规[自托管说明](https://opentoggl.com/zh/docs/self-hosting)部署就有，不需要另外装 MCP 包、起容器或做服务端配置。

**用 OAuth 连接（推荐）。** Claude Code、claude.ai、ChatGPT、Cursor、MCP Inspector 等支持 OAuth 的客户端只需要填 URL：

1. 把 `https://your-instance.example/mcp` 添加为远程 MCP 服务器，不加任何请求头。Claude Code 里运行 `claude mcp add --transport http opentickly https://your-instance.example/mcp`，再用 `/mcp` 登录。
2. 客户端会打开浏览器，登录 OpenTickly 并批准申请的权限。
3. 授权后这个应用会出现在 **个人资料 → Connected apps** 里，随时可以撤销。

OAuth 令牌只能用于 `/mcp`。scope 有两个：`time:read` 对应读取类工具，`time:write` 对应修改时间记录和计时的工具。自托管实例需要管理员先在 **实例管理 → 配置** 里设置 HTTPS 的 **站点 URL**；没设置时 OAuth 不可用，`/mcp` 只接受 API 令牌。

**用 API 令牌连接。** 不支持 OAuth 的客户端，可以在头像菜单 → **个人资料** → **API 令牌** 复制令牌，以 `Authorization: Bearer <YOUR_API_TOKEN>` 发送。令牌放在客户端的密钥存储或环境变量里，不要写进会提交的配置文件。

通过网络访问时请用 HTTPS，每个人用自己的账号连接。MCP 调用沿用该用户在 OpenTickly 里的权限：工作区成员身份、项目可见性和时间记录归属，都由其他客户端用的同一套 API 路由检查。MCP 服务不会给出管理员权限，也不会绕过工作区权限。

| MCP 工具            | 作用                                 |
| ------------------- | ------------------------------------ |
| `list_workspaces`   | 列出能访问的工作区                   |
| `list_projects`     | 列出工作区里的项目                   |
| `list_clients`      | 列出工作区里的客户                   |
| `list_tags`         | 列出工作区里的标签                   |
| `list_time_entries` | 列出你在两个日期之间的时间记录       |
| `get_current_timer` | 获取你正在运行的计时                 |
| `create_time_entry` | 按开始时间和时长补记一条已完成的工作 |
| `start_timer`       | 开始计时，可以关联项目               |
| `stop_timer`        | 停止正在运行的计时（或指定的记录）   |
| `update_time_entry` | 修改记录的描述、项目、开始时间或时长 |
| `delete_time_entry` | 删除一条时间记录                     |

[MCP 配置与工具详情](docs/mcp/README.md) · [OAuth 详情](docs/mcp/oauth.md) · [各客户端接入步骤](https://opentoggl.com/zh/docs/ai-integration)

### toggl-cli

配合 [`toggl-cli`](https://github.com/CorrectRoadH/toggl-cli) 使用，AI Agent 就能帮你记录、整理和复盘时间。再结合柳比歇夫时间统计法，就能看清时间都花到哪儿去了。

详细文档见[这里](https://opentoggl.com/zh/docs/ai-integration)。

## 自己部署

用 Docker Compose 部署到你自己的服务器或 NAS 上，支持 CasaOS/ZimaOS、群晖、飞牛、TrueNAS、Unraid 等。

[阅读自部署文档](https://opentoggl.com/zh/docs/self-hosting)

[![在 Zeabur 部署](https://zeabur.com/button.svg)](https://zeabur.com/templates/0272TO)

### Unraid

仓库里有 Unraid 模板 `templates/opentickly.xml`。模板不自带数据库，需要先建好 PostgreSQL 和 Redis 容器，再在模板里填 `DATABASE_URL` 和 `REDIS_URL`。

## 手机上使用

目前还没有手机 App，不过在 iOS 和 Android 上都可以把网页添加到主屏幕，当 App 用（PWA）。

## 路线图

- [x] API 与 Toggl Track v9、Reports v3 一致
- [ ] Toggl Track 网页版的所有功能
- [x] 可安装到手机、支持离线的网页应用

## 开始使用

- 在线体验：[track.opentoggl.com](https://track.opentoggl.com)
- [快速上手](https://opentoggl.com/zh/docs/getting-started)
- [从 Toggl 迁移](https://opentoggl.com/zh/docs/migrate-from-toggl)
- [toggl-cli](https://github.com/CorrectRoadH/toggl-cli)

## 致谢

OpenTickly 的设计参考了 [Toggl](https://toggl.com)。我们会一直和 Toggl 保持兼容，让你按原来的习惯继续用。

同时感谢 [Linux Do](https://linux.do) 在项目早期开发阶段提供的支持与反馈。

## Star History

<a href="https://www.star-history.com/?repos=CorrectRoadH%2FOpenTickly&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=CorrectRoadH/OpenTickly&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=CorrectRoadH/OpenTickly&type=date&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=CorrectRoadH/OpenTickly&type=date&legend=top-left" />
 </picture>
</a>
