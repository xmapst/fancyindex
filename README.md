# FancyIndex

FancyIndex 是只读文件目录服务器。Go 提供目录 JSON API 和文件内容接口，通过 `embed` 将 HTML、CSS 和 JavaScript 打包进单个二进制。构建只需 Go，部署只需该二进制。

![FancyIndex 目录列表](docs/fancyindex.jpg)

## 运行

复制 `fancyindex.example.yaml` 为 `fancyindex.yaml`，填写要挂载的实际目录和账号，然后启动。

```bash
make build
./bin/fancyindex --config ./fancyindex.yaml
```

`--config` 默认读取工作目录下的 `fancyindex.yaml`。访问 [http://localhost:8080](http://localhost:8080)，从首页进入各挂载目录。文件也可通过原始路径访问，例如 `/mnt/manual.pdf`。

Docker 示例将宿主机的 `/srv/docs` 挂载到容器内配置的 `/mnt`。

```bash
make docker
docker run --rm -p 8080:8080 \
  -v "$PWD/fancyindex.yaml:/etc/fancyindex.yaml:ro" \
  -v /srv/docs:/mnt:ro \
  fancyindex:latest
```

## 配置

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `listen` | `":8080"` | HTTP 监听地址，例如 `"127.0.0.1:8080"` |
| `mounts` | 必填 | 挂载列表。每项的绝对目录路径 `path` 同时用于本地访问和 URL 挂载 |
| `auth.users` | 空 | 账号名到密码字符串的映射 |
| `mounts[].rules` | 空 | 挂载下的授权规则列表。每项包含目录 URL 路径 `path` 和允许访问的账号名列表 `users` |

```yaml
mounts:
  - path: /mnt/docs
  - path: /mnt/media
```

挂载支持嵌套路径，匹配最长的 URL 前缀。配置 `/` 会挂载进程可见的文件系统根目录。重复路径会导致启动报错。目录列表会显示子挂载，同名本地条目由子挂载覆盖。`/.fancyindex` 保留给前端资源与 API。

挂载内的文件和目录支持相对、绝对符号链接。目标须位于同一挂载内。失效链接、循环链接和指向挂载外的链接不会出现在列表中。硬链接按普通文件显示。已挂载目录被替换后，需重启服务才能使用新目录。

经反向代理部署在子路径时，网页会从访问地址自动取得前缀。例如，对外入口是 `/files/` 时，代理将 `/files/docs/` 转发为 `/docs/`。前端资源、API 和下载链接会使用对外的 `/files/` 前缀。代理应将不带尾斜杠的 `/files` 重定向到 `/files/`。

### 目录认证

```yaml
auth:
  users:
    alice: "change-this"
    bob: "change-this-too"
    carol: "change-this-as-well"

mounts:
  - path: /docs
    rules:
      - path: /docs/private
        users: [alice, bob]
      - path: /docs/private/finance
        users: [carol]
```

同一账号可在多条规则中引用。密码直接写成字符串，建议用引号包裹。

- 规则按路径段匹配，父目录授权会传给所有子目录。子目录的规则可授予更多账号。上例中 `/docs` 公开，Alice 和 Bob 能访问 `/docs/private` 及其子目录，Carol 能直接访问 `/docs/private/finance` 及其子目录。将规则路径设为挂载路径可为整个挂载授权。重复路径会导致启动报错。
- 规则使用应用内的完整 URL 路径，必须位于所属挂载之下或等于挂载路径，无需包含反向代理前缀。已授权的目录列表可以显示子目录名称。打开受保护的子目录、查询列表、预览及下载均会验证该目录的凭据。
- 符号链接同时检查访问路径和目标路径的权限。多个挂载覆盖同一个本地目录时，服务也会检查各个访问路径的权限。文件有硬链接时，服务会用 `fastwalk` 查找已挂载的受保护目录中的其他硬链接，并检查对应权限。跨越多个受保护目录时，凭据须满足所涉及的目录规则。
- 在 HTTPS 下使用 Basic Auth。

启动与错误日志以 JSON 输出到标准错误。

## 预览与下载

- 目录默认每页显示 50 条，最多 200 条。列表底部显示当前条目范围和总数。页眉搜索匹配整个当前目录，再对结果分页。
- 点击任意文件名可在右侧抽屉按 UTF-8 文本预览，支持查找、行号、自动换行和常见格式的语法高亮。桌面可以拖动抽屉左边缘调宽，或选择 **Source mode** 按需加载只读 Monaco。大文件显示开头 2 MiB，可下载完整原件。
- 原始文件地址与下载接口都支持 `GET`、`HEAD` 和 HTTP 字节范围。可使用 `Range` 下载部分内容，或结合 `If-Range` 续传。
- 文件行的下载菜单提供 **Parallel download**，最多使用 4 个并发请求，每片 4 MiB。下载进度面板可收起，切换目录时下载继续。浏览器提供文件保存接口时直接分片写盘。其他浏览器对 64 MiB 以内的文件可在内存合并，较大的文件可直接下载。小于或等于 4 MiB 的文件使用普通下载。

## API

| 路径 | 用途 |
| --- | --- |
| `/.fancyindex/api/list?path=%2Fdocs` | 查询目录。支持 `sort=name|namedirfirst|size|time`、`order=asc|desc`、`limit`、`offset` 和按名称匹配的 `q` |
| `/.fancyindex/api/content?path=%2Fdocs%2Fmanual.pdf` | 读取原始文件内容。添加 `download=1` 强制下载 |

更新 Monaco 或其构建源码后，运行 `make frontend` 重新生成随 Go 二进制嵌入的前端资源。日常 `make build` 和 Docker 构建可直接使用已生成的资源。
