# 哪吒小能手 — 使用指南

## 简介

哪吒（NeZha）是一款基于 Tauri v2 的桌面效率工具集，提供视频修复、二维码生成、CC 模型切换、JSON 格式化、文件分享等功能。

## 环境要求

- macOS / Windows / Linux
- Node.js + pnpm（开发环境）
- Rust 工具链（开发环境）
- `ffmpeg` 需在系统 PATH 中（视频修复功能依赖）
- `7z`（可选）—— 安装后压缩加密功能优先使用 7z 格式，未安装则自动降级为 ZIP

## 功能说明

### 1. 视频修复

损坏或无法正常播放的视频文件，可通过此功能尝试修复。原理是使用 `ffmpeg` 重新封装视频流（`-c copy`），不重新编码。

**使用方法：**

1. 点击左侧菜单「视频修复」
2. 点击输入框，在弹出的文件选择对话框中选择一个或多个视频文件
3. 点击「修复」按钮
4. 修复后的文件保存在原文件同目录下，文件名前缀为 `修复后_`

### 2. 二维码生成

将任意文本内容生成二维码图片，支持复制到剪贴板或保存为 PNG 文件。

**使用方法：**

1. 点击左侧菜单「二维码生成」
2. 在输入框中输入文本内容
3. 点击「生成二维码」
4. 生成后可点击「复制到剪贴板」或「下载图片」

### 3. CC 模型切换

用于快速切换 Claude Code 使用的模型提供商。支持配置多个提供商，一键切换。

**配置文件：** `~/.x-nezha/cc_model_providers.json`

```json
{
  "provider-a": {
    "api_key": "sk-xxx",
    "base_url": "https://api.example.com",
    "opus_model": "claude-opus-4",
    "sonnet_model": "claude-sonnet-4",
    "haiku_model": "claude-haiku-4"
  },
  "provider-b": {
    "api_key": "sk-yyy",
    "base_url": "https://api.another.com",
    "opus_model": "custom-opus",
    "sonnet_model": "custom-sonnet",
    "haiku_model": "custom-haiku"
  }
}
```

**使用方法：**

1. 编辑 `~/.x-nezha/cc_model_providers.json`，添加提供商配置
2. 点击左侧菜单「CC模型切换」
3. 点击目标提供商对应的「切换」按钮
4. 切换后会自动更新 `~/.claude/settings.json` 中的环境变量

**说明：** 当前选中的提供商通过匹配 `~/.claude/settings.json` 中 `env.ANTHROPIC_BASE_URL` 的值来识别。

### 4. JSON 格式化

对 JSON 字符串进行格式化，使用双空格缩进，支持语法高亮。

**特性：**

- 格式化在字符串层面进行，不会丢失浮点数精度（如 `1.0`、`1.50` 保持原样）
- 语法高亮：键名、字符串、数字、布尔值/Null 分色显示，支持深色模式
- 展示区域支持横向滚动，避免长行换行
- 一键复制格式化结果

**使用方法：**

1. 点击左侧菜单「JSON 格式化」
2. 在左侧输入框粘贴 JSON 字符串
3. 点击「格式化」按钮
4. 右侧展示格式化后的结果，点击「复制」可复制到剪贴板

### 5. 文件分享

将本地文件上传到腾讯云 COS 对象存储，生成访问链接和二维码，方便分享。

**配置文件：** `~/.x-nezha/fileshare-cos.json`

```json
{
  "secret_id": "你的腾讯云 SecretId",
  "secret_key": "你的腾讯云 SecretKey",
  "bucket": "your-bucket-1250000000",
  "region": "ap-guangzhou",
  "prefix": ""
}
```

**配置项说明：**

| 字段 | 说明 | 示例 |
|------|------|------|
| `secret_id` | 腾讯云 API 密钥 ID | `AKIDxxxxxxxx` |
| `secret_key` | 腾讯云 API 密钥 Key | `xxxxxxxxxxxx` |
| `bucket` | COS 存储桶名称，格式为 `名称-APPID` | `mybucket-1250000000` |
| `region` | 存储桶所属地域 | `ap-guangzhou`、`ap-beijing`、`ap-shanghai` |
| `prefix` | 上传文件的路径前缀（可选），留空则上传到存储桶根目录 | `share/` |

**使用方法：**

1. 先按上述格式创建并编辑 `~/.x-nezha/fileshare-cos.json` 配置文件
2. 点击左侧菜单「文件分享」
3. 将文件拖拽到左侧区域，或点击该区域通过系统对话框选择文件
4. 等待上传完成，右侧会显示文件访问链接的二维码
5. 下方列表展示已上传的所有文件，包括文件名、大小、上传时间、二维码缩略图
6. 点击缩略图可查看大尺寸二维码
7. 点击删除按钮可同时删除 COS 上的文件和本地数据库记录

**注意事项：**

- 存储桶需设置为公有读私有写（或已配置合适的访问策略），否则生成的链接无法访问
- 已上传文件记录存储在本地 SQLite 数据库 `~/.x-nezha/db/fileshare.db` 中
- 删除操作不可恢复，会同时删除云端文件和本地记录

### 6. 压缩加密

将文件或文件夹压缩打包，支持可选 AES-256 加密。若系统已安装 7z 则输出 `.7z` 格式，否则自动使用内置 ZIP。

**使用方法：**

1. 点击左侧菜单「压缩加密」
2. 将文件或文件夹拖入虚线区域，或点击区域通过系统对话框选择文件
3. 修改压缩包名称（默认使用源文件/文件夹名），如需更改存放位置可手动输入或点击「选择」
4. 如需加密，勾选「加密压缩」并输入密码
5. 点击「开始压缩」，等待完成
6. 压缩完成后自动打开存放目录

**说明：**

- 加密使用 AES-256 算法，7z 模式下同时加密文件头（`-mhe=on`）
- 存放位置默认为源文件/文件夹所在目录

## 数据目录结构

```
~/.x-nezha/                       # 应用数据目录（自动创建）
├── cc_model_providers.json       # CC 模型提供商配置
├── fileshare-cos.json            # 文件分享 COS 配置
└── db/
    └── fileshare.db              # 已上传文件记录（SQLite）
```

## 腾讯云 COS 配置指引

1. 登录 [腾讯云控制台](https://console.cloud.tencent.com/)
2. 进入「对象存储」→「密钥管理」，获取或创建 SecretId 和 SecretKey
3. 进入「对象存储」→「存储桶列表」，创建或选择一个存储桶，记录桶名称和所属地域
4. 确保存储桶的访问权限设置为「公有读私有写」（推荐）或已配置 CDN 加速域名
5. 将上述信息填入 `~/.x-nezha/fileshare-cos.json` 配置文件
