# 支持切换 claude code 模型提供商

## NeZha 配置说明

用户 HOME 目录下的 .x-nezha 目录是当前应用（NeZha）的配置目录，如果不存在，则自动创建出来。
该配置目录下可能存在名为 `cc_model_providers.json` 的配置文件（如果不存在，则自动创建出来），配置内容示例如下：

```json
{
  "zhipu": {
    "api_key": "xxx",
    "base_url": "https://open.bigmodel.cn/api/anthropic",
    "opus_model": "glm-5.1",
    "sonnet_model": "glm-5-turbo",
    "haiku_model": "glm-4.5-air"
  },
  "deepseek": {
    "api_key": "xxx",
    "base_url": "https://api.deepseek.com/anthropic",
    "opus_model": "deepseek-v4-pro[1m]",
    "sonnet_model": "deepseek-v4-pro[1m]",
    "haiku_model": "deepseek-v4-flash[1m]"
  },
}
```

其中：
- `zhipu` 和 `deepseek` 为模型提供商的 id 标识
- `api_key` 设置模型 API 调用时使用的 token，对应 claude code 环境变量 `ANTHROPIC_AUTH_TOKEN`
- `base_url` 设置模型 API 的 BASE URL，对应 claude code 环境变量 `ANTHROPIC_BASE_URL`
- `opus_model` 设置模型名，对应 claude code 环境变量 `ANTHROPIC_MODEL` 和 `ANTHROPIC_DEFAULT_OPUS_MODEL`
- `sonnet_model` 设置模型名，对应 claude code 环境变量 `ANTHROPIC_DEFAULT_SONNET_MODEL`
- `haiku_model` 设置模型名，对应 claude code 环境变量 `ANTHROPIC_DEFAULT_HAIKU_MODEL`

## Claude code 配置说明

用户 HOME 目录下的 .claude 目录是 claude code 的配置目录，该目录下的 settings.json 文件设置了基础配置信息。其中 `env` 部分设置 claude code 依赖的各种环境变量。

## 功能说明

1、应用前端新增功能项 `cc 模型切换`
2、基于 `cc_model_providers.json` 配置信息，在应用前端一个模型服务商对应一个按钮，按钮名称为 模型服务商 id
3、点击按钮后，使用该模型服务商的配置项的值替换 claude code settings.json 中对应的环境变量的值。
